package tests

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	kubefake "k8s.io/client-go/kubernetes/fake"

	"internal-developer-platform/src/features/automated-rollback/internal/contracts"
	"internal-developer-platform/src/features/automated-rollback/internal/domain/rules"
	"internal-developer-platform/src/features/automated-rollback/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/automated-rollback/internal/infrastructure/lifecycle"
	"internal-developer-platform/src/features/automated-rollback/internal/service"
)

func TestQuarantineExpiredRule(t *testing.T) {
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	cases := map[string]struct {
		expires time.Time
		want    bool
	}{
		"future":          {now.Add(time.Minute), false},
		"exactly now":     {now, true},
		"past":            {now.Add(-time.Second), true},
		"unreadable zero": {time.Time{}, false},
	}
	for name, c := range cases {
		if got := rules.QuarantineExpired(contracts.QuarantinedPod{Name: "p", ExpiresAt: c.expires}, now); got != c.want {
			t.Errorf("%s: want %v got %v", name, c.want, got)
		}
	}
}

func TestReapExpiredQuarantinesDeletesOnlyExpiredAndReportsUnreadableExpiry(t *testing.T) {
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	pods := &recordingPods{quarantined: []contracts.QuarantinedPod{
		{Name: "expired", ExpiresAt: now.Add(-time.Hour)},
		{Name: "live", ExpiresAt: now.Add(time.Hour)},
		{Name: "no-expiry"},
	}}
	svc := service.NewAutomatedRollbackService(service.ServiceDeps{ForensicPods: pods, NowFunc: func() time.Time { return now }})
	reaped, err := svc.ReapExpiredQuarantines(context.Background())
	if reaped != 1 || len(pods.reaped) != 1 || pods.reaped[0] != "expired" {
		t.Fatalf("only the expired pod may be deleted: reaped=%d %v", reaped, pods.reaped)
	}
	if err == nil || !strings.Contains(err.Error(), "no-expiry") {
		t.Fatalf("a pod with no readable expiry must surface as an error: %v", err)
	}
}

func TestReapExpiredQuarantinesPropagatesListAndDeleteFailures(t *testing.T) {
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	listFail := &recordingPods{listErr: errors.New("api down")}
	svc := service.NewAutomatedRollbackService(service.ServiceDeps{ForensicPods: listFail, NowFunc: func() time.Time { return now }})
	if _, err := svc.ReapExpiredQuarantines(context.Background()); err == nil {
		t.Fatal("a failed list must not look like an empty cluster")
	}
	delFail := &recordingPods{quarantined: []contracts.QuarantinedPod{{Name: "expired", ExpiresAt: now.Add(-time.Hour)}}, deleteErr: errors.New("forbidden")}
	svc = service.NewAutomatedRollbackService(service.ServiceDeps{ForensicPods: delFail, NowFunc: func() time.Time { return now }})
	reaped, err := svc.ReapExpiredQuarantines(context.Background())
	if reaped != 0 || err == nil {
		t.Fatalf("a failed delete must not count as reaped and must be reported: reaped=%d err=%v", reaped, err)
	}
}

func TestK8sForensicPodAdapter_ListsAndDeletesQuarantinedPodWithItsPolicy(t *testing.T) {
	ctx := context.Background()
	scheme := runtime.NewScheme()
	dyn := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(scheme, map[schema.GroupVersionResource]string{{Group: "argoproj.io", Version: "v1alpha1", Resource: "rollouts"}: "RolloutList"}, rolloutWithHashes("canary", "stable"))
	pod := canaryPod("p-canary-a", "canary", "10.0.0.1")
	pod.Labels["app"] = "web"
	kube := kubefake.NewClientset(pod, canaryPod("p-other", "canary", "10.0.0.2"))
	a := adapters.NewK8sForensicPodAdapter(dyn, kube, "ns", 100, time.Second)
	if err := a.IsolateCanaryPod(ctx, "t-1", "r1", "p-canary-a", time.Hour); err != nil {
		t.Fatalf("isolate: %v", err)
	}
	if _, err := a.ListQuarantinedPods(ctx); err == nil {
		t.Fatal("listing before the watch has started must fail instead of looking like an empty cluster")
	}
	watchCtx, stop := context.WithCancel(ctx)
	defer stop()
	if err := a.WatchQuarantinedPods(watchCtx); err != nil {
		t.Fatalf("watch: %v", err)
	}
	listed, err := a.ListQuarantinedPods(ctx)
	if err != nil || len(listed) != 1 || listed[0].Name != "p-canary-a" || listed[0].RolloutID != "r1" || listed[0].ExpiresAt.IsZero() {
		t.Fatalf("only the quarantined pod, with its rollout and expiry, must be listed: %+v err=%v", listed, err)
	}
	policies, _ := kube.NetworkingV1().NetworkPolicies("ns").List(ctx, metav1.ListOptions{})
	if len(policies.Items) != 1 || len(policies.Items[0].Spec.Ingress) != 0 || len(policies.Items[0].Spec.Egress) != 0 {
		t.Fatalf("exactly one deny-all policy must be applied on quarantine: %+v", policies.Items)
	}
	if err := a.DeleteQuarantinedPod(ctx, "p-canary-a"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if left, _ := kube.NetworkingV1().NetworkPolicies("ns").List(ctx, metav1.ListOptions{}); len(left.Items) != 0 {
		t.Fatalf("reaper must remove the deny-all policy with the pod: %+v", left.Items)
	}
	if _, gErr := kube.CoreV1().Pods("ns").Get(ctx, "p-canary-a", metav1.GetOptions{}); gErr == nil {
		t.Fatal("quarantined pod must be gone")
	}
	if err := a.DeleteQuarantinedPod(ctx, "p-canary-a"); err != nil {
		t.Fatalf("deleting something already gone must succeed: %v", err)
	}
	if err := a.DeleteQuarantinedPod(ctx, "Bad_Name"); err == nil {
		t.Fatal("invalid pod name must be rejected")
	}
}

type countingReaper struct {
	calls     int
	watchErr  error
	watchCall int
}

func (c *countingReaper) WatchQuarantinedPods(context.Context) error {
	c.watchCall++
	return c.watchErr
}

func (c *countingReaper) ReapExpiredQuarantines(context.Context) (int, error) {
	c.calls++
	return 0, nil
}

func TestQuarantineReaperLifecycleRunsReaperAndTracksReadiness(t *testing.T) {
	reaper := &countingReaper{}
	lc := lifecycle.NewQuarantineReaperLifecycle(reaper, time.Hour, time.Second)
	lc.RunOnce(context.Background())
	if reaper.calls != 1 {
		t.Fatalf("one tick must call the reaper once, got %d", reaper.calls)
	}
	if lc.Ready() {
		t.Fatal("not ready before Start")
	}
	if err := lc.Start(context.Background()); err != nil || !lc.Ready() || reaper.watchCall != 1 {
		t.Fatalf("start must warm the watch and become ready: ready=%v watch=%d err=%v", lc.Ready(), reaper.watchCall, err)
	}
	if err := lc.Stop(context.Background()); err != nil || lc.Ready() {
		t.Fatalf("stop: ready=%v err=%v", lc.Ready(), err)
	}
}

func TestQuarantineReaperLifecycleStartFailsWhenWatchCannotStart(t *testing.T) {
	reaper := &countingReaper{watchErr: errors.New("cache did not sync")}
	lc := lifecycle.NewQuarantineReaperLifecycle(reaper, time.Hour, time.Second)
	if err := lc.Start(context.Background()); err == nil || lc.Ready() {
		t.Fatalf("a worker that cannot read the cluster must not report ready: ready=%v err=%v", lc.Ready(), err)
	}
}

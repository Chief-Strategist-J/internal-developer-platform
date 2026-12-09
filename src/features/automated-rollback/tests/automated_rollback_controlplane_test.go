/*
ALGORITHM & ARCHITECTURE BLUEPRINT: AUTOMATED ROLLBACK CONTROL-PLANE ADAPTER TESTS (V.3 role 13, RB-01, RB-04)

1. Purpose:
   - Proves the Prometheus drain check and the Argo CD convergence check decide from the response body,
     never from the HTTP status alone, and fail closed on empty, malformed or non-zero data.
2. Invariants:
   - Zero inline comments inside function bodies.
*/

package tests

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"

	"internal-developer-platform/src/features/automated-rollback/internal/contracts"
	"internal-developer-platform/src/features/automated-rollback/internal/domain/rules"
	"internal-developer-platform/src/features/automated-rollback/internal/infrastructure/adapters"
)

func serveBody(t *testing.T, status int, body string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestPrometheusDrainDecidesFromSampleValue(t *testing.T) {
	cases := []struct {
		name   string
		status int
		body   string
		want   bool
		fails  bool
	}{
		{"zero rate drained", 200, `{"status":"success","data":{"result":[{"value":[1,"0"]}]}}`, true, false},
		{"non-zero rate not drained", 200, `{"status":"success","data":{"result":[{"value":[1,"0.4"]}]}}`, false, false},
		{"any non-zero series not drained", 200, `{"status":"success","data":{"result":[{"value":[1,"0"]},{"value":[1,"2"]}]}}`, false, false},
		{"empty result is not drained", 200, `{"status":"success","data":{"result":[]}}`, false, false},
		{"error status is an error", 200, `{"status":"error","data":{"result":[{"value":[1,"0"]}]}}`, false, true},
		{"malformed body is an error", 200, `not json`, false, true},
		{"non-string sample is an error", 200, `{"status":"success","data":{"result":[{"value":[1,0]}]}}`, false, true},
		{"non-200 is an error", 503, `{"status":"success","data":{"result":[{"value":[1,"0"]}]}}`, false, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := serveBody(t, tc.status, tc.body)
			adapter := adapters.NewHTTPPrometheusSignalsAdapter(srv.URL, 2*time.Second)
			got, err := adapter.VerifyCanaryRPSZero(context.Background(), "tenant-a", "svc", "rollout-1")
			if (err != nil) != tc.fails {
				t.Fatalf("error = %v, want error: %v", err, tc.fails)
			}
			if got != tc.want {
				t.Fatalf("drained = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestArgoCDConvergenceRequiresSyncedRevisionAndHealth(t *testing.T) {
	const sha = "abc123"
	cases := []struct {
		name   string
		status int
		sha    string
		body   string
		want   bool
		fails  bool
	}{
		{"synced healthy at target", 200, sha, `{"status":{"sync":{"status":"Synced","revision":"abc123"},"health":{"status":"Healthy"}}}`, true, false},
		{"wrong revision", 200, sha, `{"status":{"sync":{"status":"Synced","revision":"def456"},"health":{"status":"Healthy"}}}`, false, false},
		{"out of sync", 200, sha, `{"status":{"sync":{"status":"OutOfSync","revision":"abc123"},"health":{"status":"Healthy"}}}`, false, false},
		{"degraded", 200, sha, `{"status":{"sync":{"status":"Synced","revision":"abc123"},"health":{"status":"Degraded"}}}`, false, false},
		{"malformed body is an error", 200, sha, `{`, false, true},
		{"empty target sha", 200, "", `{"status":{"sync":{"status":"Synced","revision":""},"health":{"status":"Healthy"}}}`, false, false},
		{"non-200 is an error", 500, sha, `{"status":{"sync":{"status":"Synced","revision":"abc123"},"health":{"status":"Healthy"}}}`, false, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := serveBody(t, tc.status, tc.body)
			adapter := adapters.NewHTTPArgoCDGitOpsAdapter(srv.URL, "", 2*time.Second)
			got, err := adapter.VerifyRevisionSynced(context.Background(), "tenant-a", "svc", tc.sha)
			if (err != nil) != tc.fails {
				t.Fatalf("error = %v, want error: %v", err, tc.fails)
			}
			if got != tc.want {
				t.Fatalf("converged = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestGitRevertAdapterUsesConfiguredRepositoryAndReadsPullRequestURL(t *testing.T) {
	var gotPath, gotAuth, gotBase string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		var body map[string]string
		_ = json.NewDecoder(r.Body).Decode(&body)
		gotBase = body["base"]
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"html_url":"https://git.example.test/org/repo/pull/7"}`))
	}))
	t.Cleanup(srv.Close)
	adapter := adapters.NewHTTPGitRevertAdapter(srv.URL, "tok", "org/repo", "release", 2*time.Second)
	in := contracts.TriggerRollbackInput{ServiceName: "svc", AbortedSHA: "abc123"}
	url, err := adapter.OpenSignedRevertPR(context.Background(), in)
	if err != nil || url != "https://git.example.test/org/repo/pull/7" {
		t.Fatalf("url = %q err = %v", url, err)
	}
	if gotPath != "/repos/org/repo/pulls" || gotAuth != "Bearer tok" || gotBase != "release" {
		t.Fatalf("path=%q auth=%q base=%q", gotPath, gotAuth, gotBase)
	}
}

func TestGitRevertAdapterMapsProviderFailures(t *testing.T) {
	cases := []struct {
		name   string
		status int
		body   string
	}{
		{"unauthorized", 401, `{}`},
		{"throttled", 429, `{}`},
		{"server error", 502, `{}`},
		{"validation", 422, `{}`},
		{"created without url", 201, `{}`},
		{"created with malformed body", 201, `not json`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := serveBody(t, tc.status, tc.body)
			adapter := adapters.NewHTTPGitRevertAdapter(srv.URL, "tok", "org/repo", "main", 2*time.Second)
			url, err := adapter.OpenSignedRevertPR(context.Background(), contracts.TriggerRollbackInput{ServiceName: "svc", AbortedSHA: "abc123"})
			if err == nil || url != "" {
				t.Fatalf("expected error and empty url, got url=%q err=%v", url, err)
			}
		})
	}
}

func TestFreezeGateBlocksRolledBackSHAAndOpenBreakerWithoutAssumingPreflight(t *testing.T) {
	frozen := &contracts.ServiceFreeze{FrozenUntilNewSHA: true, LastRolledBackSHA: "bad", RolledBackSHAs: []string{"bad"}}
	blocked := rules.EvaluateFreezeGate("bad", frozen)
	if blocked.Allowed || len(blocked.Reasons) == 0 {
		t.Fatalf("expected rolled-back SHA blocked, got %+v", blocked)
	}
	open := rules.EvaluateFreezeGate("new", &contracts.ServiceFreeze{BreakerState: contracts.BreakerOpen})
	if open.Allowed {
		t.Fatalf("expected open breaker to block, got %+v", open)
	}
	clear := rules.EvaluateFreezeGate("new", nil)
	if !clear.Allowed {
		t.Fatalf("expected no freeze record to allow, got %+v", clear)
	}
}

func rolloutObject(spec, status map[string]any) *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "argoproj.io/v1alpha1", "kind": "Rollout",
		"metadata": map[string]any{"name": "r1", "namespace": "ns"},
		"spec":     spec, "status": status,
	}}
}

func replicaSetObject(name, hash string, available int64) *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "apps/v1", "kind": "ReplicaSet",
		"metadata": map[string]any{"name": name, "namespace": "ns", "labels": map[string]any{"rollouts-pod-template-hash": hash}},
		"status":   map[string]any{"availableReplicas": available},
	}}
}

func fakeCluster(objs ...runtime.Object) *dynamicfake.FakeDynamicClient {
	scheme := runtime.NewScheme()
	return dynamicfake.NewSimpleDynamicClientWithCustomListKinds(scheme, map[schema.GroupVersionResource]string{
		{Group: "argoproj.io", Version: "v1alpha1", Resource: "rollouts"}: "RolloutList",
		{Group: "apps", Version: "v1", Resource: "replicasets"}:           "ReplicaSetList",
	}, objs...)
}

func TestRolloutStableCapacityRequiresFullyAvailableStableReplicaSet(t *testing.T) {
	cases := []struct {
		name    string
		status  map[string]any
		sets    []runtime.Object
		wantErr bool
	}{
		{"full capacity", map[string]any{"stableRS": "h1"}, []runtime.Object{replicaSetObject("rs1", "h1", 3)}, false},
		{"capacity split across sets", map[string]any{"stableRS": "h1"}, []runtime.Object{replicaSetObject("rs1", "h1", 2), replicaSetObject("rs2", "h1", 1)}, false},
		{"short of desired", map[string]any{"stableRS": "h1"}, []runtime.Object{replicaSetObject("rs1", "h1", 2)}, true},
		{"canary replicas do not count", map[string]any{"stableRS": "h1"}, []runtime.Object{replicaSetObject("rs1", "h1", 1), replicaSetObject("rs2", "h2", 5)}, true},
		{"no stable replica set", map[string]any{}, nil, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			objs := append([]runtime.Object{rolloutObject(map[string]any{"replicas": int64(3)}, tc.status)}, tc.sets...)
			adapter := adapters.NewK8sArgoRolloutsAdapter(fakeCluster(objs...), "ns", time.Second)
			err := adapter.VerifyStableCapacity(context.Background(), "t", "svc", "r1")
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tc.wantErr)
			}
		})
	}
}

func TestRolloutScaleDownGuardRequiresAbortAndDelayAtLeastDrain(t *testing.T) {
	canary := func(delay any) map[string]any {
		strategy := map[string]any{"canary": map[string]any{}}
		if delay != nil {
			strategy["canary"].(map[string]any)["abortScaleDownDelaySeconds"] = delay
		}
		return map[string]any{"replicas": int64(3), "strategy": strategy}
	}
	cases := []struct {
		name    string
		spec    map[string]any
		status  map[string]any
		wantErr bool
	}{
		{"aborted with delay at drain", canary(int64(30)), map[string]any{"abort": true}, false},
		{"aborted with delay above drain", canary(int64(60)), map[string]any{"abort": true}, false},
		{"delay below drain", canary(int64(10)), map[string]any{"abort": true}, true},
		{"delay unset", canary(nil), map[string]any{"abort": true}, true},
		{"not aborted", canary(int64(30)), map[string]any{}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			adapter := adapters.NewK8sArgoRolloutsAdapter(fakeCluster(rolloutObject(tc.spec, tc.status)), "ns", 30*time.Second)
			err := adapter.ScaleDownCanary(context.Background(), "t", "svc", "r1")
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tc.wantErr)
			}
		})
	}
}

func TestRolloutAbortOnlySetsStatusAndLeavesStepsToGitOps(t *testing.T) {
	steps := []any{map[string]any{"setWeight": int64(20)}}
	spec := map[string]any{"replicas": int64(3), "strategy": map[string]any{"canary": map[string]any{"steps": steps}}}
	cluster := fakeCluster(rolloutObject(spec, map[string]any{}))
	adapter := adapters.NewK8sArgoRolloutsAdapter(cluster, "ns", time.Second)
	if err := adapter.SetCanaryWeightZero(context.Background(), "t", "svc", "r1"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	got, err := cluster.Resource(schema.GroupVersionResource{Group: "argoproj.io", Version: "v1alpha1", Resource: "rollouts"}).Namespace("ns").Get(context.Background(), "r1", metav1.GetOptions{})
	if err != nil {
		t.Fatalf("get rollout: %v", err)
	}
	aborted, _, _ := unstructured.NestedBool(got.Object, "status", "abort")
	gotSteps, _, _ := unstructured.NestedSlice(got.Object, "spec", "strategy", "canary", "steps")
	if !aborted || len(gotSteps) != 1 {
		t.Fatalf("abort=%v steps=%v; expected abort set and spec steps untouched", aborted, gotSteps)
	}
}

func TestRolloutQuarantineReturnsErrorInsteadOfFakePod(t *testing.T) {
	adapter := adapters.NewK8sArgoRolloutsAdapter(fakeCluster(), "ns", time.Second)
	pod, err := adapter.IsolateQuarantinedPod(context.Background(), "t", "svc", "r1")
	if err == nil || pod != "" {
		t.Fatalf("expected an error and no pod name, got pod=%q err=%v", pod, err)
	}
}

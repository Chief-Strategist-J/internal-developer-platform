/*
ALGORITHM & ARCHITECTURE BLUEPRINT: AUTOMATED ROLLBACK FORENSICS, PEER CHECK & FLAG TESTS (V.3 role 13, OB-90, OB-91)

1. Purpose:
   - Verifies D-RB-QUARANTINE (capture then delete, heap dump only with approval), D-RB-EXTERNAL (shared-dependency pause)
     and D-RB-FLAGS (flag step never blocks completion, never marks REVERTED) through the real service pipeline.
2. Invariants:
   - Zero inline comments inside function bodies.
*/

package tests

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"internal-developer-platform/src/features/automated-rollback/internal/contracts"
	"internal-developer-platform/src/features/automated-rollback/internal/domain/rules"
	"internal-developer-platform/src/features/automated-rollback/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/automated-rollback/internal/service"
)

type recordingStore struct {
	mu   sync.Mutex
	keys []string
	err  error
}

func (r *recordingStore) PutObject(_ context.Context, _, key string, _ []byte) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.err != nil {
		return "", r.err
	}
	r.keys = append(r.keys, key)
	return "mem://bucket/" + key, nil
}

type recordingPods struct {
	deleted     []string
	isolated    []string
	quarantined []contracts.QuarantinedPod
	reaped      []string
	listErr     error
	deleteErr   error
}

func (r *recordingPods) ListCanaryPods(context.Context, string, string, string) ([]contracts.CanaryPod, error) {
	return []contracts.CanaryPod{{Name: "canary-abc-1", IP: "10.0.0.7"}}, nil
}

func (r *recordingPods) CollectPodLogs(context.Context, string) ([]byte, error) {
	return []byte("log line"), nil
}

func (r *recordingPods) WatchQuarantinedPods(context.Context) error { return nil }

func (r *recordingPods) IsolateCanaryPod(_ context.Context, _, _, name string, _ time.Duration) error {
	r.isolated = append(r.isolated, name)
	return nil
}

func (r *recordingPods) ListQuarantinedPods(context.Context) ([]contracts.QuarantinedPod, error) {
	return r.quarantined, r.listErr
}

func (r *recordingPods) DeleteQuarantinedPod(_ context.Context, name string) error {
	r.reaped = append(r.reaped, name)
	return r.deleteErr
}

func (r *recordingPods) DeleteCanaryPod(_ context.Context, name string) error {
	r.deleted = append(r.deleted, name)
	return nil
}

type recordingFlags struct {
	called [][]string
	err    error
}

func (r *recordingFlags) DisableFlags(_ context.Context, _, _ string, flags []string) error {
	r.called = append(r.called, flags)
	return r.err
}

type fixedPeers struct {
	samples []contracts.PeerSample
	err     error
}

func (f fixedPeers) PeerErrorSamples(context.Context, string, string, string) ([]contracts.PeerSample, error) {
	return f.samples, f.err
}

func forensicTrigger(approver string, flags []string) contracts.TriggerRollbackInput {
	return contracts.TriggerRollbackInput{
		TenantID: "t-1", ServiceName: "svc", RolloutID: "r-1", AbortedSHA: "aaaa1111", TargetSHA: "bbbb2222",
		Mode: contracts.RollbackModeCanaryAbort, Reason: "regression", QuarantinePod: true,
		HeapDumpApprovedBy: approver, FeatureFlags: flags,
	}
}

func runForensicAbort(t *testing.T, deps service.ServiceDeps, in contracts.TriggerRollbackInput) contracts.RollbackEvent {
	t.Helper()
	ctx := context.Background()
	fk := adapters.NewFakeControlPlaneAdapter()
	deps.Repo = adapters.NewMemoryRepositoryAdapter()
	deps.Rollout, deps.GitOps, deps.GitRevert, deps.Signals, deps.Policy = fk, fk, fk, fk, testPolicy()
	deps.ForensicTelemetry = fk
	deps.Wait, deps.Spawn = noWait, runInline
	svc := service.NewAutomatedRollbackService(deps)
	ev, err := svc.TriggerRollback(ctx, in)
	if err != nil {
		t.Fatalf("trigger: %v", err)
	}
	done, gErr := svc.GetRollback(ctx, in.TenantID, ev.PublicID)
	if gErr != nil {
		t.Fatalf("get: %v", gErr)
	}
	return *done
}

func TestForensicCaptureStoresTenantScopedArtifactsThenDeletesPod(t *testing.T) {
	store, pods := &recordingStore{}, &recordingPods{}
	done := runForensicAbort(t, service.ServiceDeps{ForensicPods: pods, ForensicStore: store}, forensicTrigger("", nil))
	want := []string{"logs.txt", "traces.json", "cpu.pprof"}
	if len(store.keys) != len(want) {
		t.Fatalf("expected logs, traces and cpu profile only, got %v", store.keys)
	}
	for i, suffix := range want {
		if !strings.HasPrefix(store.keys[i], "tenants/t-1/rollbacks/"+done.PublicID+"/") || !strings.HasSuffix(store.keys[i], suffix) {
			t.Fatalf("artifact %d is not tenant scoped under the rollback id: %s", i, store.keys[i])
		}
	}
	if len(pods.isolated) != 1 || pods.isolated[0] != "canary-abc-1" || len(pods.deleted) != 0 {
		t.Fatalf("pod must be isolated, not deleted, once the bundle is complete: isolated=%v deleted=%v", pods.isolated, pods.deleted)
	}
	if !strings.HasPrefix(done.ForensicBundleRef, "mem://bucket/tenants/t-1/rollbacks/"+done.PublicID) || strings.HasSuffix(done.ForensicBundleRef, ".txt") {
		t.Fatalf("bundle ref must be the stored prefix, got %q", done.ForensicBundleRef)
	}
}

func TestForensicHeapDumpOnlyWithPerIncidentApproval(t *testing.T) {
	denied := &recordingStore{}
	runForensicAbort(t, service.ServiceDeps{ForensicPods: &recordingPods{}, ForensicStore: denied}, forensicTrigger("", nil))
	for _, key := range denied.keys {
		if strings.HasSuffix(key, "heap.pprof") {
			t.Fatalf("heap dump captured without approval: %v", denied.keys)
		}
	}
	approved := &recordingStore{}
	runForensicAbort(t, service.ServiceDeps{ForensicPods: &recordingPods{}, ForensicStore: approved}, forensicTrigger("secops-oncall", nil))
	if len(approved.keys) != 4 || !strings.HasSuffix(approved.keys[3], "heap.pprof") {
		t.Fatalf("approved incident must also capture the heap dump: %v", approved.keys)
	}
}

func TestForensicCaptureFailureStillIsolatesPodAndAbortCompletes(t *testing.T) {
	pods := &recordingPods{}
	store := &recordingStore{err: errors.New("object store down")}
	done := runForensicAbort(t, service.ServiceDeps{ForensicPods: pods, ForensicStore: store}, forensicTrigger("", nil))
	if len(pods.deleted) != 0 || len(pods.isolated) != 1 {
		t.Fatalf("pod holding uncaptured evidence must be kept and isolated, never deleted: isolated=%v deleted=%v", pods.isolated, pods.deleted)
	}
	if done.Status != contracts.RollbackStatusRevertPROpened || done.ForensicBundleRef != "" {
		t.Fatalf("abort must still complete without a fabricated bundle ref: %+v", done)
	}
}

func TestFeatureFlagStepNeverBlocksCompletionNorMarksReverted(t *testing.T) {
	flags := &recordingFlags{}
	ok := runForensicAbort(t, service.ServiceDeps{ForensicPods: &recordingPods{}, ForensicStore: &recordingStore{}, Flags: flags}, forensicTrigger("", []string{"new-checkout"}))
	if len(flags.called) != 1 || flags.called[0][0] != "new-checkout" || ok.Status != contracts.RollbackStatusRevertPROpened {
		t.Fatalf("flag provider must be called and the revert PR still required: %+v %v", ok, flags.called)
	}
	unchosen := adapters.NewFailClosedAdapter("no provider chosen")
	blocked := runForensicAbort(t, service.ServiceDeps{ForensicPods: &recordingPods{}, ForensicStore: &recordingStore{}, Flags: unchosen}, forensicTrigger("", []string{"new-checkout"}))
	if blocked.Status != contracts.RollbackStatusRevertPROpened {
		t.Fatalf("an unchosen flag system must not block rollback completion: %+v", blocked)
	}
}

func TestRules_ForensicPlanAndCompleteness(t *testing.T) {
	if plan := rules.PlanForensicArtifacts("  "); len(plan) != 3 {
		t.Fatalf("blank approver must not add the heap dump: %v", plan)
	}
	plan := rules.PlanForensicArtifacts("secops")
	if len(plan) != 4 || plan[3] != contracts.ForensicArtifactHeapDump {
		t.Fatalf("approved incident adds the heap dump: %v", plan)
	}
	if rules.ForensicCaptureComplete(plan, plan[:3]) || !rules.ForensicCaptureComplete(plan, plan) || rules.ForensicCaptureComplete(nil, nil) {
		t.Fatal("completeness must require every planned artifact and a non-empty plan")
	}
}

func peerPolicy() contracts.RollbackPolicyConfig {
	p := testPolicy()
	p.PeerErrThreshold, p.PeerMinDegraded = 0.05, 2
	return p
}

func failedDecision() contracts.SignalDecision {
	return rules.EvaluateSignals(contracts.SignalInput{SampleSize: 500, CanaryErrorRatio: 0.2, StableErrorRatio: 0.01}, peerPolicy())
}

func TestRules_SharedDependencyPausesInsteadOfAborting(t *testing.T) {
	failed := failedDecision()
	if !failed.ShouldAbort {
		t.Fatalf("precondition: canary regression aborts: %+v", failed)
	}
	degraded := []contracts.PeerSample{{Service: "a", ErrorRatio: 0.2}, {Service: "b", ErrorRatio: 0.3}}
	got := rules.EvaluateSharedDependency(failed, degraded, peerPolicy())
	if got.ShouldAbort || !got.PauseForHuman || got.RuleID != contracts.RuleIDEC02 {
		t.Fatalf("shared-cause outage must pause, not abort: %+v", got)
	}
	healthy := []contracts.PeerSample{{Service: "a", ErrorRatio: 0.2}, {Service: "b", ErrorRatio: 0.001}}
	if kept := rules.EvaluateSharedDependency(failed, healthy, peerPolicy()); !kept.ShouldAbort {
		t.Fatalf("fewer degraded peers than the minimum keeps the abort: %+v", kept)
	}
	unhealthy := rules.EvaluateSignals(contracts.SignalInput{SampleSize: 500, PodUnhealthy: true}, peerPolicy())
	if kept := rules.EvaluateSharedDependency(unhealthy, degraded, peerPolicy()); !kept.ShouldAbort {
		t.Fatalf("a crashing canary pod is never blamed on a dependency: %+v", kept)
	}
}

func signalInputWithDependency() contracts.SignalInput {
	return contracts.SignalInput{
		TenantID: "t-1", ServiceName: "svc", RolloutID: "r-1", CanarySHA: "aaaa1111", StableSHA: "bbbb2222",
		SampleSize: 500, CanaryErrorRatio: 0.2, StableErrorRatio: 0.01, Dependency: "payments-db",
	}
}

func TestService_EvaluateSignalsConsultsPeersOnlyWhenDependencyGiven(t *testing.T) {
	fk := adapters.NewFakeControlPlaneAdapter()
	peers := fixedPeers{samples: []contracts.PeerSample{{Service: "a", ErrorRatio: 0.4}, {Service: "b", ErrorRatio: 0.4}}}
	svc := service.NewAutomatedRollbackService(service.ServiceDeps{Repo: adapters.NewMemoryRepositoryAdapter(), Rollout: fk, GitOps: fk, GitRevert: fk, Signals: fk, Peers: peers, Policy: peerPolicy()})
	paused, err := svc.EvaluateSignals(context.Background(), signalInputWithDependency())
	if err != nil || paused.ShouldAbort || !paused.PauseForHuman {
		t.Fatalf("dependency-wide degradation must pause: %+v err=%v", paused, err)
	}
	plain := signalInputWithDependency()
	plain.Dependency = ""
	aborted, err := svc.EvaluateSignals(context.Background(), plain)
	if err != nil || !aborted.ShouldAbort {
		t.Fatalf("no dependency means no peer check, so the abort stands: %+v err=%v", aborted, err)
	}
}

func TestService_PeerCheckFailsClosedAndPeerOutageKeepsAbort(t *testing.T) {
	fk := adapters.NewFakeControlPlaneAdapter()
	unset := service.NewAutomatedRollbackService(service.ServiceDeps{Repo: adapters.NewMemoryRepositoryAdapter(), Rollout: fk, GitOps: fk, GitRevert: fk, Signals: fk, Peers: fk, Policy: testPolicy()})
	if _, err := unset.EvaluateSignals(context.Background(), signalInputWithDependency()); err == nil || !strings.Contains(err.Error(), "peer_err_threshold") {
		t.Fatalf("missing peer policy must fail closed naming its parameters: %v", err)
	}
	down := service.NewAutomatedRollbackService(service.ServiceDeps{Repo: adapters.NewMemoryRepositoryAdapter(), Rollout: fk, GitOps: fk, GitRevert: fk, Signals: fk, Peers: fixedPeers{err: errors.New("prometheus down")}, Policy: peerPolicy()})
	got, err := down.EvaluateSignals(context.Background(), signalInputWithDependency())
	if err != nil || !got.ShouldAbort {
		t.Fatalf("unknown peer state must keep the safe abort: %+v err=%v", got, err)
	}
}

func TestSchema_ForensicKeyFlagAndApprovalValidation(t *testing.T) {
	if key, err := contracts.ForensicObjectKey("tenant-1", "rbevt_0123456789abcdef01234567", contracts.ForensicArtifactLogs); err != nil || key != "tenants/tenant-1/rollbacks/rbevt_0123456789abcdef01234567/logs.txt" {
		t.Fatalf("unexpected key %q err=%v", key, err)
	}
	if _, err := contracts.ForensicObjectKey("../other", "rbevt_0123456789abcdef01234567", contracts.ForensicArtifactLogs); err == nil {
		t.Fatal("a tenant id with path traversal must be rejected")
	}
	in := forensicTrigger("", []string{"bad flag!"})
	if _, err := contracts.ValidateTriggerRollbackInput(in); err == nil {
		t.Fatal("a flag name outside the identifier pattern must be rejected")
	}
	in = forensicTrigger("secops", []string{"f1", "f1"})
	in.QuarantinePod = false
	if _, err := contracts.ValidateTriggerRollbackInput(in); err == nil {
		t.Fatal("a heap dump approval without a forensic pod must be rejected")
	}
	in.QuarantinePod = true
	clean, err := contracts.ValidateTriggerRollbackInput(in)
	if err != nil || len(clean.FeatureFlags) != 1 {
		t.Fatalf("duplicate flags collapse to one: %+v err=%v", clean, err)
	}
}

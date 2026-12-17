/*
ALGORITHM & ARCHITECTURE BLUEPRINT: FORENSIC, PEER AND FLAG FAIL-CLOSED ADAPTERS (V.3 role 11, I-03, Invariant A)

1. Purpose:
   - Gives the forensic, peer-signal and feature-flag ports a fail-closed adapter for unconfigured or unchosen systems
     (D-RB-FLAGS has no provider chosen).
2. Invariants:
   - A fail-closed adapter always returns an unavailable error naming the reason; it never reports success.
   - Zero inline comments below this header.
*/

package adapters

import (
	"context"
	"time"

	"internal-developer-platform/src/features/automated-rollback/internal/contracts"
	"internal-developer-platform/src/infra/observability/instrument"
)

func (f *FailClosedAdapter) unavailable(ctx context.Context, op string) error {
	return instrument.ClientSpan(ctx, "automated_rollback.fail_closed."+op, func(_ context.Context) error {
		return instrument.NewError("unavailable", f.reason)
	})
}

func (f *FailClosedAdapter) ListCanaryPods(ctx context.Context, _, _, _ string) ([]contracts.CanaryPod, error) {
	return nil, f.unavailable(ctx, "list_canary_pods")
}

func (f *FailClosedAdapter) CollectPodLogs(ctx context.Context, _ string) ([]byte, error) {
	return nil, f.unavailable(ctx, "collect_pod_logs")
}

func (f *FailClosedAdapter) WatchQuarantinedPods(ctx context.Context) error {
	return f.unavailable(ctx, "watch_quarantined_pods")
}

func (f *FailClosedAdapter) IsolateCanaryPod(ctx context.Context, _, _, _ string, _ time.Duration) error {
	return f.unavailable(ctx, "isolate_canary_pod")
}

func (f *FailClosedAdapter) ListQuarantinedPods(ctx context.Context) ([]contracts.QuarantinedPod, error) {
	return nil, f.unavailable(ctx, "list_quarantined_pods")
}

func (f *FailClosedAdapter) DeleteQuarantinedPod(ctx context.Context, _ string) error {
	return f.unavailable(ctx, "delete_quarantined_pod")
}

func (f *FailClosedAdapter) DeleteCanaryPod(ctx context.Context, _ string) error {
	return f.unavailable(ctx, "delete_canary_pod")
}

func (f *FailClosedAdapter) CollectTraces(ctx context.Context, _ string) ([]byte, error) {
	return nil, f.unavailable(ctx, "collect_traces")
}

func (f *FailClosedAdapter) CollectProfile(ctx context.Context, _ string, _ contracts.ForensicArtifact) ([]byte, error) {
	return nil, f.unavailable(ctx, "collect_profile")
}

func (f *FailClosedAdapter) PutObject(ctx context.Context, _, _ string, _ []byte) (string, error) {
	return "", f.unavailable(ctx, "put_object")
}

func (f *FailClosedAdapter) PeerErrorSamples(ctx context.Context, _, _, _ string) ([]contracts.PeerSample, error) {
	return nil, f.unavailable(ctx, "peer_error_samples")
}

func (f *FailClosedAdapter) DisableFlags(ctx context.Context, _, _ string, _ []string) error {
	return f.unavailable(ctx, "disable_flags")
}

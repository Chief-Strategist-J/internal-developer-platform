/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DETERMINISTIC DEV/SANDBOX CONTROL PLANE FAKES (V.3 role 11, OB v4.0)

1. Purpose:
   - Provides deterministic fake implementations of RolloutPort, GitOpsPort, GitRevertPort,
     and SignalsPort with full OB v4.0 ClientSpans for local sandbox and golden span-tree verification.
2. Invariants:
   - Never used in production mode (fail-closed adapter replaces fakes in production).
   - Zero inline comments below this header.
*/

package adapters

import (
	"context"
	"fmt"

	"internal-developer-platform/src/features/automated-rollback/internal/contracts"
	"internal-developer-platform/src/infra/observability/instrument"
)

type FakeControlPlaneAdapter struct{}

func NewFakeControlPlaneAdapter() *FakeControlPlaneAdapter {
	return &FakeControlPlaneAdapter{}
}

func (f *FakeControlPlaneAdapter) SetCanaryWeightZero(ctx context.Context, _, _, _ string) error {
	return instrument.ClientSpan(ctx, "PATCH fake_rollout weight_zero", func(_ context.Context) error { return nil })
}

func (f *FakeControlPlaneAdapter) VerifyStableCapacity(ctx context.Context, _, _, _ string) error {
	return instrument.ClientSpan(ctx, "GET fake_rollout verify_stable", func(_ context.Context) error { return nil })
}

func (f *FakeControlPlaneAdapter) ScaleDownCanary(ctx context.Context, _, _, _ string) error {
	return instrument.ClientSpan(ctx, "PATCH fake_rollout scale_down", func(_ context.Context) error { return nil })
}

func (f *FakeControlPlaneAdapter) IsolateQuarantinedPod(ctx context.Context, tenantID, serviceName, rolloutID string) (string, error) {
	return instrument.ClientSpanResult(ctx, "POST fake_rollout quarantine_pod", func(_ context.Context) (string, error) {
		return fmt.Sprintf("pod-%s-%s-%s-quarantined", tenantID, serviceName, rolloutID), nil
	})
}

func (f *FakeControlPlaneAdapter) VerifyRevisionSynced(ctx context.Context, _, _, targetSHA string) (bool, error) {
	return instrument.ClientSpanResult(ctx, "GET fake_argocd verify_sync", func(_ context.Context) (bool, error) {
		return targetSHA != "", nil
	})
}

func (f *FakeControlPlaneAdapter) OpenSignedRevertPR(ctx context.Context, in contracts.TriggerRollbackInput) (string, error) {
	return instrument.ClientSpanResult(ctx, "POST fake_git open_revert_pr", func(_ context.Context) (string, error) {
		return fmt.Sprintf("https://git.internal/org/%s/pulls/revert-%s", in.ServiceName, in.AbortedSHA), nil
	})
}

func (f *FakeControlPlaneAdapter) VerifyCanaryRPSZero(ctx context.Context, _, _, _ string) (bool, error) {
	return instrument.ClientSpanResult(ctx, "GET fake_prometheus verify_rps_zero", func(_ context.Context) (bool, error) {
		return true, nil
	})
}

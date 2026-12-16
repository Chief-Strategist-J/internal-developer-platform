/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INFRASTRUCTURE AS CODE UNCONFIGURED ADAPTER (FAIL CLOSED) (V.3 role 11, G-07)

1. Purpose:
   - Stand-in for every outbound port whose real adapter is not configured or whose kill switch is set; each call answers a typed unavailable PortError so the boundary returns 503 with Retry-After.
2. Invariants:
   - No call ever succeeds and no event is ever reported as published through this adapter.
   - Zero inline comments below this header.
*/

package adapters

import (
	"context"

	"internal-developer-platform/src/features/infrastructure-as-code/internal/contracts"
	"internal-developer-platform/src/shared/kernel"
)

type UnconfiguredAdapter struct {
	reason string
}

func NewUnconfiguredAdapter(reason string) *UnconfiguredAdapter {
	return &UnconfiguredAdapter{reason: reason}
}

func (a *UnconfiguredAdapter) fail() error {
	return &kernel.PortError{Kind: kernel.PortErrorUnavailable, Message: "dependency not configured: " + a.reason, Cause: contracts.ErrNotConfigured, Retryable: true}
}

func (a *UnconfiguredAdapter) Plan(context.Context, contracts.PlanRequest) (contracts.PlanResult, error) {
	return contracts.PlanResult{}, a.fail()
}

func (a *UnconfiguredAdapter) Apply(context.Context, contracts.Run, contracts.RunnerIdentity, string) (contracts.ApplyResult, error) {
	return contracts.ApplyResult{}, a.fail()
}

func (a *UnconfiguredAdapter) Verify(context.Context, contracts.Run, contracts.RunnerIdentity, string) (bool, error) {
	return false, a.fail()
}

func (a *UnconfiguredAdapter) Drift(context.Context, string, string, contracts.RunnerIdentity) (contracts.DriftScan, error) {
	return contracts.DriftScan{}, a.fail()
}

func (a *UnconfiguredAdapter) Monthly(context.Context, contracts.Module, string, string) (float64, error) {
	return 0, a.fail()
}

func (a *UnconfiguredAdapter) CommitConfig(context.Context, contracts.Run, string, string) (string, error) {
	return "", a.fail()
}

func (a *UnconfiguredAdapter) Inspect(context.Context, string) (contracts.StateMeta, error) {
	return contracts.StateMeta{}, a.fail()
}

func (a *UnconfiguredAdapter) Restore(context.Context, string, string, string) error {
	return a.fail()
}

func (a *UnconfiguredAdapter) Publish(context.Context, contracts.OutboxEvent) error {
	return a.fail()
}

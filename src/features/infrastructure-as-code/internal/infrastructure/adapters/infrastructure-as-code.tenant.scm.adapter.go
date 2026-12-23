/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INFRASTRUCTURE AS CODE PER-TENANT SCM ADAPTER (V.3 role 11, I-146)

1. Purpose:
   - SCMPort that resolves the tenant's own source-control targets at call time and commits the stack config to each: GitHub targets through the GitHub adapter, GitLab targets through the GitLab adapter.
2. Invariants:
   - Provider, repository, branch and credential come from the tenant's stored connections, never from server configuration.
   - No resolvable target (or an unknown provider only) answers the typed unavailable error; the returned commit ref is the first target's; a failing target fails the call and per-key idempotency makes the retry safe.
   - Zero inline comments below this header.
*/

package adapters

import (
	"context"

	"internal-developer-platform/src/features/infrastructure-as-code/internal/contracts"
	"internal-developer-platform/src/features/infrastructure-as-code/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/observability/instrument"
)

type TenantSCMAdapter struct {
	targets ports.SCMTargetPort
	layout  SCMLayout
	exec    *resilience.ResilienceExecutor
	absent  *UnconfiguredAdapter
}

func NewTenantSCMAdapter(targets ports.SCMTargetPort, layout SCMLayout, cfg resilience.ResilienceConfig) *TenantSCMAdapter {
	return &TenantSCMAdapter{
		targets: targets, layout: layout, exec: resilience.NewResilienceExecutor(cfg),
		absent: NewUnconfiguredAdapter("tenant source-control connection with repository " + contracts.SCMServiceRef),
	}
}

func (a *TenantSCMAdapter) provider(t contracts.SCMTarget) ports.SCMPort {
	switch t.Provider {
	case contracts.SCMProviderGitHub:
		return NewGitHubSCMAdapter(t, a.layout, a.exec)
	case contracts.SCMProviderGitLab:
		return NewGitLabSCMAdapter(t, a.layout, a.exec)
	}
	return nil
}

func (a *TenantSCMAdapter) CommitConfig(ctx context.Context, run contracts.Run, config, key string) (string, error) {
	targets, err := instrument.ClientSpanResult(ctx, contracts.SpanSCMTargets, func(ctx context.Context) ([]contracts.SCMTarget, error) {
		return a.targets.Targets(ctx, run.TenantID)
	})
	if err != nil {
		return "", err
	}
	first, committed := "", false
	for _, t := range targets {
		p := a.provider(t)
		if p == nil {
			continue
		}
		ref, err := p.CommitConfig(ctx, run, config, key)
		if err != nil {
			return "", err
		}
		if !committed {
			first, committed = ref, true
		}
	}
	if !committed {
		return a.absent.CommitConfig(ctx, run, config, key)
	}
	return first, nil
}

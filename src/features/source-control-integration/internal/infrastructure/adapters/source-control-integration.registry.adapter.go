/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL PROVIDER REGISTRY ADAPTER (V.3 role 11)

 1. Role:
    - Implements ports.ProviderRegistry mapping provider kinds and CI systems to concrete adapters.
 2. Invariants:
    - Reuses shared github.Client and APIClient; never instantiates raw http.Client. Zero inline comments below this header.
*/
package adapters

import (
	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
	"internal-developer-platform/src/features/source-control-integration/internal/infrastructure/ports"
)

type RegistryAdapter struct {
	providers map[string]ports.GitProvider
	explorers map[string]ports.GitExplorer
	ciRunners map[string]ports.CIRunner
}

func NewRegistryAdapter(cfg contracts.Config, gh *GitHubAdapter) *RegistryAdapter {
	if gh == nil {
		gh = NewGitHubAdapter(cfg, nil)
	}
	return &RegistryAdapter{
		providers: map[string]ports.GitProvider{"github": gh},
		explorers: map[string]ports.GitExplorer{"github": gh},
		ciRunners: map[string]ports.CIRunner{"github-actions": gh},
	}
}

func (r *RegistryAdapter) RegisterProvider(kind string, p ports.GitProvider) {
	r.providers[kind] = p
	if exp, ok := p.(ports.GitExplorer); ok {
		r.explorers[kind] = exp
	}
}

func (r *RegistryAdapter) Provider(kind string) (ports.GitProvider, bool) {
	p, ok := r.providers[kind]
	return p, ok
}

func (r *RegistryAdapter) Explorer(kind string) (ports.GitExplorer, bool) {
	e, ok := r.explorers[kind]
	return e, ok
}

func (r *RegistryAdapter) CI(system string, spec contracts.CISpec) (ports.CIRunner, bool) {
	if runner, ok := r.ciRunners[system]; ok {
		return runner, true
	}
	if spec.Provider != "" {
		p, ok := r.providers[spec.Provider]
		return p, ok
	}
	return nil, false
}

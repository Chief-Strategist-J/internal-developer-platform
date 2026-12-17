/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INFRASTRUCTURE AS CODE <-> SOURCE CONTROL BRIDGE (X-03, I-83, Q-08)

 1. Role:
    - Implements infrastructureascode.SCMTargetPort over sourcecontrolintegration via root index imports only: the tenant's active write-enabled repositories registered for service ref infrastructure-as-code, with their connection provider, base URL, default branch and resolved token.
 2. Invariants:
    - Only the calling tenant's own connections and repositories are read; a repository whose connection is not usable, whose purposes lack write-branch, or whose provider the IaC adapters do not speak is skipped.
    - The token is resolved through the SecretStore at call time and never stored; an unresolvable credential fails the call closed.
    - Fail-closed when the source-control capability is nil, disabled by kill switch, or deadline-exhausted. Zero inline comments below this header.
*/
package bridges

import (
	"context"
	"strings"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel/attribute"

	infrastructureascode "internal-developer-platform/src/features/infrastructure-as-code"
	sourcecontrolintegration "internal-developer-platform/src/features/source-control-integration"
	"internal-developer-platform/src/shared/kernel"
)

const iacSourceControlBridgeID = "infrastructure-as-code-source-control-bridge"

type IaCSourceControlProvider interface {
	Providers() []sourcecontrolintegration.ProviderSpec
	ListConnections(ctx context.Context, q sourcecontrolintegration.ListQuery) ([]sourcecontrolintegration.Connection, error)
	ListRepositories(ctx context.Context, q sourcecontrolintegration.ListQuery) ([]sourcecontrolintegration.Repository, error)
}

type IaCSourceControlBridge struct {
	sourceControl IaCSourceControlProvider
	secrets       sourcecontrolintegration.SecretStore
	hopTimeout    time.Duration
	disabled      atomic.Bool
}

func NewIaCSourceControlBridge(sc IaCSourceControlProvider, secrets sourcecontrolintegration.SecretStore, hopTimeout time.Duration) *IaCSourceControlBridge {
	return &IaCSourceControlBridge{sourceControl: sc, secrets: secrets, hopTimeout: hopTimeout}
}

func (b *IaCSourceControlBridge) SetDisabled(disabled bool) {
	b.disabled.Store(disabled)
}

func iacSupportedProvider(kind string) bool {
	return kind == infrastructureascode.SCMProviderGitHub || kind == infrastructureascode.SCMProviderGitLab
}

func (b *IaCSourceControlBridge) baseURL(conn sourcecontrolintegration.Connection) string {
	if strings.TrimSpace(conn.BaseURL) != "" {
		return conn.BaseURL
	}
	for _, spec := range b.sourceControl.Providers() {
		if spec.Type == conn.Provider {
			return spec.DefaultBaseURL
		}
	}
	return ""
}

func (b *IaCSourceControlBridge) target(ctx context.Context, repo sourcecontrolintegration.Repository, conn sourcecontrolintegration.Connection) (infrastructureascode.SCMTarget, bool, error) {
	ref := conn.CredentialRefs[sourcecontrolintegration.CredentialKeyToken]
	if ref == "" || strings.TrimSpace(repo.DefaultBranch) == "" {
		return infrastructureascode.SCMTarget{}, false, nil
	}
	token, err := b.secrets.Resolve(ctx, repo.TenantID, ref)
	if err != nil {
		return infrastructureascode.SCMTarget{}, false, err
	}
	if token.Empty() {
		return infrastructureascode.SCMTarget{}, false, kernel.NewPortError(kernel.PortErrorUnavailable, "source control credential is empty", nil)
	}
	return infrastructureascode.SCMTarget{
		Provider: conn.Provider, BaseURL: b.baseURL(conn), Repository: repo.FullName(), Branch: repo.DefaultBranch, Token: token.Reveal(),
	}, true, nil
}

func (b *IaCSourceControlBridge) resolve(ctx context.Context, tenantID string) ([]infrastructureascode.SCMTarget, error) {
	repos, err := b.sourceControl.ListRepositories(ctx, sourcecontrolintegration.ListQuery{TenantID: tenantID, ServiceRef: infrastructureascode.SCMServiceRef})
	if err != nil || len(repos) == 0 {
		return nil, err
	}
	conns, err := b.sourceControl.ListConnections(ctx, sourcecontrolintegration.ListQuery{TenantID: tenantID})
	if err != nil {
		return nil, err
	}
	byID := make(map[string]sourcecontrolintegration.Connection, len(conns))
	for _, c := range conns {
		byID[c.PublicID] = c
	}
	var out []infrastructureascode.SCMTarget
	for _, repo := range repos {
		conn, found := byID[repo.ConnectionID]
		if !found || !conn.Usable() || !iacSupportedProvider(conn.Provider) || repo.State != sourcecontrolintegration.RepositoryActive || !repo.AllowsPurpose(sourcecontrolintegration.PurposeWriteBranch) {
			continue
		}
		t, ok, err := b.target(ctx, repo, conn)
		if err != nil {
			return nil, err
		}
		if ok {
			out = append(out, t)
		}
	}
	return out, nil
}

func (b *IaCSourceControlBridge) Targets(ctx context.Context, tenantID string) ([]infrastructureascode.SCMTarget, error) {
	spec := bridgeCallSpec{
		spanName: "bridge.iac_source_control.targets", integrationID: iacSourceControlBridgeID,
		operation: "resolve_scm_targets", hopTimeout: b.hopTimeout, disabled: &b.disabled,
		providerNil: b.sourceControl == nil || b.secrets == nil, providerName: "source control",
		attrs: []attribute.KeyValue{attribute.String("tenant.id", tenantID)},
	}
	return runBridgeCall(ctx, spec, []infrastructureascode.SCMTarget(nil), func(callCtx context.Context) ([]infrastructureascode.SCMTarget, error) {
		return b.resolve(callCtx, tenantID)
	})
}

var _ infrastructureascode.SCMTargetPort = (*IaCSourceControlBridge)(nil)

/*
ALGORITHM & ARCHITECTURE BLUEPRINT: GENERIC HTTP CONNECTOR (V.3 role 11)

 1. Role:
    - GET baseUrl+healthPath with the bearer token read from secrets-management at verify time; 2xx means connected.
*/
package adapters

import (
	"context"
	"net/http"
	"net/url"
	"strings"

	"internal-developer-platform/src/features/infrastructure-as-code/internal/contracts"
	"internal-developer-platform/src/infra/clients/resilience"
)

func (a *ConnectorAdapter) verifyHTTP(ctx context.Context, conn contracts.CloudConnection) (contracts.CloudIdentityView, error) {
	var view contracts.CloudIdentityView
	token, err := a.secrets.ReadToken(ctx, conn.TenantID, conn.CredentialReference)
	if err != nil {
		return view, err
	}
	target := strings.TrimRight(conn.BaseURL, "/") + conn.HealthPath
	client := resilience.NewGuardedHTTPClient(a.cfg.HTTPTimeout, []string{conn.AllowedPrivateCIDR})
	if _, err := a.send(ctx, connectorCall{provider: conn.Provider, tenantID: conn.TenantID, method: http.MethodGet, url: target, bearer: token, client: client}); err != nil {
		return view, err
	}
	parsed, err := url.Parse(conn.BaseURL)
	if err != nil {
		return view, refused("baseUrl is invalid")
	}
	view.Principal, view.AccountOrProj = parsed.Host, parsed.Host
	return view, nil
}

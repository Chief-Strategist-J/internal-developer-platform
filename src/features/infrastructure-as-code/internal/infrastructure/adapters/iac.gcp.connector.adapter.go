/*
ALGORITHM & ARCHITECTURE BLUEPRINT: GOOGLE CLOUD CONNECTOR (V.3 role 11)

 1. Role:
    - STS token exchange for the workload identity provider, then IAM generateAccessToken for the service account.
 2. Invariants:
    - Access tokens are never stored or logged.
*/
package adapters

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"

	"internal-developer-platform/src/features/infrastructure-as-code/internal/contracts"
)

const (
	jsonEncoded        = "application/json"
	gcpAudiencePrefix  = "//iam.googleapis.com/"
	gcpScope           = "https://www.googleapis.com/auth/cloud-platform"
	gcpGrantType       = "urn:ietf:params:oauth:grant-type:token-exchange"
	gcpRequestedType   = "urn:ietf:params:oauth:token-type:access_token"
	gcpSubjectType     = "urn:ietf:params:oauth:token-type:jwt"
	gcpServiceAccounts = "/v1/projects/-/serviceAccounts/"
)

type gcpToken struct {
	STSToken    string `json:"access_token"`
	AccessToken string `json:"accessToken"`
}

func (a *ConnectorAdapter) verifyGCP(ctx context.Context, conn contracts.CloudConnection) (contracts.CloudIdentityView, error) {
	var view contracts.CloudIdentityView
	if _, err := a.gcpAccessToken(ctx, conn); err != nil {
		return view, err
	}
	view.Principal, view.AccountOrProj = conn.ServiceAccount, conn.ProjectID
	return view, nil
}

func (a *ConnectorAdapter) gcpAccessToken(ctx context.Context, conn contracts.CloudConnection) (string, error) {
	subject, err := a.identityToken(conn.Provider)
	if err != nil {
		return "", err
	}
	federated, err := a.gcpCall(ctx, connectorCall{url: a.cfg.GCPSTSURL, tenantID: conn.TenantID}, map[string]any{
		"audience": gcpAudiencePrefix + conn.CredentialReference, "grantType": gcpGrantType, "scope": gcpScope,
		"requestedTokenType": gcpRequestedType, "subjectTokenType": gcpSubjectType, "subjectToken": subject,
	})
	if err != nil {
		return "", err
	}
	target := strings.TrimRight(a.cfg.GCPIAMCredentialsURL, "/") + gcpServiceAccounts + url.PathEscape(conn.ServiceAccount) + ":generateAccessToken"
	granted, err := a.gcpCall(ctx, connectorCall{url: target, bearer: federated.STSToken, tenantID: conn.TenantID}, map[string]any{"scope": []string{gcpScope}})
	if err == nil && granted.AccessToken == "" {
		err = unavailable("Google Cloud response could not be read", nil)
	}
	return granted.AccessToken, err
}

func (a *ConnectorAdapter) gcpCall(ctx context.Context, call connectorCall, body map[string]any) (gcpToken, error) {
	var out gcpToken
	raw, err := json.Marshal(body)
	if err != nil {
		return out, err
	}
	call.provider, call.method, call.contentType, call.body = contracts.ProviderGCP, http.MethodPost, jsonEncoded, raw
	reply, err := a.send(ctx, call)
	if err != nil {
		return out, err
	}
	if json.Unmarshal(reply, &out) != nil {
		return out, unavailable("Google Cloud response could not be read", nil)
	}
	return out, nil
}

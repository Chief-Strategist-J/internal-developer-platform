/*
ALGORITHM & ARCHITECTURE BLUEPRINT: AZURE CONNECTOR (V.3 role 11)

 1. Role:
    - client_credentials with a federated client assertion, then a read of the subscription.
 2. Invariants:
    - The access token is discarded after the check.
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

const azureAssertionType = "urn:ietf:params:oauth:client-assertion-type:jwt-bearer"

type azureReply struct {
	AccessToken    string `json:"access_token"`
	SubscriptionID string `json:"subscriptionId"`
}

func (a *ConnectorAdapter) verifyAzure(ctx context.Context, conn contracts.CloudConnection) (contracts.CloudIdentityView, error) {
	var view contracts.CloudIdentityView
	token, err := a.azureToken(ctx, conn)
	if err != nil {
		return view, err
	}
	target := strings.TrimRight(a.cfg.AzureManagementURL, "/") + "/subscriptions/" + url.PathEscape(conn.SubscriptionID) + "?api-version=" + url.QueryEscape(a.cfg.AzureManagementAPIVersion)
	sub, err := a.azureCall(ctx, connectorCall{method: http.MethodGet, url: target, bearer: token, tenantID: conn.TenantID})
	if err != nil {
		return view, err
	}
	if !strings.EqualFold(sub.SubscriptionID, conn.SubscriptionID) {
		return view, unavailable("Azure response could not be read", nil)
	}
	view.Principal, view.AccountOrProj = conn.ClientID, sub.SubscriptionID
	return view, nil
}

func (a *ConnectorAdapter) azureToken(ctx context.Context, conn contracts.CloudConnection) (string, error) {
	assertion, err := a.identityToken(conn.Provider)
	if err != nil {
		return "", err
	}
	form := url.Values{
		"client_id": {conn.ClientID}, "grant_type": {"client_credentials"}, "client_assertion": {assertion},
		"client_assertion_type": {azureAssertionType}, "scope": {strings.TrimRight(a.cfg.AzureManagementURL, "/") + "/.default"},
	}
	target := strings.TrimRight(a.cfg.AzureLoginURL, "/") + "/" + url.PathEscape(conn.AzureTenantID) + "/oauth2/v2.0/token"
	reply, err := a.azureCall(ctx, connectorCall{method: http.MethodPost, url: target, tenantID: conn.TenantID, contentType: formEncoded, body: []byte(form.Encode())})
	if err == nil && reply.AccessToken == "" {
		err = unavailable("Azure response could not be read", nil)
	}
	return reply.AccessToken, err
}

func (a *ConnectorAdapter) azureCall(ctx context.Context, call connectorCall) (azureReply, error) {
	var out azureReply
	call.provider = contracts.ProviderAzure
	raw, err := a.send(ctx, call)
	if err != nil {
		return out, err
	}
	if json.Unmarshal(raw, &out) != nil {
		return out, unavailable("Azure response could not be read", nil)
	}
	return out, nil
}

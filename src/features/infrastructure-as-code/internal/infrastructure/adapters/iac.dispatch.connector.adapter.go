/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CLOUD CONNECTOR DISPATCHER (V.3 role 11, INT-003.15, INT-003.20, I-84)

 1. Role:
    - REAL CloudConnectionVerifierPort: one guarded HTTPS exchange per provider with the platform's projected identity token.
 2. Invariants:
    - Tokens are read per call, never persisted or logged; provider bodies are never echoed.
    - 401/403 is a credential failure, 408/429/5xx is unavailable, any other non-2xx is a refusal.
    - Redirects are blocked; private, loopback and link-local addresses are refused unless listed in config.
    - shortcut: one circuit breaker per provider for all tenants; split per host if one tenant's HTTP target trips it for others.
*/
package adapters

import (
	"bytes"
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/infrastructure-as-code/internal/contracts"
	"internal-developer-platform/src/features/infrastructure-as-code/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/kernel"
)

type ConnectorSettings struct {
	TokenDir                  string
	AWSSTSURL                 string
	AWSSessionSeconds         int
	GCPSTSURL                 string
	GCPIAMCredentialsURL      string
	AzureLoginURL             string
	AzureManagementURL        string
	AzureManagementAPIVersion string
	MaxResponseBytes          int64
	Client                    *http.Client
	HTTPTimeout               time.Duration
	HTTPPrivateRanges         []string
}

type verifyFunc func(ctx context.Context, conn contracts.CloudConnection) (contracts.CloudIdentityView, error)

type ConnectorAdapter struct {
	cfg     ConnectorSettings
	secrets ports.ConnectorSecretPort
	client  *http.Client
	res     resilience.ResilienceConfig
	exec    sync.Map
	verify  map[string]verifyFunc
}

func NewConnectorAdapter(cfg ConnectorSettings, secrets ports.ConnectorSecretPort, res resilience.ResilienceConfig) *ConnectorAdapter {
	a := &ConnectorAdapter{cfg: cfg, secrets: secrets, client: cfg.Client, res: res}
	a.verify = map[string]verifyFunc{
		contracts.ProviderAWS: a.verifyAWS, contracts.ProviderGCP: a.verifyGCP,
		contracts.ProviderAzure: a.verifyAzure, contracts.ProviderHTTP: a.verifyHTTP,
	}
	return a
}

func integrationID(provider string) string {
	return "iac-connector-" + strings.ToLower(provider)
}

// shortcut: one breaker per provider and tenant is kept for the life of the process; add eviction when tenants number in the tens of thousands.
func (a *ConnectorAdapter) executor(provider, tenantID string) *resilience.ResilienceExecutor {
	key := integrationID(provider)
	if found, ok := a.exec.Load(key + "|" + tenantID); ok {
		return found.(*resilience.ResilienceExecutor)
	}
	own := a.res
	own.IntegrationID, own.KillSwitchKey, own.Provider = key, key, key
	made, _ := a.exec.LoadOrStore(key+"|"+tenantID, resilience.NewResilienceExecutor(own))
	return made.(*resilience.ResilienceExecutor)
}

func (a *ConnectorAdapter) Session(ctx context.Context, conn contracts.CloudConnection) (contracts.CloudSession, error) {
	out := contracts.CloudSession{Provider: conn.Provider, DefaultRegion: conn.DefaultRegion}
	var err error
	switch conn.Provider {
	case contracts.ProviderAWS:
		var role awsAssumeResponse
		role, err = a.assumeAWS(ctx, conn)
		out.ProjectID, out.AccessKeyID, out.SecretAccessKey, out.SessionToken = conn.AccountID, role.AccessKeyID, role.SecretKey, role.SessionToken
	case contracts.ProviderGCP:
		out.ProjectID = conn.ProjectID
		out.SessionToken, err = a.gcpAccessToken(ctx, conn)
	case contracts.ProviderAzure:
		out.ProjectID = conn.SubscriptionID
		out.SessionToken, err = a.azureToken(ctx, conn)
	default:
		return out, refused("this provider issues no cloud session")
	}
	if err == nil && out.SessionToken == "" {
		err = unavailable("the provider returned no session", nil)
	}
	if err != nil {
		return contracts.CloudSession{}, err
	}
	return out, nil
}

func (a *ConnectorAdapter) ValidateConnection(ctx context.Context, conn contracts.CloudConnection) (contracts.CloudIdentityView, error) {
	verify, ok := a.verify[conn.Provider]
	if !ok {
		return contracts.CloudIdentityView{}, refused("unsupported provider")
	}
	if conn.AuthType == contracts.AuthAssumeRole {
		return contracts.CloudIdentityView{}, refused("use web identity federation")
	}
	view, err := verify(ctx, conn)
	if err != nil {
		return contracts.CloudIdentityView{}, err
	}
	view.ConnectionID, view.Provider, view.Verified = conn.ConnectionID, conn.Provider, true
	view.VerifiedAt = time.Now().UTC().Format(time.RFC3339)
	return view, nil
}

func (a *ConnectorAdapter) PrivateRanges() []string {
	return append([]string{}, a.cfg.HTTPPrivateRanges...)
}

func refused(msg string) error {
	return &kernel.PortError{Kind: kernel.PortErrorRejected, Message: msg}
}

func (a *ConnectorAdapter) identityToken(provider string) (string, error) {
	raw, err := os.ReadFile(filepath.Join(a.cfg.TokenDir, strings.ToLower(provider)))
	if a.cfg.TokenDir == "" || err != nil || len(bytes.TrimSpace(raw)) == 0 {
		return "", unavailable("platform identity token is not available", err)
	}
	return string(bytes.TrimSpace(raw)), nil
}

func (a *ConnectorAdapter) TrustSetup(_ context.Context) ([]contracts.TrustSetup, error) {
	out := []contracts.TrustSetup{}
	for _, provider := range []string{contracts.ProviderAWS, contracts.ProviderGCP, contracts.ProviderAzure} {
		entry := contracts.TrustSetup{Provider: provider}
		if token, err := a.identityToken(provider); err == nil {
			entry.Issuer, entry.Subject, entry.Audience = tokenIdentity(token)
		}
		out = append(out, entry)
	}
	return out, nil
}

func tokenIdentity(token string) (string, string, string) {
	parts := strings.Split(token, ".")
	var claims struct {
		Issuer   string `json:"iss"`
		Subject  string `json:"sub"`
		Audience any    `json:"aud"`
	}
	if len(parts) != 3 {
		return "", "", ""
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil || json.Unmarshal(raw, &claims) != nil {
		return "", "", ""
	}
	return claims.Issuer, claims.Subject, firstAudience(claims.Audience)
}

func firstAudience(claim any) string {
	if list, ok := claim.([]any); ok && len(list) > 0 {
		claim = list[0]
	}
	audience, _ := claim.(string)
	return audience
}

type connectorCall struct {
	provider    string
	tenantID    string
	method      string
	url         string
	contentType string
	bearer      string
	body        []byte
	client      *http.Client
}

func (a *ConnectorAdapter) send(ctx context.Context, call connectorCall) ([]byte, error) {
	return instrument.SpanResult(ctx, contracts.SpanConnectorCall, func(ctx context.Context) ([]byte, error) {
		out, err := a.execute(ctx, call)
		observability.RecordConnectorCall(call.provider, outcomeOf(err))
		return out, err
	}, attribute.String("integration.id", integrationID(call.provider)))
}

func (a *ConnectorAdapter) execute(ctx context.Context, call connectorCall) ([]byte, error) {
	var out []byte
	err := a.executor(call.provider, call.tenantID).Execute(ctx, call.method == http.MethodGet, func(ctx context.Context) error {
		req, err := http.NewRequestWithContext(ctx, call.method, call.url, bytes.NewReader(call.body))
		if err != nil || req.URL.Scheme != "https" {
			return refused("provider URL must be https")
		}
		req.Header.Set("Accept", "application/json")
		if call.contentType != "" {
			req.Header.Set("Content-Type", call.contentType)
		}
		if call.bearer != "" {
			req.Header.Set("Authorization", "Bearer "+call.bearer)
		}
		out, err = a.roundTrip(cmp.Or(call.client, a.client), req)
		return err
	})
	return out, err
}

func (a *ConnectorAdapter) roundTrip(client *http.Client, req *http.Request) ([]byte, error) {
	resp, err := client.Do(req)
	if errors.Is(err, resilience.ErrBlockedAddress) {
		return nil, refused(resilience.ErrBlockedAddress.Error())
	}
	if err != nil {
		return nil, unavailable("provider is unreachable", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if err := statusError(resp.StatusCode); err != nil {
		return nil, err
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, a.cfg.MaxResponseBytes))
	if err != nil {
		return nil, unavailable("provider response could not be read", err)
	}
	return body, nil
}

func outcomeOf(err error) string {
	var port *kernel.PortError
	switch {
	case err == nil:
		return "ok"
	case errors.As(err, &port):
		return string(port.Kind)
	}
	return "unavailable"
}

func statusError(code int) error {
	switch {
	case code >= 200 && code < 300:
		return nil
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		return &kernel.PortError{Kind: kernel.PortErrorCredential, Message: "provider refused the credential"}
	case code == http.StatusRequestTimeout || code == http.StatusTooManyRequests || code >= 500:
		return unavailable("provider is unavailable", nil)
	}
	return refused("provider refused the request")
}

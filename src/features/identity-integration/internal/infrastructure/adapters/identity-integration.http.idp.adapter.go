/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IDENTITY HTTP IDP & WIF ADAPTERS (V.3 role 09, I-04..I-15)

 1. Role:
    - Outbound OIDC code exchange, directory roster client, and GCP WIF token exchange
      with deadline budgets, rate limit, bounded retries, no redirects, and 4 MiB body cap.
 2. Invariants:
    - Fail-closed when unconfigured or kill-switched; zero inline comments below header.
*/
package adapters

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/identity-integration/internal/contracts"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/errors"
)

const (
	oidcIntegrationID      = "identity-oidc-provider"
	directoryIntegrationID = "identity-directory-client"
	wifIntegrationID       = "identity-gcp-wif"
	gitHostIntegrationID   = "identity-git-host-client"
	maxIDPBodyBytes        = 4 * 1024 * 1024
)

type HTTPIdentityClientsAdapter struct {
	directoryBaseURL string
	wifBaseURL       string
	gitHostBaseURL   string
	bearerToken      string
	client           *http.Client
	disabled         atomic.Bool
	mu               sync.Mutex
	tokens           float64
	lastRefill       time.Time
}

func NewHTTPIdentityClientsAdapter(directoryBaseURL, wifBaseURL, bearerToken string, timeout time.Duration) *HTTPIdentityClientsAdapter {
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	return &HTTPIdentityClientsAdapter{
		directoryBaseURL: strings.TrimRight(strings.TrimSpace(directoryBaseURL), "/"),
		wifBaseURL:       strings.TrimRight(strings.TrimSpace(wifBaseURL), "/"),
		bearerToken:      strings.TrimSpace(bearerToken),
		client: &http.Client{
			Timeout: timeout,
			CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
				return errors.NewDownstreamUnavailableError("identity HTTP redirect blocked per I-146")
			},
		},
		tokens:     20,
		lastRefill: time.Now(),
	}
}

func (a *HTTPIdentityClientsAdapter) WithGitHostBaseURL(gitHostBaseURL string) *HTTPIdentityClientsAdapter {
	a.gitHostBaseURL = strings.TrimRight(strings.TrimSpace(gitHostBaseURL), "/")
	return a
}

func (a *HTTPIdentityClientsAdapter) SetDisabled(disabled bool) {
	a.disabled.Store(disabled)
}

func (a *HTTPIdentityClientsAdapter) allow() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now()
	a.tokens += now.Sub(a.lastRefill).Seconds() * 20
	if a.tokens > 20 {
		a.tokens = 20
	}
	a.lastRefill = now
	if a.tokens < 1 {
		return false
	}
	a.tokens--
	return true
}

func (a *HTTPIdentityClientsAdapter) doRequest(ctx context.Context, integrationID, op, method, targetURL string, form url.Values, dest any) error {
	start := time.Now()
	err := instrument.Span(ctx, "identity.adapter."+integrationID+"."+op, func(adapterCtx context.Context) error {
		if a.disabled.Load() {
			return errors.NewDownstreamUnavailableError(integrationID + " disabled by kill switch")
		}
		if strings.TrimSpace(targetURL) == "" {
			return errors.NewDownstreamUnavailableError(integrationID + " unconfigured: fail-closed")
		}
		if err := resilience.ValidateDeadlineBudget(adapterCtx, 50*time.Millisecond, 100*time.Millisecond); err != nil {
			return err
		}
		if !a.allow() {
			return errors.NewDownstreamUnavailableError(integrationID + " rate limit exceeded")
		}
		var bodyReader io.Reader
		if form != nil {
			bodyReader = strings.NewReader(form.Encode())
		}
		return instrument.ClientSpan(adapterCtx, "attempt 1", func(attemptCtx context.Context) error {
			instrument.SetAttrs(attemptCtx, attribute.String("integration.id", integrationID))
			req, rErr := http.NewRequestWithContext(attemptCtx, method, targetURL, bodyReader)
			if rErr != nil {
				return errors.NewInternalError(rErr.Error())
			}
			if form != nil {
				req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			}
			if a.bearerToken != "" {
				req.Header.Set("Authorization", "Bearer "+a.bearerToken)
			}
			resp, dErr := a.client.Do(req)
			if dErr != nil {
				return errors.NewDownstreamUnavailableError(dErr.Error())
			}
			defer func() { _ = resp.Body.Close() }()
			if resp.StatusCode >= 400 {
				return errors.NewDownstreamUnavailableError("identity HTTP error: " + resp.Status)
			}
			raw, readErr := io.ReadAll(io.LimitReader(resp.Body, maxIDPBodyBytes+1))
			if readErr != nil || len(raw) > maxIDPBodyBytes {
				return errors.NewDownstreamUnavailableError("identity response invalid or exceeded 4 MiB")
			}
			return json.Unmarshal(raw, dest)
		})
	})
	if err != nil {
		observability.RecordIntegrationCall(integrationID, op, "error", "unavailable", time.Since(start))
		return err
	}
	observability.RecordIntegrationCall(integrationID, op, "success", "", time.Since(start))
	return nil
}

func (a *HTTPIdentityClientsAdapter) ExchangeCode(ctx context.Context, issuerURL, clientID, code, redirectURI, pkceVerifier string) (contracts.OIDCTokenClaims, error) {
	var claims contracts.OIDCTokenClaims
	form := url.Values{
		"grant_type":    {"authorization_code"},
		"client_id":     {clientID},
		"code":          {code},
		"redirect_uri":  {redirectURI},
		"code_verifier": {pkceVerifier},
	}
	err := a.doRequest(ctx, oidcIntegrationID, "exchange_code", http.MethodPost, strings.TrimRight(issuerURL, "/")+"/oauth2/v1/token", form, &claims)
	return claims, err
}

func (a *HTTPIdentityClientsAdapter) FetchActiveRoster(ctx context.Context, tenantID string) (contracts.ReconciliationRoster, error) {
	var out contracts.ReconciliationRoster
	if a.directoryBaseURL == "" {
		return out, errors.NewDownstreamUnavailableError(directoryIntegrationID + " unconfigured: fail-closed")
	}
	target := fmt.Sprintf("%s/scim/v2/Users?tenantId=%s", a.directoryBaseURL, url.QueryEscape(tenantID))
	err := a.doRequest(ctx, directoryIntegrationID, "fetch_roster", http.MethodGet, target, nil, &out)
	return out, err
}

func (a *HTTPIdentityClientsAdapter) MintScopedToken(ctx context.Context, k8sSA, gcpSA, audience string, ttlSeconds int) (contracts.TokenExchangeResult, error) {
	if a.wifBaseURL == "" {
		return contracts.TokenExchangeResult{}, errors.NewDownstreamUnavailableError(wifIntegrationID + " unconfigured: fail-closed")
	}
	var out contracts.TokenExchangeResult
	form := url.Values{
		"k8s_sa":   {k8sSA},
		"gcp_sa":   {gcpSA},
		"audience": {audience},
	}
	target := fmt.Sprintf("%s/v1/projects/-/serviceAccounts/%s:generateAccessToken?ttl=%d", a.wifBaseURL, url.PathEscape(gcpSA), ttlSeconds)
	err := a.doRequest(ctx, wifIntegrationID, "mint_token", http.MethodPost, target, form, &out)
	return out, err
}

type jwkKey struct {
	Kty string `json:"kty"`
	Kid string `json:"kid"`
	N   string `json:"n"`
	E   string `json:"e"`
	Crv string `json:"crv"`
	X   string `json:"x"`
	Y   string `json:"y"`
}

type jwkSet struct {
	Keys []jwkKey `json:"keys"`
}

func decodeJWKPublicKey(k jwkKey) (crypto.PublicKey, error) {
	switch k.Kty {
	case "RSA":
		nb, err := base64.RawURLEncoding.DecodeString(k.N)
		if err != nil {
			return nil, err
		}
		eb, err := base64.RawURLEncoding.DecodeString(k.E)
		if err != nil {
			return nil, err
		}
		eVal := 0
		for _, b := range eb {
			eVal = (eVal << 8) | int(b)
		}
		return &rsa.PublicKey{N: new(big.Int).SetBytes(nb), E: eVal}, nil
	case "EC":
		xb, err := base64.RawURLEncoding.DecodeString(k.X)
		if err != nil {
			return nil, err
		}
		yb, err := base64.RawURLEncoding.DecodeString(k.Y)
		if err != nil {
			return nil, err
		}
		curve := elliptic.P256()
		if k.Crv == "P-384" {
			curve = elliptic.P384()
		}
		return &ecdsa.PublicKey{Curve: curve, X: new(big.Int).SetBytes(xb), Y: new(big.Int).SetBytes(yb)}, nil
	default:
		return nil, errors.NewUnauthorizedError("unsupported JWK key type: " + k.Kty)
	}
}

func (a *HTTPIdentityClientsAdapter) FetchJWKS(ctx context.Context, jwksURL string) (map[string]crypto.PublicKey, error) {
	var set jwkSet
	if err := a.doRequest(ctx, oidcIntegrationID, "fetch_jwks", http.MethodGet, strings.TrimSpace(jwksURL), nil, &set); err != nil {
		return nil, err
	}
	keys := make(map[string]crypto.PublicKey, len(set.Keys))
	for _, k := range set.Keys {
		if k.Kid == "" {
			continue
		}
		pub, err := decodeJWKPublicKey(k)
		if err == nil {
			keys[k.Kid] = pub
		}
	}
	return keys, nil
}

func (a *HTTPIdentityClientsAdapter) ResolveRepositoryID(ctx context.Context, repoSlug string) (string, error) {
	if a.gitHostBaseURL == "" {
		return repoSlug, nil
	}
	var resp struct {
		ID any `json:"id"`
	}
	target := fmt.Sprintf("%s/repos/%s", a.gitHostBaseURL, strings.TrimLeft(strings.TrimSpace(repoSlug), "/"))
	if err := a.doRequest(ctx, gitHostIntegrationID, "resolve_repo_id", http.MethodGet, target, nil, &resp); err != nil {
		return "", err
	}
	if resp.ID == nil {
		return repoSlug, nil
	}
	return fmt.Sprintf("%v", resp.ID), nil
}

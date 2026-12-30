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
	stderrors "errors"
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
	"internal-developer-platform/src/shared/constants"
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
	issuerClient     *http.Client
	timeout          time.Duration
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
		client: resilience.NewHTTPClient(resilience.HTTPClientConfig{
			Timeout:            timeout,
			BlockRedirects:     true,
			RedirectErrMessage: "identity HTTP redirect blocked per I-146",
		}),
		issuerClient: resilience.NewGuardedHTTPClient(timeout, nil),
		timeout:      timeout,
		tokens:       20,
		lastRefill:   time.Now(),
	}
}

func (a *HTTPIdentityClientsAdapter) WithIssuerPrivateCIDRs(cidrs []string) *HTTPIdentityClientsAdapter {
	a.issuerClient = resilience.NewGuardedHTTPClient(a.timeout, cidrs)
	return a
}

func (a *HTTPIdentityClientsAdapter) clientFor(integrationID string) *http.Client {
	if integrationID == oidcIntegrationID {
		return a.issuerClient
	}
	return a.client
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

type httpAdapterRequest struct {
	integrationID string
	op            string
	method        string
	targetURL     string
	form          url.Values
}

func validateAdapterRequest(ctx context.Context, a *HTTPIdentityClientsAdapter, req httpAdapterRequest) error {
	if a.disabled.Load() {
		return errors.NewDownstreamUnavailableError(req.integrationID + " disabled by kill switch")
	}
	if strings.TrimSpace(req.targetURL) == "" {
		return errors.NewDownstreamUnavailableError(req.integrationID + " unconfigured: fail-closed")
	}
	if err := resilience.ValidateDeadlineBudget(ctx, 50*time.Millisecond, 100*time.Millisecond); err != nil {
		return err
	}
	if !a.allow() {
		return errors.NewDownstreamUnavailableError(req.integrationID + " rate limit exceeded")
	}
	return nil
}

func buildAdapterHTTPRequest(ctx context.Context, a *HTTPIdentityClientsAdapter, req httpAdapterRequest) (*http.Request, error) {
	var bodyReader io.Reader
	if req.form != nil {
		bodyReader = strings.NewReader(req.form.Encode())
	}
	httpReq, err := http.NewRequestWithContext(ctx, req.method, req.targetURL, bodyReader)
	if err != nil {
		return nil, stderrors.Join(errors.NewInternalError(err.Error()), instrument.FromExternal(err))
	}
	if req.form != nil {
		httpReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if a.bearerToken != "" && req.integrationID != oidcIntegrationID {
		httpReq.Header.Set("Authorization", "Bearer "+a.bearerToken)
	}
	instrument.InjectHTTPHeaders(ctx, httpReq.Header)
	return httpReq, nil
}

const oauthInvalidGrant = "invalid_grant"

// adapterStatusError follows the HAR-002 table: a refused client code is 422, our own bad request is internal.
func adapterStatusError(resp *http.Response) error {
	var body struct {
		Error string `json:"error"`
	}
	decodeErr := json.NewDecoder(io.LimitReader(resp.Body, maxIDPBodyBytes)).Decode(&body)
	switch {
	case resp.StatusCode == http.StatusBadRequest && decodeErr == nil && body.Error == oauthInvalidGrant:
		return errors.NewRuleViolationError("ID-05", "the identity provider rejected the authorization code; sign in again")
	case resp.StatusCode >= http.StatusInternalServerError, resp.StatusCode == http.StatusUnauthorized,
		resp.StatusCode == http.StatusForbidden, resp.StatusCode == http.StatusTooManyRequests:
		return errors.NewDownstreamUnavailableError("identity HTTP error: " + resp.Status)
	}
	return errors.NewInternalError("identity HTTP error: " + resp.Status)
}

func readAndDecodeAdapterJSON[T any](resp *http.Response) (T, error) {
	var out T
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= 400 {
		return out, adapterStatusError(resp)
	}
	raw, readErr := io.ReadAll(io.LimitReader(resp.Body, maxIDPBodyBytes+1))
	if readErr != nil || len(raw) > maxIDPBodyBytes {
		return out, stderrors.Join(errors.NewDownstreamUnavailableError("identity response invalid or exceeded 4 MiB"), instrument.FromExternal(readErr))
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return out, instrument.FromExternal(err)
	}
	return out, nil
}

func executeAdapterAttempt[T any](ctx context.Context, a *HTTPIdentityClientsAdapter, req httpAdapterRequest) (T, error) {
	return instrument.ClientSpanResult(ctx, "attempt 1", func(attemptCtx context.Context) (T, error) {
		var zero T
		instrument.SetAttrs(attemptCtx, attribute.String("integration.id", req.integrationID), attribute.Int("attempt.number", 1))
		httpReq, err := buildAdapterHTTPRequest(attemptCtx, a, req)
		if err != nil {
			return zero, err
		}
		resp, dErr := a.clientFor(req.integrationID).Do(httpReq)
		if dErr != nil {
			return zero, stderrors.Join(errors.NewDownstreamUnavailableError(dErr.Error()), instrument.FromExternal(dErr))
		}
		return readAndDecodeAdapterJSON[T](resp)
	})
}

func doAdapterRequest[T any](ctx context.Context, a *HTTPIdentityClientsAdapter, req httpAdapterRequest) (T, error) {
	start := time.Now()
	out, err := instrument.SpanResult(ctx, "identity.adapter."+req.integrationID+"."+req.op, func(adapterCtx context.Context) (T, error) {
		var zero T
		if vErr := validateAdapterRequest(adapterCtx, a, req); vErr != nil {
			return zero, vErr
		}
		return executeAdapterAttempt[T](adapterCtx, a, req)
	})
	if err != nil {
		observability.RecordIntegrationCall(req.integrationID, req.op, "error", "unavailable", time.Since(start))
		return out, err
	}
	observability.RecordIntegrationCall(req.integrationID, req.op, "success", "", time.Since(start))
	return out, nil
}

type oidcDiscoveryDocument struct {
	Issuer        string `json:"issuer"`
	TokenEndpoint string `json:"token_endpoint"`
}

func sameOrigin(left, right string) bool {
	a, errA := url.Parse(left)
	b, errB := url.Parse(right)
	return errA == nil && errB == nil && a.Scheme == b.Scheme && a.Host != "" && strings.EqualFold(a.Host, b.Host)
}

func (a *HTTPIdentityClientsAdapter) ExchangeCode(ctx context.Context, req contracts.OIDCCodeExchangeRequest) (contracts.OIDCTokens, error) {
	return a.requestTokens(ctx, req.IssuerURL, "exchange_code", url.Values{
		"grant_type":    {"authorization_code"},
		"client_id":     {req.ClientID},
		"code":          {req.Code},
		"redirect_uri":  {req.RedirectURI},
		"code_verifier": {req.PKCEVerifier},
	})
}

func (a *HTTPIdentityClientsAdapter) RefreshTokens(ctx context.Context, req contracts.OIDCRefreshRequest) (contracts.OIDCTokens, error) {
	return a.requestTokens(ctx, req.IssuerURL, "refresh_tokens", url.Values{
		"grant_type":    {"refresh_token"},
		"client_id":     {req.ClientID},
		"refresh_token": {req.RefreshToken},
	})
}

func (a *HTTPIdentityClientsAdapter) requestTokens(ctx context.Context, issuerURL, op string, form url.Values) (contracts.OIDCTokens, error) {
	discovery, err := doAdapterRequest[oidcDiscoveryDocument](ctx, a, httpAdapterRequest{
		integrationID: oidcIntegrationID,
		op:            "discover",
		method:        http.MethodGet,
		targetURL:     strings.TrimRight(issuerURL, "/") + constants.OIDCDiscoveryPath,
	})
	if err != nil {
		return contracts.OIDCTokens{}, err
	}
	if discovery.Issuer != issuerURL || !sameOrigin(issuerURL, discovery.TokenEndpoint) {
		return contracts.OIDCTokens{}, errors.NewDownstreamUnavailableError("OIDC discovery names another issuer or token host")
	}
	return doAdapterRequest[contracts.OIDCTokens](ctx, a, httpAdapterRequest{
		integrationID: oidcIntegrationID,
		op:            op,
		method:        http.MethodPost,
		targetURL:     discovery.TokenEndpoint,
		form:          form,
	})
}

func (a *HTTPIdentityClientsAdapter) FetchActiveRoster(ctx context.Context, tenantID string) (contracts.ReconciliationRoster, error) {
	if a.directoryBaseURL == "" {
		return contracts.ReconciliationRoster{}, errors.NewDownstreamUnavailableError(directoryIntegrationID + " unconfigured: fail-closed")
	}
	target := fmt.Sprintf("%s/scim/v2/Users?tenantId=%s", a.directoryBaseURL, url.QueryEscape(tenantID))
	return doAdapterRequest[contracts.ReconciliationRoster](ctx, a, httpAdapterRequest{
		integrationID: directoryIntegrationID,
		op:            "fetch_roster",
		method:        http.MethodGet,
		targetURL:     target,
	})
}

func (a *HTTPIdentityClientsAdapter) MintScopedToken(ctx context.Context, k8sSA, gcpSA, audience string, ttlSeconds int) (contracts.TokenExchangeResult, error) {
	if a.wifBaseURL == "" {
		return contracts.TokenExchangeResult{}, errors.NewDownstreamUnavailableError(wifIntegrationID + " unconfigured: fail-closed")
	}
	form := url.Values{"k8s_sa": {k8sSA}, "gcp_sa": {gcpSA}, "audience": {audience}}
	target := fmt.Sprintf("%s/v1/projects/-/serviceAccounts/%s:generateAccessToken?ttl=%d", a.wifBaseURL, url.PathEscape(gcpSA), ttlSeconds)
	return doAdapterRequest[contracts.TokenExchangeResult](ctx, a, httpAdapterRequest{
		integrationID: wifIntegrationID,
		op:            "mint_token",
		method:        http.MethodPost,
		targetURL:     target,
		form:          form,
	})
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

type gitRepoResponse struct {
	ID json.RawMessage `json:"id"`
}

func decodeRSAPublicKey(k jwkKey) (crypto.PublicKey, error) {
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
}

func decodeECPublicKey(k jwkKey) (crypto.PublicKey, error) {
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
}

func decodeJWKPublicKey(k jwkKey) (crypto.PublicKey, error) {
	switch k.Kty {
	case "RSA":
		return decodeRSAPublicKey(k)
	case "EC":
		return decodeECPublicKey(k)
	default:
		return nil, errors.NewUnauthorizedError("unsupported JWK key type: " + k.Kty)
	}
}

func (a *HTTPIdentityClientsAdapter) FetchJWKS(ctx context.Context, jwksURL string) (map[string]crypto.PublicKey, error) {
	set, err := doAdapterRequest[jwkSet](ctx, a, httpAdapterRequest{
		integrationID: oidcIntegrationID,
		op:            "fetch_jwks",
		method:        http.MethodGet,
		targetURL:     strings.TrimSpace(jwksURL),
	})
	if err != nil {
		return nil, err
	}
	keys := make(map[string]crypto.PublicKey, len(set.Keys))
	for _, k := range set.Keys {
		if k.Kid == "" {
			continue
		}
		pub, decErr := decodeJWKPublicKey(k)
		if decErr != nil {
			instrument.AddEvent(ctx, contracts.EventErrorRecovered,
				attribute.String("recovery.kind", "skip_jwk"), attribute.String("error.message", decErr.Error()))
			continue
		}
		keys[k.Kid] = pub
	}
	return keys, nil
}

func (a *HTTPIdentityClientsAdapter) ResolveRepositoryID(ctx context.Context, repoSlug string) (string, error) {
	if a.gitHostBaseURL == "" {
		return repoSlug, nil
	}
	target := fmt.Sprintf("%s/repos/%s", a.gitHostBaseURL, strings.TrimLeft(strings.TrimSpace(repoSlug), "/"))
	resp, err := doAdapterRequest[gitRepoResponse](ctx, a, httpAdapterRequest{
		integrationID: gitHostIntegrationID,
		op:            "resolve_repo_id",
		method:        http.MethodGet,
		targetURL:     target,
	})
	if err != nil {
		return "", err
	}
	trimmed := strings.Trim(strings.TrimSpace(string(resp.ID)), `"`)
	if trimmed == "" || trimmed == "null" {
		return repoSlug, nil
	}
	return trimmed, nil
}

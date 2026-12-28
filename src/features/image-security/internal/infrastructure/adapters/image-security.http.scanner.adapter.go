/*
ALGORITHM & ARCHITECTURE BLUEPRINT: HTTP OCI SCANNER & VERIFIER ADAPTER (V.3 role 09, I-04..I-15, I-42, I-145..I-147)

 1. Role:
    - Production HTTP/REST client for regionalized OCI/Artifact Analysis scanning and
    Cosign/Binary Authorization attestation verification.
 2. Invariants:
    - Uses resilience.NewHTTPClient (BlockRedirects: true) and resilience.ResilienceExecutor.
    - Enforces SSRF endpoint validation, optional host allowlist, 4 MiB response cap, and canonical error mapping.
    - Zero inline comments below this header.
*/
package adapters

import (
	"bytes"
	"context"
	"encoding/json"
	stderrors "errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/image-security/internal/contracts"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/kernel"
)

const (
	scannerIntegrationID      = "image-security-oci-scanner"
	verifierIntegrationID     = "image-security-attestor-verifier"
	maxScannerResponseBytes   = 4 * 1024 * 1024
	defaultScannerHTTPTimeout = 10 * time.Second
)

type HTTPScannerAdapter struct {
	baseURL      string
	bearerToken  atomic.Value
	allowedHosts []string
	client       *http.Client
	executor     *resilience.ResilienceExecutor
	disabled     atomic.Bool
}

func NewHTTPScannerAdapter(baseURL string, timeout time.Duration) *HTTPScannerAdapter {
	return NewHTTPScannerAdapterWithResilience(baseURL, timeout, nil, resilience.DefaultResilienceConfig())
}

func NewHTTPScannerAdapterWithResilience(baseURL string, timeout time.Duration, allowedHosts []string, resCfg resilience.ResilienceConfig) *HTTPScannerAdapter {
	if timeout <= 0 {
		timeout = defaultScannerHTTPTimeout
	}
	if resCfg.MaxConcurrentRequests <= 0 {
		resCfg = resilience.DefaultResilienceConfig()
	}
	resCfg.Provider = "oci-scanner"
	resCfg.IntegrationID = scannerIntegrationID
	return &HTTPScannerAdapter{
		baseURL:      strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		allowedHosts: allowedHosts,
		client: resilience.NewHTTPClient(resilience.HTTPClientConfig{
			Timeout:            timeout,
			BlockRedirects:     true,
			RedirectErrMessage: "scanner HTTP redirect blocked per I-146",
		}),
		executor: resilience.NewResilienceExecutor(resCfg),
	}
}

func (a *HTTPScannerAdapter) SetBearerToken(token string) {
	a.bearerToken.Store(strings.TrimSpace(token))
}

func (a *HTTPScannerAdapter) SetDisabled(disabled bool) {
	a.disabled.Store(disabled)
}

func validateEndpointURL(rawURL string, allowedHosts []string) error {
	if rawURL == "" {
		return errors.NewDownstreamUnavailableError("endpoint not configured: fail-closed")
	}
	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.Hostname() == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return errors.NewValidationError("invalid scanner endpoint URL")
	}
	if ip := net.ParseIP(parsed.Hostname()); ip != nil {
		if ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified() {
			return errors.NewForbiddenError("scanner endpoint IP blocked by SSRF guard")
		}
	}
	if len(allowedHosts) > 0 && !hostInAllowlist(parsed.Hostname(), parsed.Host, allowedHosts) {
		return errors.NewForbiddenError("scanner endpoint host not in allowlist")
	}
	return nil
}

func hostInAllowlist(hostname, hostPort string, allowlist []string) bool {
	for _, entry := range allowlist {
		trimmed := strings.TrimSpace(entry)
		if trimmed != "" && (strings.EqualFold(trimmed, hostname) || strings.EqualFold(trimmed, hostPort)) {
			return true
		}
	}
	return false
}

type scannerHTTPCall struct {
	integrationID string
	op            string
	method        string
	path          string
	rawBody       []byte
	idempotent    bool
}

func doScannerTypedJSON[Req any, Resp any](ctx context.Context, a *HTTPScannerAdapter, call scannerHTTPCall, reqBody *Req, dest *Resp) error {
	if reqBody != nil {
		raw, err := json.Marshal(reqBody)
		if err != nil {
			return errors.NewInternalError(err.Error())
		}
		call.rawBody = raw
	}
	payload, err := a.doJSON(ctx, call)
	if err != nil || dest == nil || len(payload) == 0 {
		return err
	}
	if uErr := json.Unmarshal(payload, dest); uErr != nil {
		return errors.NewDownstreamUnavailableError("invalid scanner JSON payload: " + uErr.Error())
	}
	return nil
}

func (a *HTTPScannerAdapter) doJSON(ctx context.Context, call scannerHTTPCall) ([]byte, error) {
	start := time.Now()
	var out []byte
	err := instrument.Span(ctx, "image-security.adapter."+call.integrationID+"."+call.op, func(adapterCtx context.Context) error {
		if err := a.preflightScannerCall(adapterCtx, call.integrationID); err != nil {
			return err
		}
		return mapCanonicalScannerErr(a.executor.Execute(adapterCtx, call.idempotent, func(execCtx context.Context) error {
			res, execErr := instrument.ClientSpanResult(execCtx, call.method+" "+call.integrationID+" "+call.op, func(attemptCtx context.Context) ([]byte, error) {
				return a.executeScannerAttempt(attemptCtx, call)
			})
			out = res
			return execErr
		}))
	})
	if err != nil {
		observability.RecordIntegrationCall(call.integrationID, call.op, "error", "unavailable", time.Since(start))
		return nil, err
	}
	observability.RecordIntegrationCall(call.integrationID, call.op, "success", "", time.Since(start))
	return out, nil
}

func mapCanonicalScannerErr(err error) error {
	if err == nil {
		return nil
	}
	var appErr *errors.ApplicationError
	if stderrors.As(err, &appErr) {
		return err
	}
	var portErr *kernel.PortError
	if stderrors.As(err, &portErr) {
		switch portErr.Kind {
		case kernel.PortErrorThrottled:
			return contracts.WithCause(errors.NewDownstreamRateLimitedError(portErr.Message), err)
		case kernel.PortErrorInvalid, kernel.PortErrorRejected:
			return contracts.WithCause(errors.NewValidationError(portErr.Message), err)
		case kernel.PortErrorNotFound:
			return contracts.WithCause(errors.NewNotFoundError(portErr.Message), err)
		}
	}
	return contracts.WithCause(errors.NewDownstreamUnavailableError(err.Error()), err)
}

func (a *HTTPScannerAdapter) preflightScannerCall(ctx context.Context, integrationID string) error {
	instrument.SetAttrs(ctx, attribute.String("app.feature", "image-security"), attribute.String("app.role", "adapter"), attribute.String("integration.id", integrationID))
	if a.disabled.Load() {
		return errors.NewDownstreamUnavailableError(integrationID + " disabled by runtime kill switch")
	}
	return validateEndpointURL(a.baseURL, a.allowedHosts)
}

func (a *HTTPScannerAdapter) executeScannerAttempt(ctx context.Context, call scannerHTTPCall) ([]byte, error) {
	instrument.SetAttrs(ctx, attribute.String("http.method", call.method), attribute.String("integration.id", call.integrationID))
	req, err := a.buildScannerRequest(ctx, call)
	if err != nil {
		return nil, err
	}
	resp, dErr := a.client.Do(req)
	if dErr != nil {
		return nil, errors.NewDownstreamUnavailableError(dErr.Error())
	}
	defer func() { _ = resp.Body.Close() }()
	instrument.SetAttrs(ctx, attribute.Int("http.status_code", resp.StatusCode))
	if resp.StatusCode == http.StatusTooManyRequests {
		return nil, mapRateLimitError(resp.Header.Get("Retry-After"))
	}
	if resp.StatusCode >= 400 && resp.StatusCode < 500 {
		return nil, mapScannerClientError(resp.StatusCode, resp.Status)
	}
	if resp.StatusCode >= 500 {
		return nil, errors.NewDownstreamUnavailableError("scanner HTTP error: " + resp.Status)
	}
	return readBoundedScannerBody(resp.Body)
}

func mapRateLimitError(retryAfter string) error {
	if secs, err := strconv.Atoi(strings.TrimSpace(retryAfter)); err == nil && secs > 0 {
		return resilience.WithRetryAfter(errors.NewDownstreamRateLimitedError(fmt.Sprintf("scanner rate limited (429) retry-after=%d", secs)), time.Duration(secs)*time.Second)
	}
	return errors.NewDownstreamRateLimitedError("scanner rate limited (429)")
}

func mapScannerClientError(statusCode int, status string) error {
	switch statusCode {
	case http.StatusUnauthorized:
		return errors.NewUnauthorizedError("scanner rejected credentials: " + status)
	case http.StatusForbidden:
		return errors.NewForbiddenError("scanner access forbidden: " + status)
	case http.StatusNotFound:
		return errors.NewNotFoundError("scanner resource not found: " + status)
	default:
		return errors.NewValidationError("scanner rejected request: " + status)
	}
}

func (a *HTTPScannerAdapter) buildScannerRequest(ctx context.Context, call scannerHTTPCall) (*http.Request, error) {
	var bodyReader io.Reader
	if len(call.rawBody) > 0 {
		bodyReader = bytes.NewReader(call.rawBody)
	}
	req, err := http.NewRequestWithContext(ctx, call.method, a.baseURL+call.path, bodyReader)
	if err != nil {
		return nil, errors.NewInternalError(err.Error())
	}
	req.Header.Set("Content-Type", "application/json")
	if tok, ok := a.bearerToken.Load().(string); ok && tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	instrument.InjectHTTPHeaders(ctx, req.Header)
	return req, nil
}

func readBoundedScannerBody(body io.Reader) ([]byte, error) {
	payload, err := io.ReadAll(io.LimitReader(body, maxScannerResponseBytes+1))
	if err != nil {
		return nil, errors.NewDownstreamUnavailableError(err.Error())
	}
	if len(payload) > maxScannerResponseBytes {
		return nil, errors.NewDownstreamUnavailableError("scanner response exceeded 4 MiB cap (I-147)")
	}
	return payload, nil
}

type scanImageResponse struct {
	Vulnerabilities []contracts.VulnerabilityItem     `json:"vulnerabilities"`
	Secrets         []contracts.EmbeddedSecretFinding `json:"secrets"`
}

type verifyAttestationRequest struct {
	Repository string `json:"repository"`
	Digest     string `json:"digest"`
}

func (a *HTTPScannerAdapter) ScanImage(ctx context.Context, repository string, digest string) ([]contracts.VulnerabilityItem, []contracts.EmbeddedSecretFinding, error) {
	var resp scanImageResponse
	path := "/v1/scans?repository=" + url.QueryEscape(repository) + "&digest=" + url.QueryEscape(digest)
	if err := doScannerTypedJSON(ctx, a, scannerHTTPCall{integrationID: scannerIntegrationID, op: "scan_image", method: http.MethodGet, path: path, idempotent: true}, (*struct{})(nil), &resp); err != nil {
		return nil, nil, err
	}
	return resp.Vulnerabilities, resp.Secrets, nil
}

func (a *HTTPScannerAdapter) GetSBOMAttestation(ctx context.Context, digest string) (*contracts.SBOMAttestation, error) {
	var sbom contracts.SBOMAttestation
	path := "/v1/sbom?digest=" + url.QueryEscape(digest)
	if err := doScannerTypedJSON(ctx, a, scannerHTTPCall{integrationID: scannerIntegrationID, op: "get_sbom", method: http.MethodGet, path: path, idempotent: true}, (*struct{})(nil), &sbom); err != nil {
		return nil, err
	}
	return &sbom, nil
}

func (a *HTTPScannerAdapter) VerifyImageAttestation(ctx context.Context, repository string, digest string) (contracts.AttestationVerifyResult, error) {
	var out contracts.AttestationVerifyResult
	req := verifyAttestationRequest{Repository: repository, Digest: digest}
	if err := doScannerTypedJSON(ctx, a, scannerHTTPCall{integrationID: verifierIntegrationID, op: "verify_attestation", method: http.MethodPost, path: "/v1/attestations:verify", idempotent: true}, &req, &out); err != nil {
		return contracts.AttestationVerifyResult{Verified: false, Reason: err.Error()}, err
	}
	return out, nil
}

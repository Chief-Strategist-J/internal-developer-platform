/*
ALGORITHM & ARCHITECTURE BLUEPRINT: HTTP OCI SCANNER & VERIFIER ADAPTER (V.3 role 09, I-04..I-15, I-145..I-147)

 1. Role:
    - Production HTTP/REST client for regionalized OCI/Artifact Analysis scanning and
      Cosign/Binary Authorization attestation verification.
 2. Invariants:
    - Fail-closed when unconfigured, erroring, or kill-switched (I-06, I-15).
    - Blocks HTTP redirects (I-146) and caps response body to 4 MiB (I-147).
    - Emits OTel client spans and integration_* Prometheus telemetry (I-120).
    - Zero inline comments below this header.
*/
package adapters

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/image-security/internal/contracts"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/errors"
)

const (
	scannerIntegrationID      = "image-security-oci-scanner"
	verifierIntegrationID     = "image-security-attestor-verifier"
	maxScannerResponseBytes   = 4 * 1024 * 1024
	defaultScannerHTTPTimeout = 10 * time.Second
)

type HTTPScannerAdapter struct {
	baseURL     string
	bearerToken string
	client      *http.Client
	disabled    atomic.Bool
	rateMu      sync.Mutex
	tokens      float64
	lastRefill  time.Time
	rpsLimit    float64
	maxAttempts int
}

func NewHTTPScannerAdapter(baseURL string, timeout time.Duration) *HTTPScannerAdapter {
	if timeout <= 0 {
		timeout = defaultScannerHTTPTimeout
	}
	return &HTTPScannerAdapter{
		baseURL: strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		client: &http.Client{
			Timeout: timeout,
			CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
				return errors.NewDownstreamUnavailableError("scanner HTTP redirect blocked per I-146")
			},
		},
		tokens:      30,
		lastRefill:  time.Now(),
		rpsLimit:    30,
		maxAttempts: 3,
	}
}

func (a *HTTPScannerAdapter) SetBearerToken(token string) {
	a.rateMu.Lock()
	defer a.rateMu.Unlock()
	a.bearerToken = strings.TrimSpace(token)
}

func (a *HTTPScannerAdapter) allowRequest() bool {
	a.rateMu.Lock()
	defer a.rateMu.Unlock()
	now := time.Now()
	elapsed := now.Sub(a.lastRefill).Seconds()
	a.tokens += elapsed * a.rpsLimit
	if a.tokens > a.rpsLimit {
		a.tokens = a.rpsLimit
	}
	a.lastRefill = now
	if a.tokens < 1 {
		return false
	}
	a.tokens--
	return true
}

func (a *HTTPScannerAdapter) SetDisabled(disabled bool) {
	a.disabled.Store(disabled)
}

type scannerHTTPCall struct {
	integrationID string
	op            string
	method        string
	path          string
	rawBody       []byte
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
		res, execErr := a.retryScannerAttempts(adapterCtx, call)
		out = res
		return execErr
	})
	if err != nil {
		observability.RecordIntegrationCall(call.integrationID, call.op, "error", "unavailable", time.Since(start))
		return nil, err
	}
	observability.RecordIntegrationCall(call.integrationID, call.op, "success", "", time.Since(start))
	return out, nil
}

func (a *HTTPScannerAdapter) preflightScannerCall(ctx context.Context, integrationID string) error {
	instrument.SetAttrs(ctx, attribute.String("app.feature", "image-security"), attribute.String("app.role", "adapter"), attribute.String("integration.id", integrationID))
	if a.disabled.Load() {
		return errors.NewDownstreamUnavailableError(integrationID + " disabled by runtime kill switch")
	}
	if a.baseURL == "" {
		return errors.NewDownstreamUnavailableError(integrationID + " endpoint not configured: fail-closed")
	}
	if err := resilience.ValidateDeadlineBudget(ctx, 50*time.Millisecond, 100*time.Millisecond); err != nil {
		return err
	}
	if !a.allowRequest() {
		return errors.NewDownstreamUnavailableError("scanner client-side rate limit exceeded (I-13)")
	}
	return nil
}

func (a *HTTPScannerAdapter) retryScannerAttempts(ctx context.Context, call scannerHTTPCall) ([]byte, error) {
	attempts := a.maxAttempts
	if attempts <= 0 {
		attempts = 1
	}
	var payload []byte
	var lastErr error
	for attempt := 1; attempt <= attempts; attempt++ {
		lastErr = instrument.ClientSpan(ctx, fmt.Sprintf("attempt %d", attempt), func(attemptCtx context.Context) error {
			res, err := a.executeScannerAttempt(attemptCtx, attempt, call)
			payload = res
			return err
		})
		if lastErr == nil {
			return payload, nil
		}
		if attempt < attempts {
			if wErr := waitBackoff(ctx, time.Duration(attempt*attempt)*25*time.Millisecond); wErr != nil {
				return nil, wErr
			}
		}
	}
	return nil, lastErr
}

func (a *HTTPScannerAdapter) executeScannerAttempt(ctx context.Context, attempt int, call scannerHTTPCall) ([]byte, error) {
	instrument.SetAttrs(ctx, attribute.Int("attempt.number", attempt), attribute.String("http.method", call.method), attribute.String("integration.id", call.integrationID))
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
		return nil, errors.NewDownstreamUnavailableError("scanner rate limited (429)")
	}
	if resp.StatusCode >= 400 {
		return nil, errors.NewDownstreamUnavailableError("scanner HTTP error: " + resp.Status)
	}
	return readBoundedScannerBody(resp.Body)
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
	a.rateMu.Lock()
	tok := a.bearerToken
	a.rateMu.Unlock()
	if tok != "" {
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
	if err := doScannerTypedJSON(ctx, a, scannerHTTPCall{integrationID: scannerIntegrationID, op: "scan_image", method: http.MethodGet, path: path}, (*struct{})(nil), &resp); err != nil {
		return nil, nil, err
	}
	return resp.Vulnerabilities, resp.Secrets, nil
}

func (a *HTTPScannerAdapter) GetSBOMAttestation(ctx context.Context, digest string) (*contracts.SBOMAttestation, error) {
	var sbom contracts.SBOMAttestation
	path := "/v1/sbom?digest=" + url.QueryEscape(digest)
	if err := doScannerTypedJSON(ctx, a, scannerHTTPCall{integrationID: scannerIntegrationID, op: "get_sbom", method: http.MethodGet, path: path}, (*struct{})(nil), &sbom); err != nil {
		return nil, err
	}
	return &sbom, nil
}

func (a *HTTPScannerAdapter) VerifyImageAttestation(ctx context.Context, repository string, digest string) (contracts.AttestationVerifyResult, error) {
	var out contracts.AttestationVerifyResult
	req := verifyAttestationRequest{Repository: repository, Digest: digest}
	if err := doScannerTypedJSON(ctx, a, scannerHTTPCall{integrationID: verifierIntegrationID, op: "verify_attestation", method: http.MethodPost, path: "/v1/attestations:verify"}, &req, &out); err != nil {
		return contracts.AttestationVerifyResult{Verified: false, Reason: err.Error()}, err
	}
	return out, nil
}

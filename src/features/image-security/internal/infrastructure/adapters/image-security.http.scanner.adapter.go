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

func (a *HTTPScannerAdapter) doJSON(ctx context.Context, integrationID, op, method, path string, reqBody any, dest any) error {
	start := time.Now()
	err := instrument.Span(ctx, "image-security.adapter."+integrationID+"."+op, func(adapterCtx context.Context) error {
		instrument.SetAttrs(adapterCtx,
			attribute.String("app.feature", "image-security"),
			attribute.String("app.role", "adapter"),
			attribute.String("integration.id", integrationID),
		)
		if a.disabled.Load() {
			return errors.NewDownstreamUnavailableError(integrationID + " disabled by runtime kill switch")
		}
		if a.baseURL == "" {
			return errors.NewDownstreamUnavailableError(integrationID + " endpoint not configured: fail-closed")
		}
		if err := resilience.ValidateDeadlineBudget(adapterCtx, 50*time.Millisecond, 100*time.Millisecond); err != nil {
			return err
		}
		if !a.allowRequest() {
			return errors.NewDownstreamUnavailableError("scanner client-side rate limit exceeded (I-13)")
		}
		attempts := a.maxAttempts
		if attempts <= 0 {
			attempts = 1
		}
		var lastErr error
		for attempt := 1; attempt <= attempts; attempt++ {
			lastErr = instrument.ClientSpan(adapterCtx, fmt.Sprintf("attempt %d", attempt), func(attemptCtx context.Context) error {
				instrument.SetAttrs(attemptCtx,
					attribute.Int("attempt.number", attempt),
					attribute.String("http.method", method),
					attribute.String("integration.id", integrationID),
				)
				var bodyReader io.Reader
				if reqBody != nil {
					raw, mErr := json.Marshal(reqBody)
					if mErr != nil {
						return errors.NewInternalError(mErr.Error())
					}
					bodyReader = bytes.NewReader(raw)
				}
				req, rErr := http.NewRequestWithContext(attemptCtx, method, a.baseURL+path, bodyReader)
				if rErr != nil {
					return errors.NewInternalError(rErr.Error())
				}
				req.Header.Set("Content-Type", "application/json")
				a.rateMu.Lock()
				tok := a.bearerToken
				a.rateMu.Unlock()
				if tok != "" {
					req.Header.Set("Authorization", "Bearer "+tok)
				}
				instrument.InjectHTTPHeaders(attemptCtx, req.Header)
				resp, dErr := a.client.Do(req)
				if dErr != nil {
					return errors.NewDownstreamUnavailableError(dErr.Error())
				}
				defer func() { _ = resp.Body.Close() }()
				instrument.SetAttrs(attemptCtx, attribute.Int("http.status_code", resp.StatusCode))
				if resp.StatusCode == http.StatusTooManyRequests {
					return errors.NewDownstreamUnavailableError("scanner rate limited (429)")
				}
				if resp.StatusCode >= 400 {
					return errors.NewDownstreamUnavailableError("scanner HTTP error: " + resp.Status)
				}
				limited := io.LimitReader(resp.Body, maxScannerResponseBytes+1)
				payload, readErr := io.ReadAll(limited)
				if readErr != nil {
					return errors.NewDownstreamUnavailableError(readErr.Error())
				}
				if len(payload) > maxScannerResponseBytes {
					return errors.NewDownstreamUnavailableError("scanner response exceeded 4 MiB cap (I-147)")
				}
				if err := json.Unmarshal(payload, dest); err != nil {
					return errors.NewDownstreamUnavailableError("invalid scanner JSON payload: " + err.Error())
				}
				return nil
			})
			if lastErr == nil {
				return nil
			}
			if attempt < attempts {
				backoff := time.Duration(attempt*attempt) * 25 * time.Millisecond
				select {
				case <-adapterCtx.Done():
					return adapterCtx.Err()
				case <-time.After(backoff):
				}
			}
		}
		return lastErr
	})
	if err != nil {
		observability.RecordIntegrationCall(integrationID, op, "error", "unavailable", time.Since(start))
		return err
	}
	observability.RecordIntegrationCall(integrationID, op, "success", "", time.Since(start))
	return nil
}

func (a *HTTPScannerAdapter) ScanImage(ctx context.Context, repository string, digest string) ([]contracts.VulnerabilityItem, []contracts.EmbeddedSecretFinding, error) {
	var resp struct {
		Vulnerabilities []contracts.VulnerabilityItem     `json:"vulnerabilities"`
		Secrets         []contracts.EmbeddedSecretFinding `json:"secrets"`
	}
	path := "/v1/scans?repository=" + url.QueryEscape(repository) + "&digest=" + url.QueryEscape(digest)
	if err := a.doJSON(ctx, scannerIntegrationID, "scan_image", http.MethodGet, path, nil, &resp); err != nil {
		return nil, nil, err
	}
	return resp.Vulnerabilities, resp.Secrets, nil
}

func (a *HTTPScannerAdapter) GetSBOMAttestation(ctx context.Context, digest string) (*contracts.SBOMAttestation, error) {
	var sbom contracts.SBOMAttestation
	path := "/v1/sbom?digest=" + url.QueryEscape(digest)
	if err := a.doJSON(ctx, scannerIntegrationID, "get_sbom", http.MethodGet, path, nil, &sbom); err != nil {
		return nil, err
	}
	return &sbom, nil
}

func (a *HTTPScannerAdapter) VerifyImageAttestation(ctx context.Context, repository string, digest string) (contracts.AttestationVerifyResult, error) {
	var out contracts.AttestationVerifyResult
	body := map[string]string{"repository": repository, "digest": digest}
	if err := a.doJSON(ctx, verifierIntegrationID, "verify_attestation", http.MethodPost, "/v1/attestations:verify", body, &out); err != nil {
		return contracts.AttestationVerifyResult{Verified: false, Reason: err.Error()}, err
	}
	return out, nil
}

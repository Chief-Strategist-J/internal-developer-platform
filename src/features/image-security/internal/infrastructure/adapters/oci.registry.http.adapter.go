/*
ALGORITHM & ARCHITECTURE BLUEPRINT: OCI V2 REGISTRY HTTP ADAPTER (V.3 role 09, I-04, I-14, I-146)

 1. Role:
    - Performs real OCI Distribution Spec /v2/ handshakes against configured container registries
    using bounded timeouts, redirect SSRF prevention, and Basic/Bearer auth.
 2. Invariants:
    - Uses resilience.NewHTTPClient; never raw &http.Client{}.
    - Never logs secrets or Authorization headers.
    - Every function <= 30 non-blank lines; <= 5 parameters; zero inline comments below this header.
*/
package adapters

import (
	"context"
	"encoding/base64"
	"io"
	"net/http"
	"strings"
	"time"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/image-security/internal/contracts"
	"internal-developer-platform/src/features/image-security/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/observability/instrument"
)

type OCIHTTPRegistryAdapter struct {
	client   *http.Client
	maxBytes int64
}

func NewOCIHTTPRegistryAdapter(timeout time.Duration, maxBytes int64) *OCIHTTPRegistryAdapter {
	return &OCIHTTPRegistryAdapter{
		client:   resilience.NewHTTPClient(resilience.HTTPClientConfig{Timeout: timeout, BlockRedirects: true}),
		maxBytes: maxBytes,
	}
}

func (a *OCIHTTPRegistryAdapter) ProbeRegistry(ctx context.Context, reg contracts.Registry, secret *ports.RegistrySecretPayload) (contracts.RegistryTestResult, error) {
	return instrument.ClientSpanResult(ctx, "oci.probe /v2/", func(ctx context.Context) (contracts.RegistryTestResult, error) {
		start := time.Now()
		res := contracts.RegistryTestResult{RegistryID: reg.ID, CheckedAt: start.UTC()}
		endpoint := strings.TrimRight(reg.URL, "/") + "/v2/"
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			return failedProbe(ctx, res, contracts.RegistryTestError{Code: "INVALID_URL", Message: err.Error()}, "validation")
		}
		applyRegistryAuthHeader(req, reg.AuthType, secret)
		var doErr error
		resp, err := instrument.ClientSpanResult(ctx, "GET oci-registry probe", func(ctx context.Context) (*http.Response, error) {
			instrument.InjectHTTPHeaders(ctx, req.Header)
			var r *http.Response
			r, doErr = a.client.Do(req)
			return r, instrument.FromExternal(doErr)
		})
		elapsed := time.Since(start).Milliseconds()
		res.LatencyMs = &elapsed
		if err != nil {
			return failedProbe(ctx, res, contracts.RegistryTestError{Code: "UNREACHABLE", Message: doErr.Error()}, "unavailable")
		}
		defer func() { _ = resp.Body.Close() }()
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, a.maxBytes))
		classifyOCIStatus(&res, resp.StatusCode)
		return res, nil
	})
}

func failedProbe(ctx context.Context, res contracts.RegistryTestResult, fail contracts.RegistryTestError, errType string) (contracts.RegistryTestResult, error) {
	res.Error = &fail
	instrument.AddEvent(ctx, "error.recovered", attribute.String("error.type", errType))
	return res, nil
}

func applyRegistryAuthHeader(req *http.Request, authType contracts.RegistryAuthType, secret *ports.RegistrySecretPayload) {
	if secret == nil || secret.Secret == "" {
		return
	}
	if authType == contracts.RegistryAuthBasic {
		creds := secret.Username + ":" + secret.Secret
		req.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(creds)))
		return
	}
	if authType == contracts.RegistryAuthToken || authType == contracts.RegistryAuthCloudIAM {
		req.Header.Set("Authorization", "Bearer "+secret.Secret)
	}
}

func classifyOCIStatus(res *contracts.RegistryTestResult, status int) {
	res.Reachable = true
	switch {
	case status >= 200 && status < 300:
		res.Authenticated = true
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		res.Authenticated = false
		res.Error = &contracts.RegistryTestError{Code: "AUTH_FAILED", Message: "registry rejected credentials"}
	default:
		res.Error = &contracts.RegistryTestError{Code: "HTTP_ERROR", Message: http.StatusText(status)}
	}
}

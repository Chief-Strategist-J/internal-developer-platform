/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CI SANDBOX VERIFICATION ADAPTER (D-CI, IMG-01, OB-03)

 1. Role:
    - Implements ports.CISandboxPort isolating the D-CI system for build, unit test, SBOM,
    Cosign signing, and Binary Authorization attestation verification in sandboxed CI.
 2. Invariants:
    - Uses resilience.NewHTTPClient exclusively (I-146); fails closed when CI base URL is unset.
    - Zero comments below package declaration; <= 30 lines and <= 5 params per function.
*/
package adapters

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/service-templates/internal/contracts"
	"internal-developer-platform/src/features/service-templates/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/kernel"
)

type CIConfig struct {
	BaseURL        string
	BearerToken    string
	RequestTimeout time.Duration
	AllowedHosts   []string
	Resilience     resilience.ResilienceConfig
}

type HTTPCISandboxAdapter struct {
	cfg      CIConfig
	client   *http.Client
	executor *resilience.ResilienceExecutor
}

var _ ports.CISandboxPort = (*HTTPCISandboxAdapter)(nil)

func NewHTTPCISandboxAdapter(cfg CIConfig) *HTTPCISandboxAdapter {
	return &HTTPCISandboxAdapter{
		cfg:      cfg,
		client:   resilience.NewHTTPClient(resilience.HTTPClientConfig{Timeout: cfg.RequestTimeout, BlockRedirects: true}),
		executor: newAdapterExecutor("service-templates-ci", cfg.Resilience),
	}
}

type ciVerifyRequestPayload struct {
	TemplateID string                      `json:"templateId"`
	SemVer     string                      `json:"semver"`
	CommitSHA  string                      `json:"commitSha"`
	Files      []contracts.RenderedFileDTO `json:"files"`
}

func (a *HTTPCISandboxAdapter) VerifyBuildAndAttest(ctx context.Context, in ports.CISandboxInput) (ports.CISandboxResult, error) {
	return instrument.ClientSpanResult(ctx, "ci.service_templates.verify_sandbox", func(c context.Context) (ports.CISandboxResult, error) {
		if strings.TrimSpace(a.cfg.BaseURL) == "" {
			return ports.CISandboxResult{}, instrument.FromExternal(&kernel.PortError{Kind: kernel.PortErrorUnavailable, Message: "D-CI base URL is not configured", Retryable: true})
		}
		if err := validateAdapterURL(a.cfg.BaseURL, a.cfg.AllowedHosts); err != nil {
			return ports.CISandboxResult{}, err
		}
		raw, err := json.Marshal(buildCIPayload(in))
		if err != nil {
			return ports.CISandboxResult{}, instrument.FromExternal(err)
		}
		var out ports.CISandboxResult
		execErr := a.executor.Execute(c, true, func(execCtx context.Context) error {
			res, rErr := a.sendVerifyRequest(execCtx, raw)
			out = res
			return rErr
		})
		return out, execErr
	}, attribute.String("template.id", in.TemplateID), attribute.String("template.semver", in.SemVer))
}

func buildCIPayload(in ports.CISandboxInput) ciVerifyRequestPayload {
	files := make([]contracts.RenderedFileDTO, 0, len(in.Files))
	for _, f := range in.Files {
		files = append(files, contracts.RenderedFileDTO{Path: f.Path, Content: f.Content})
	}
	return ciVerifyRequestPayload{TemplateID: in.TemplateID, SemVer: in.SemVer, CommitSHA: in.CommitSHA, Files: files}
}

func (a *HTTPCISandboxAdapter) sendVerifyRequest(ctx context.Context, raw []byte) (ports.CISandboxResult, error) {
	url := strings.TrimRight(a.cfg.BaseURL, "/") + "/api/v1/ci/sandbox/verify"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(raw))
	if err != nil {
		return ports.CISandboxResult{}, instrument.FromExternal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	if a.cfg.BearerToken != "" {
		req.Header.Set("Authorization", "Bearer "+a.cfg.BearerToken)
	}
	instrument.InjectHTTPHeaders(ctx, req.Header)
	resp, err := a.client.Do(req)
	if err != nil {
		instrument.Log(ctx, observability.LogLevelError, "ci sandbox http request failed")
		return ports.CISandboxResult{}, instrument.FromExternal(&kernel.PortError{Kind: kernel.PortErrorUnavailable, Message: "D-CI sandbox request failed", Cause: err, Retryable: true})
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return ports.CISandboxResult{}, instrument.FromExternal(&kernel.PortError{Kind: kernel.PortErrorUnavailable, Message: fmt.Sprintf("D-CI HTTP %d", resp.StatusCode), Retryable: resp.StatusCode >= 500})
	}
	var out ports.CISandboxResult
	if dErr := json.NewDecoder(resp.Body).Decode(&out); dErr != nil {
		return ports.CISandboxResult{}, instrument.FromExternal(dErr)
	}
	return out, nil
}

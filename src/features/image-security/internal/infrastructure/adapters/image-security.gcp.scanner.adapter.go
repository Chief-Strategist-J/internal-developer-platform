/*
ALGORITHM & ARCHITECTURE BLUEPRINT: GCP ARTIFACT ANALYSIS ADAPTER (V.3 role 09, I-04..I-15, I-42)

 1. Role:
    - Production HTTP/REST client for GCP Container Analysis v1 vulnerability occurrences,
    SBOM metadata, and Binary Authorization attestations in cloud mode.
 2. Invariants:
    - Uses resilience.NewHTTPClient (BlockRedirects: true) and resilience.ResilienceExecutor.
    - Enforces SSRF endpoint validation, optional host allowlist, 4 MiB response cap, and canonical error mapping.
    - Zero inline comments below header.
*/
package adapters

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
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
	gcpIntegrationID       = "image-security-gcp-artifact-analysis"
	defaultGCPAnalysisBase = "https://containeranalysis.googleapis.com"
)

type GCPArtifactAnalysisAdapter struct {
	baseURL      string
	projectID    string
	bearerToken  atomic.Value
	allowedHosts []string
	client       *http.Client
	executor     *resilience.ResilienceExecutor
	disabled     atomic.Bool
}

func NewGCPArtifactAnalysisAdapter(baseURL, projectID, bearerToken string, timeout time.Duration) *GCPArtifactAnalysisAdapter {
	return NewGCPArtifactAnalysisAdapterWithResilience(baseURL, projectID, bearerToken, timeout, nil)
}

func NewGCPArtifactAnalysisAdapterWithResilience(baseURL, projectID, bearerToken string, timeout time.Duration, allowedHosts []string) *GCPArtifactAnalysisAdapter {
	if strings.TrimSpace(baseURL) == "" {
		baseURL = defaultGCPAnalysisBase
	}
	if timeout <= 0 {
		timeout = defaultScannerHTTPTimeout
	}
	resCfg := resilience.DefaultResilienceConfig()
	resCfg.Provider = "gcp-artifact-analysis"
	resCfg.IntegrationID = gcpIntegrationID
	ad := &GCPArtifactAnalysisAdapter{
		baseURL:      strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		projectID:    strings.TrimSpace(projectID),
		allowedHosts: allowedHosts,
		client: resilience.NewHTTPClient(resilience.HTTPClientConfig{
			Timeout:            timeout,
			BlockRedirects:     true,
			RedirectErrMessage: "GCP HTTP redirect blocked per I-146",
		}),
		executor: resilience.NewResilienceExecutor(resCfg),
	}
	ad.bearerToken.Store(strings.TrimSpace(bearerToken))
	return ad
}

func (a *GCPArtifactAnalysisAdapter) SetDisabled(disabled bool) {
	a.disabled.Store(disabled)
}

func (a *GCPArtifactAnalysisAdapter) SetBearerToken(token string) {
	a.bearerToken.Store(strings.TrimSpace(token))
}

func (a *GCPArtifactAnalysisAdapter) Configured() bool {
	return a.projectID != "" && a.baseURL != ""
}

type gcpOccurrence struct {
	Name          string `json:"name"`
	Kind          string `json:"kind"`
	Vulnerability *struct {
		ShortDescription  string  `json:"shortDescription"`
		EffectiveSeverity string  `json:"effectiveSeverity"`
		CvssScore         float64 `json:"cvssScore"`
		PackageIssue      []struct {
			AffectedPackage string `json:"affectedPackage"`
			AffectedVersion *struct {
				FullName string `json:"fullName"`
			} `json:"affectedVersion"`
			FixedVersion *struct {
				FullName string `json:"fullName"`
			} `json:"fixedVersion"`
		} `json:"packageIssue"`
	} `json:"vulnerability"`
	Attestation *struct {
		Signature string `json:"signature"`
	} `json:"attestation"`
}

type gcpOccurrenceList struct {
	Occurrences []gcpOccurrence `json:"occurrences"`
}

func (a *GCPArtifactAnalysisAdapter) queryOccurrences(ctx context.Context, op, filter string) (gcpOccurrenceList, error) {
	start := time.Now()
	var out gcpOccurrenceList
	err := instrument.Span(ctx, "image-security.adapter."+gcpIntegrationID+"."+op, func(adapterCtx context.Context) error {
		if err := a.preflightOccurrencesQuery(adapterCtx); err != nil {
			return err
		}
		path := fmt.Sprintf("/v1/projects/%s/occurrences?filter=%s", url.PathEscape(a.projectID), url.QueryEscape(filter))
		return mapCanonicalScannerErr(a.executor.Execute(adapterCtx, true, func(execCtx context.Context) error {
			return instrument.ClientSpan(execCtx, http.MethodGet+" "+gcpIntegrationID+" "+op, func(attemptCtx context.Context) error {
				return a.doOccurrencesRequest(attemptCtx, path, &out)
			})
		}))
	})
	if err != nil {
		observability.RecordIntegrationCall(gcpIntegrationID, op, "error", "unavailable", time.Since(start))
		return out, err
	}
	observability.RecordIntegrationCall(gcpIntegrationID, op, "success", "", time.Since(start))
	return out, nil
}

func (a *GCPArtifactAnalysisAdapter) preflightOccurrencesQuery(ctx context.Context) error {
	instrument.SetAttrs(ctx, attribute.String("app.feature", "image-security"), attribute.String("app.role", "adapter"), attribute.String("integration.id", gcpIntegrationID))
	if a.disabled.Load() {
		return errors.NewDownstreamUnavailableError(gcpIntegrationID + " disabled by runtime kill switch")
	}
	if a.projectID == "" {
		return errors.NewDownstreamUnavailableError(gcpIntegrationID + " gcp_project_id not configured: fail-closed")
	}
	return validateEndpointURL(a.baseURL, a.allowedHosts)
}

func (a *GCPArtifactAnalysisAdapter) doOccurrencesRequest(ctx context.Context, path string, out *gcpOccurrenceList) error {
	req, rErr := http.NewRequestWithContext(ctx, http.MethodGet, a.baseURL+path, nil)
	if rErr != nil {
		return errors.NewInternalError(rErr.Error())
	}
	if tok, ok := a.bearerToken.Load().(string); ok && tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	instrument.InjectHTTPHeaders(ctx, req.Header)
	resp, dErr := a.client.Do(req)
	if dErr != nil {
		return errors.NewDownstreamUnavailableError(dErr.Error())
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusTooManyRequests {
		return mapRateLimitError(resp.Header.Get("Retry-After"))
	}
	if resp.StatusCode >= 400 && resp.StatusCode < 500 {
		return mapScannerClientError(resp.StatusCode, resp.Status)
	}
	if resp.StatusCode >= 500 {
		return errors.NewDownstreamUnavailableError("GCP Artifact Analysis HTTP error: " + resp.Status)
	}
	return decodeBoundedOccurrences(resp.Body, out)
}

func decodeBoundedOccurrences(body io.Reader, out *gcpOccurrenceList) error {
	payload, readErr := io.ReadAll(io.LimitReader(body, maxScannerResponseBytes+1))
	if readErr != nil {
		return errors.NewDownstreamUnavailableError(readErr.Error())
	}
	if len(payload) > maxScannerResponseBytes {
		return errors.NewDownstreamUnavailableError("GCP Artifact Analysis response exceeded 4 MiB cap")
	}
	if uErr := json.Unmarshal(payload, out); uErr != nil {
		return errors.NewDownstreamUnavailableError("invalid GCP occurrences JSON: " + uErr.Error())
	}
	return nil
}

func (a *GCPArtifactAnalysisAdapter) ScanImage(ctx context.Context, repository string, digest string) ([]contracts.VulnerabilityItem, []contracts.EmbeddedSecretFinding, error) {
	filter := fmt.Sprintf(`resourceUrl="%s@%s" AND kind="VULNERABILITY"`, repository, digest)
	list, err := a.queryOccurrences(ctx, "scan_image", filter)
	if err != nil {
		return nil, nil, err
	}
	vulns := make([]contracts.VulnerabilityItem, 0, len(list.Occurrences))
	for _, occ := range list.Occurrences {
		if occ.Vulnerability != nil {
			vulns = append(vulns, mapGCPVulnOccurrence(occ))
		}
	}
	return vulns, nil, nil
}

func mapGCPVulnOccurrence(occ gcpOccurrence) contracts.VulnerabilityItem {
	var pkgName, installedVer, fixedVer string
	if len(occ.Vulnerability.PackageIssue) > 0 {
		pi := occ.Vulnerability.PackageIssue[0]
		pkgName = pi.AffectedPackage
		if pi.AffectedVersion != nil {
			installedVer = pi.AffectedVersion.FullName
		}
		if pi.FixedVersion != nil {
			fixedVer = pi.FixedVersion.FullName
		}
	}
	return contracts.VulnerabilityItem{
		CVEID: occ.Vulnerability.ShortDescription, PackageName: pkgName, InstalledVer: installedVer,
		FixedVersion: fixedVer, HasFix: fixedVer != "",
		Severity: contracts.VulnerabilitySeverity(strings.ToUpper(occ.Vulnerability.EffectiveSeverity)), CVSSScore: occ.Vulnerability.CvssScore,
	}
}

func (a *GCPArtifactAnalysisAdapter) GetSBOMAttestation(ctx context.Context, digest string) (*contracts.SBOMAttestation, error) {
	filter := fmt.Sprintf(`resourceUrl:"%s" AND kind="SBOM_REFERENCE"`, digest)
	list, err := a.queryOccurrences(ctx, "get_sbom", filter)
	if err != nil {
		return nil, err
	}
	if len(list.Occurrences) == 0 {
		return nil, errors.NewNotFoundError("GCP SBOM occurrence not found for digest")
	}
	return &contracts.SBOMAttestation{
		Format:      "spdx-gcp-occurrence",
		Signature:   list.Occurrences[0].Name,
		SignerKeyID: "gcp-artifact-analysis",
		GeneratedAt: time.Now().UTC(),
	}, nil
}

func (a *GCPArtifactAnalysisAdapter) VerifyImageAttestation(ctx context.Context, repository string, digest string) (contracts.AttestationVerifyResult, error) {
	filter := fmt.Sprintf(`resourceUrl="%s@%s" AND kind="ATTESTATION"`, repository, digest)
	list, err := a.queryOccurrences(ctx, "verify_attestation", filter)
	if err != nil {
		return contracts.AttestationVerifyResult{Verified: false, Reason: err.Error()}, err
	}
	for _, occ := range list.Occurrences {
		if occ.Attestation != nil && occ.Attestation.Signature != "" {
			return contracts.AttestationVerifyResult{Verified: true, KeyID: occ.Name}, nil
		}
	}
	return contracts.AttestationVerifyResult{Verified: false, Reason: "no GCP Binary Authorization attestation found"}, nil
}

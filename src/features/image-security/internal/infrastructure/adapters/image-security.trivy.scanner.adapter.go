/*
ALGORITHM & ARCHITECTURE BLUEPRINT: TRIVY SCANNER ADAPTER (V.3 role 09)

 1. Role:
    - Runs the Trivy client against the configured Trivy server and maps its JSON report to findings.
 2. Invariants:
    - A locally built image (tagged repository) is scanned by its image id, so the scanned bytes are the deployed bytes.
    - Arguments are passed without a shell; the report is size bounded; any failure is a dependency error.
    - Trivy produces no signed SBOM, so none is reported.
    - Zero inline comments below this header.
*/
package adapters

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"time"

	"internal-developer-platform/src/features/image-security/internal/contracts"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/errors"
)

const (
	maxTrivyReportBytes = 64 << 20
	maxTrivyErrorBytes  = 2 << 10
)

type TrivyScannerAdapter struct {
	binary    string
	serverURL string
	timeout   time.Duration
}

func NewTrivyScannerAdapter(binary, serverURL string, timeout time.Duration) *TrivyScannerAdapter {
	return &TrivyScannerAdapter{binary: binary, serverURL: serverURL, timeout: timeout}
}

type trivyReport struct {
	Results []struct {
		Target          string               `json:"Target"`
		Vulnerabilities []trivyVulnerability `json:"Vulnerabilities"`
		Secrets         []trivySecret        `json:"Secrets"`
	} `json:"Results"`
}

type trivyVulnerability struct {
	ID            string     `json:"VulnerabilityID"`
	Package       string     `json:"PkgName"`
	Installed     string     `json:"InstalledVersion"`
	Fixed         string     `json:"FixedVersion"`
	Severity      string     `json:"Severity"`
	PublishedDate *time.Time `json:"PublishedDate"`
	CVSS          map[string]struct {
		V3Score float64 `json:"V3Score"`
	} `json:"CVSS"`
}

type trivySecret struct {
	RuleID   string `json:"RuleID"`
	Title    string `json:"Title"`
	Category string `json:"Category"`
}

func TrivyTarget(repository, digest string) string {
	if strings.Contains(path.Base(repository), ":") {
		return digest
	}
	return repository + "@" + digest
}

func (a *TrivyScannerAdapter) ScanImage(ctx context.Context, repository string, digest string) ([]contracts.VulnerabilityItem, []contracts.EmbeddedSecretFinding, error) {
	target := TrivyTarget(repository, digest)
	if a.binary == "" || a.serverURL == "" || strings.HasPrefix(target, "-") {
		return nil, nil, errors.NewDownstreamUnavailableError("trivy scanner is not configured")
	}
	if a.timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, a.timeout)
		defer cancel()
	}
	raw, err := instrument.ClientSpanResult(ctx, "image-security.adapter.trivy.scan_image", func(ctx context.Context) ([]byte, error) {
		out, runErr := a.run(ctx, target)
		if runErr != nil {
			return nil, errors.NewDownstreamUnavailableError("trivy scan failed: " + runErr.Error())
		}
		return out, nil
	})
	if err != nil {
		return nil, nil, err
	}
	return ParseTrivyReport(raw)
}

func (a *TrivyScannerAdapter) run(ctx context.Context, target string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, a.binary, "image", "--server", a.serverURL, "--format", "json", "--scanners", "vuln,secret",
		"--quiet", "--cache-dir", filepath.Join(os.TempDir(), "trivy"), target)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	raw, readErr := io.ReadAll(io.LimitReader(out, maxTrivyReportBytes))
	_, drainErr := io.Copy(io.Discard, out)
	if err := cmd.Wait(); err != nil {
		tail := stderr.Bytes()[max(0, stderr.Len()-maxTrivyErrorBytes):]
		instrument.Log(ctx, observability.LogLevelWarn, "trivy client failed", observability.String("image.target", target), observability.String("error", string(tail)))
		return nil, err
	}
	if readErr != nil {
		return nil, readErr
	}
	return raw, drainErr
}

func ParseTrivyReport(raw []byte) ([]contracts.VulnerabilityItem, []contracts.EmbeddedSecretFinding, error) {
	var report trivyReport
	if err := json.Unmarshal(raw, &report); err != nil {
		return nil, nil, errors.NewDownstreamUnavailableError("trivy report is not readable")
	}
	var vulns []contracts.VulnerabilityItem
	var secrets []contracts.EmbeddedSecretFinding
	for _, result := range report.Results {
		for _, v := range result.Vulnerabilities {
			vulns = append(vulns, trivyItem(v))
		}
		for _, s := range result.Secrets {
			secrets = append(secrets, contracts.EmbeddedSecretFinding{RuleID: s.RuleID, Description: s.Title, FilePath: result.Target, SecretType: s.Category})
		}
	}
	return vulns, secrets, nil
}

func trivyItem(v trivyVulnerability) contracts.VulnerabilityItem {
	item := contracts.VulnerabilityItem{
		CVEID: v.ID, PackageName: v.Package, InstalledVer: v.Installed, FixedVersion: v.Fixed,
		Severity: contracts.VulnerabilitySeverity(v.Severity), HasFix: v.Fixed != "",
	}
	if v.PublishedDate != nil {
		item.PublishedDate = *v.PublishedDate
	}
	for _, score := range v.CVSS {
		item.CVSSScore = max(item.CVSSScore, score.V3Score)
	}
	return item
}

func (a *TrivyScannerAdapter) GetSBOMAttestation(context.Context, string) (*contracts.SBOMAttestation, error) {
	return nil, errors.NewNotFoundError("trivy provides no signed SBOM attestation")
}

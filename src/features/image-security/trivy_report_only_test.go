package imagesecurity_test

import (
	"testing"

	"internal-developer-platform/src/features/image-security/internal/infrastructure/adapters"

	"github.com/stretchr/testify/require"
)

func TestTrivyReportAndTarget(t *testing.T) {
	vulns, secrets, err := adapters.ParseTrivyReport([]byte(`{"Results":[{"Target":"app/key","Vulnerabilities":[{"VulnerabilityID":"CVE-1","PkgName":"libc","InstalledVersion":"1","FixedVersion":"2","Severity":"CRITICAL","CVSS":{"nvd":{"V3Score":9.8}}}],"Secrets":[{"RuleID":"private-key","Title":"Private Key","Category":"AsymmetricPrivateKey"}]}]}`))
	require.NoError(t, err)
	require.Len(t, vulns, 1)
	require.True(t, vulns[0].HasFix)
	require.InDelta(t, 9.8, vulns[0].CVSSScore, 0.001)
	require.Equal(t, "app/key", secrets[0].FilePath)
	require.Equal(t, "sha256:ab", adapters.TrivyTarget("demo-service:latest", "sha256:ab"))
	require.Equal(t, "host:5000/demo@sha256:ab", adapters.TrivyTarget("host:5000/demo", "sha256:ab"))
}

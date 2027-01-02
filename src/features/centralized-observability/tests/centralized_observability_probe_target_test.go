package tests

import (
	"testing"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
)

func TestProbeHTTPTargetAcceptsOnlyPlainWebAddresses(t *testing.T) {
	for _, target := range []string{"https://api.example.com/health", "http://web.dev.svc.cluster.local:8080/ready?x=1", "https://[2001:db8::1]:443/"} {
		if !contracts.ProbeHTTPTarget.MatchString(target) {
			t.Errorf("%q must be accepted", target)
		}
	}
	for _, target := range []string{"", "example.com", "file:///etc/passwd", "gopher://host/x", "https://user:secret@host/", "https://host@other/", "https://ho st/", "https://host/a b"} {
		if contracts.ProbeHTTPTarget.MatchString(target) {
			t.Errorf("%q must be refused", target)
		}
	}
}

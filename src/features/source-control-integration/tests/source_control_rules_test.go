/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL DOMAIN RULES TESTS (V.3, I-51, SEC-SSRF)

 1. Role:
    - Verifies URL detection, SSRF IP/scheme blocking, HMAC webhook signatures, timestamp replay bounds, and credential/ledger rules.
 2. Invariants:
    - Zero network or DB dependencies; pure deterministic assertions. Zero inline comments below this header.
*/
package tests

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net"
	"net/netip"
	"strconv"
	"testing"
	"time"

	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
	"internal-developer-platform/src/features/source-control-integration/internal/domain/rules"
)

func sciRuleConfig() contracts.Config {
	return contracts.Config{
		Enabled:                     true,
		ChangeBranchPrefix:          "idp/change-",
		ProtectedBranches:           []string{"main", "master"},
		WebhookSecretOverlapSeconds: 3600,
		WebhookReplayWindowSeconds:  300,
		Providers: map[string]contracts.ProviderSpec{
			"github": {
				Type:        "github",
				CloudHosts:  []string{"api.github.com"},
				WebHosts:    []string{"github.com"},
				AuthSchemes: []string{"token", "app", "oauth"},
				AuthCredentialKeys: map[string][]string{
					"token": {"token"},
					"app":   {"app_id", "installation_id", "private_key"},
				},
				DefaultCapabilities: []string{"read", "write-branch"},
				ScopeCapabilities:   map[string][]string{"repo": {"read", "write-branch"}},
			},
		},
	}
}

func TestRules_DetectRepository(t *testing.T) {
	cfg := sciRuleConfig()
	det, err := rules.DetectRepository("https://github.com/acme/service-api.git", cfg, nil)
	if err != nil || det.Provider != "github" || det.Owner != "acme" || det.Name != "service-api" {
		t.Fatalf("unexpected detection: %+v err=%v", det, err)
	}
	detGHE, err := rules.DetectRepository("https://git.corp.internal/platform/core", cfg, []string{"git.corp.internal"})
	if err != nil || detGHE.Host != "git.corp.internal" || detGHE.Owner != "platform" || detGHE.Name != "core" {
		t.Fatalf("unexpected GHE detection: %+v err=%v", detGHE, err)
	}
	if _, err := rules.DetectRepository("https://evil.example.com/a/b", cfg, nil); !errors.Is(err, contracts.ErrUnsupportedProvider) {
		t.Fatalf("expected ErrUnsupportedProvider, got %v", err)
	}
}

func TestRules_ValidateBaseURLAndSSRF(t *testing.T) {
	if _, err := rules.ValidateBaseURL("http://api.github.com", rules.URLPolicy{AllowedHosts: []string{"api.github.com"}}); !errors.Is(err, contracts.ErrHostNotAllowed) {
		t.Fatalf("expected http rejection, got %v", err)
	}
	if _, err := rules.ValidateBaseURL("https://169.254.169.254/latest", rules.URLPolicy{AllowedHosts: []string{"169.254.169.254"}}); !errors.Is(err, contracts.ErrHostNotAllowed) {
		t.Fatalf("expected metadata IP rejection, got %v", err)
	}
	if !rules.IsBlockedIP(net.ParseIP("127.0.0.1"), false) || rules.IsBlockedIP(net.ParseIP("127.0.0.1"), true) {
		t.Fatal("loopback policy mismatch")
	}
	if !rules.IsBlockedAddr(netip.MustParseAddr("10.0.0.5"), false) || rules.IsBlockedAddr(netip.MustParseAddr("8.8.8.8"), false) {
		t.Fatal("addr SSRF policy mismatch")
	}
}

func TestRules_VerifySignatureAndOverlap(t *testing.T) {
	body := []byte(`{"action":"opened"}`)
	mac := hmac.New(sha256.New, []byte("top-secret"))
	_, _ = mac.Write(body)
	sig := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	hdrs := map[string]string{"x-hub-signature-256": sig}
	if !rules.VerifySignature(rules.Signature{Scheme: contracts.SchemeHMACPrefixed, Header: "X-Hub-Signature-256", Headers: hdrs, Body: body}, "top-secret") {
		t.Fatal("expected valid hmac-sha256-prefixed signature")
	}
	if rules.VerifySignature(rules.Signature{Scheme: contracts.SchemeHMACPrefixed, Header: "X-Hub-Signature-256", Headers: hdrs, Body: body}, "wrong") {
		t.Fatal("expected mismatch rejection")
	}
	now := time.Unix(1700000000, 0).UTC()
	rot := now.Add(-10 * time.Minute)
	repo := contracts.Repository{WebhookSecretRef: "cur", PrevSecretRef: "prev", SecretRotatedAt: &rot}
	refs := rules.WebhookSecretRefs(repo, now, time.Hour)
	if len(refs) != 2 || refs[0] != "cur" || refs[1] != "prev" {
		t.Fatalf("expected dual secret overlap, got %v", refs)
	}
	expired := rules.WebhookSecretRefs(repo, now.Add(2*time.Hour), time.Hour)
	if len(expired) != 1 || expired[0] != "cur" {
		t.Fatalf("expected previous secret expired, got %v", expired)
	}
}

func TestRules_VerifyWebhookTimestamp(t *testing.T) {
	now := time.Unix(1700000000, 0).UTC()
	window := 300 * time.Second
	if !rules.VerifyWebhookTimestamp(map[string]string{}, now, window) {
		t.Fatal("absent timestamp header should remain compatible")
	}
	okHdr := map[string]string{"x-github-hook-timestamp": strconv.FormatInt(now.Add(-60*time.Second).Unix(), 10)}
	if !rules.VerifyWebhookTimestamp(okHdr, now, window) {
		t.Fatal("expected recent timestamp acceptance")
	}
	staleHdr := map[string]string{"x-github-hook-timestamp": strconv.FormatInt(now.Add(-600*time.Second).Unix(), 10)}
	if rules.VerifyWebhookTimestamp(staleHdr, now, window) {
		t.Fatal("expected stale timestamp rejection")
	}
}

func TestRules_CredentialsCapabilitiesAndLedger(t *testing.T) {
	spec := sciRuleConfig().Providers["github"]
	if !rules.CredentialRefsComplete(spec, "app", map[string]string{"app_id": "1", "installation_id": "2", "private_key": "sec_1"}) {
		t.Fatal("expected complete app credential refs")
	}
	if rules.CredentialRefsComplete(spec, "app", map[string]string{"app_id": "1"}) {
		t.Fatal("expected incomplete app credential refs to fail")
	}
	key := rules.LedgerKey("scb_1:ref:sha", "github-actions", 1)
	if key != "scb_1:ref:sha:v:github-actions:1" {
		t.Fatalf("unexpected ledger key %q", key)
	}
	if rules.ParamsDigest("a", "b") == "" || rules.WithinLimit(5, 5) == nil {
		t.Fatal("expected non-empty digest and limit violation")
	}
}

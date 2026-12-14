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
	if rules.VerifyWebhookTimestamp(map[string]string{}, now, window) {
		t.Fatal("missing timestamp header must fail closed")
	}
	if rules.VerifyWebhookTimestamp(map[string]string{"date": now.Format(time.RFC1123)}, now, window) {
		t.Fatal("unsigned Date header must fail closed")
	}
	if rules.VerifyWebhookTimestamp(map[string]string{"x-github-hook-timestamp": strconv.FormatInt(now.Unix(), 10)}, now, 0) {
		t.Fatal("non-positive replay window must fail closed")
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

func TestRules_TypedWebhookParsers(t *testing.T) {
	ghSpec := contracts.ProviderSpec{Type: "github", WebhookEventHeader: "X-GitHub-Event", WebhookDeliveryHeader: "X-GitHub-Delivery"}
	ev, err := rules.ParseWebhookEvent(ghSpec, map[string]string{"x-github-event": "workflow_run", "x-github-delivery": "d-1"}, []byte(`{"repository":{"full_name":"acme/api"},"workflow_run":{"id":42,"conclusion":"success"},"after":"deadbeef"}`))
	if err != nil || ev.Repository != "acme/api" || ev.RunID != "42" || ev.RunState != "success" {
		t.Fatalf("unexpected GitHub parsed event: %+v err=%v", ev, err)
	}
	bbSpec := contracts.ProviderSpec{Type: "bitbucket"}
	bbEv, err := rules.ParseWebhookEvent(bbSpec, map[string]string{}, []byte(`{"repository":{"full_name":"acme/bb"},"push":{"changes":[{"new":{"name":"main","target":{"hash":"abcd"}}}]}}`))
	if err != nil || bbEv.Repository != "acme/bb" || bbEv.Ref != "main" || bbEv.SHA != "abcd" {
		t.Fatalf("unexpected Bitbucket parsed event: %+v err=%v", bbEv, err)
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

func TestRules_WorkflowValidatorsAndLogRedaction(t *testing.T) {
	if !rules.ValidCommitSHA("abcdef1234567") || rules.ValidCommitSHA("abc") || rules.ValidCommitSHA("../bad") || rules.ValidCommitSHA("zzzzzzz") {
		t.Fatal("ValidCommitSHA boundary mismatch")
	}
	if !rules.ValidNumericID("9007199254740993") || rules.ValidNumericID("0") || rules.ValidNumericID("-1") || rules.ValidNumericID("12a") {
		t.Fatal("ValidNumericID boundary mismatch")
	}
	if !rules.ValidBranchRef("feat/explorer-branch") || rules.ValidBranchRef("../evil") || rules.ValidBranchRef("main.lock") || rules.ValidBranchRef("a//b") {
		t.Fatal("ValidBranchRef boundary mismatch")
	}
	rawLog := "token=ghp_1234567890abcdef auth=Bearer my.jwt.token\n-----BEGIN " + "RSA PRIVATE KEY-----\nMIIEowIBAAK\n-----END RSA PRIVATE KEY-----\n"
	scrubbed := rules.RedactLogSecrets(rawLog)
	for _, secret := range []string{"ghp_1234567890abcdef", "my.jwt.token", "MIIEowIBAAK"} {
		if contains := len(scrubbed) > 0 && (func() bool { return indexOf(scrubbed, secret) >= 0 })(); contains {
			t.Fatalf("secret %q leaked in scrubbed log: %s", secret, scrubbed)
		}
	}
}

func indexOf(haystack, needle string) int {
	for i := 0; i+len(needle) <= len(haystack); i++ {
		if haystack[i:i+len(needle)] == needle {
			return i
		}
	}
	return -1
}

func TestRules_WorkflowDispatchYAMLValidation(t *testing.T) {
	yml := []byte(`
name: deploy
on:
  push:
    branches: [main]
  workflow_dispatch:
    inputs:
      env:
        required: true
        type: choice
        options: [staging, prod]
      dryRun:
        required: false
        default: "false"
        type: boolean
      retries:
        required: false
        type: number
`)
	if err := rules.ValidateWorkflowDispatch("active", yml, map[string]string{"env": "staging", "dryRun": "true", "retries": "3"}); err != nil {
		t.Fatalf("expected valid dispatch inputs, got %v", err)
	}
	for _, tc := range []struct {
		name   string
		state  string
		yaml   []byte
		inputs map[string]string
	}{
		{"inactive_workflow", "disabled_manually", yml, map[string]string{"env": "staging"}},
		{"no_dispatch_trigger", "active", []byte("name: ci\non: [push]\n"), map[string]string{}},
		{"missing_required", "active", yml, map[string]string{"dryRun": "true"}},
		{"unknown_input", "active", yml, map[string]string{"env": "staging", "extra": "1"}},
		{"invalid_choice", "active", yml, map[string]string{"env": "dev"}},
		{"invalid_boolean", "active", yml, map[string]string{"env": "staging", "dryRun": "yes"}},
		{"invalid_number", "active", yml, map[string]string{"env": "staging", "retries": "NaN"}},
	} {
		if err := rules.ValidateWorkflowDispatch(tc.state, tc.yaml, tc.inputs); !errors.Is(err, contracts.ErrWorkflowRule) {
			t.Fatalf("%s: expected ErrWorkflowRule, got %v", tc.name, err)
		}
	}
}

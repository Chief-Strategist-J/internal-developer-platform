/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL SCHEMA & CONFIG VALIDATION TESTS (V.3)

 1. Role:
    - Verifies Config.Validate(), command normalization, secret redaction invariants, and RFC 9562 UUIDv7 generation.
 2. Invariants:
    - Credential String/GoString/LogValue/MarshalText never reveal secret bytes. Zero inline comments below this header.
*/
package tests

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
)

func fullValidConfig() contracts.Config {
	cfg := sciRuleConfig()
	cfg.VerifyTimeoutSeconds, cfg.CommitTimeoutSeconds, cfg.CITimeoutSeconds = 10, 15, 15
	cfg.MaxConnectionsPerTenant, cfg.MaxRepositoriesPerConnection, cfg.MaxCIBindingsPerRepository = 25, 500, 20
	cfg.MaxListLimit, cfg.WebhookMaxBodyBytes, cfg.WebhookReplayWindowSeconds = 100, 1048576, 300
	cfg.WebhookSecretOverlapSeconds, cfg.WebhookRatePerMinute, cfg.WebhookDeadlineSeconds = 3600, 600, 5
	cfg.RelayIntervalSeconds, cfg.RelayBatchSize, cfg.OutboxRetentionDays = 5, 100, 7
	cfg.InboxRetentionDays, cfg.CIPollIntervalSeconds, cfg.CIPollBatchSize = 14, 30, 50
	cfg.RetryMaxAttempts, cfg.RetryBaseBackoffMillis, cfg.RetryMaxBackoffSeconds = 3, 200, 5
	cfg.MaxRetryAfterSeconds, cfg.MaxResponseBytes, cfg.RequestsPerSecond = 15, 4194304, 20
	return cfg
}

func TestSchema_ConfigValidation(t *testing.T) {
	if err := (contracts.Config{Enabled: false}).Validate(); err != nil {
		t.Fatalf("disabled config should pass: %v", err)
	}
	if err := (contracts.Config{Enabled: true}).Validate(); err == nil {
		t.Fatal("empty enabled config must fail validation")
	}
	if err := fullValidConfig().Validate(); err != nil {
		t.Fatalf("valid config rejected: %v", err)
	}
}

func TestSchema_CommandNormalizers(t *testing.T) {
	cfg := fullValidConfig()
	rc := contracts.RegisterConnection{
		TenantID: "t1", Provider: "github", Name: "corp", AuthScheme: "app",
		CredentialRefs: map[string]string{"app_id": "s1", "installation_id": "s2", "private_key": "s3"},
	}
	if err := rc.Normalize(cfg); err != nil || rc.BaseURL != "" {
		if err != nil {
			t.Fatalf("RegisterConnection.Normalize failed: %v", err)
		}
	}
	oauth := contracts.ExchangeOAuthCommand{TenantID: "t1", Code: "abc", SecretName: "gh-user"}
	if err := oauth.Normalize(cfg); err != nil {
		t.Fatalf("ExchangeOAuthCommand.Normalize failed: %v", err)
	}
	cmp := contracts.CompareQuery{TenantID: "t1", RepositoryID: "scr_1", Base: "main", Head: "feat/x"}
	if err := cmp.Normalize(); err != nil {
		t.Fatalf("CompareQuery.Normalize failed: %v", err)
	}
	badCmp := contracts.CompareQuery{TenantID: "t1", RepositoryID: "scr_1", Base: "../bad", Head: "main"}
	if err := badCmp.Normalize(); !errors.Is(err, contracts.ErrInvalid) {
		t.Fatalf("expected ErrInvalid for bad branch ref, got %v", err)
	}
}

func TestSchema_CredentialRedactionAndUUIDv7(t *testing.T) {
	cred := contracts.NewCredential("ghp_super_secret_token")
	var buf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&buf, nil))
	logger.Info("check", "cred", cred)
	raw, _ := json.Marshal(cred)
	if strings.Contains(cred.String()+cred.GoString()+buf.String()+string(raw), "ghp_super_secret_token") {
		t.Fatal("credential leaked across String/GoString/slog/JSON")
	}
	id, err := contracts.DefaultRuntime().IDs.NewID()
	if err != nil || len(id) != 36 || id[14] != '7' {
		t.Fatalf("expected UUIDv7 format, got %q err=%v", id, err)
	}
}

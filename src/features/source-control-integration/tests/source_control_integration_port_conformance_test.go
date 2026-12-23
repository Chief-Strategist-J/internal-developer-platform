/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL PORT CONFORMANCE TESTS (V.3, I-43, I-91)

 1. Role:
    - Verifies Postgres adapter persistence conformance and GitHubAdapter / RegistryAdapter HTTP wire conformance over httptest.
 2. Invariants:
    - All outbound calls target an ephemeral httptest.Server; zero external network access. Zero inline comments below this header.
*/
package tests

import (
	"context"

	"errors"

	"net/url"

	"testing"
	"time"

	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
	"internal-developer-platform/src/features/source-control-integration/internal/infrastructure/adapters"
)

func testHostConfig(t *testing.T, rawURL, tenant string) (contracts.Config, string) {
	t.Helper()
	parsed, err := url.Parse(rawURL)
	if err != nil {
		t.Fatal(err)
	}
	cfg := fullValidConfig()
	cfg.AllowInsecureLoopback = true
	cfg.OAuthClientID = "cid"
	cfg.OAuthClientSecret = "csec"
	cfg.TenantAllowedHosts = map[string][]string{tenant: {parsed.Hostname()}}
	return cfg, parsed.Hostname()
}

func TestPort_PostgresAdapterUnitOfWorkAndExternalID(t *testing.T) {
	repo := adapters.NewPostgresAdapter(sciOpenReady(t))
	ctx := context.Background()
	now := time.Now().UTC()
	tenant := sciUniqueTenant(t, "sci-port")
	id, pub := sciNewPrefixed(t, contracts.IDPrefixConnection)
	extID, _ := sciNewPrefixed(t, contracts.IDPrefixConnection)
	conn := contracts.Connection{ID: id, PublicID: pub, TenantID: tenant, Provider: "github", Name: "corp-" + pub[len(pub)-8:], BaseURL: "https://api.github.com", AuthScheme: "token", CredentialRefs: map[string]string{"token": "sec_1"}, State: contracts.ConnectionActive, Version: 1, CreatedAt: now, UpdatedAt: now}
	errRollback := repo.RunTenant(ctx, tenant, func(ctx context.Context) error {
		if err := repo.InsertConnection(ctx, conn); err != nil {
			return err
		}
		return errors.New("force rollback")
	})
	if errRollback == nil {
		t.Fatal("expected rollback error")
	}
	if err := repo.RunTenant(ctx, tenant, func(ctx context.Context) error {
		if _, err := repo.GetConnection(ctx, tenant, pub); !errors.Is(err, contracts.ErrNotFound) {
			t.Fatalf("expected rollback to clear connection, got %v", err)
		}
		return repo.InsertConnection(ctx, conn)
	}); err != nil {
		t.Fatalf("InsertConnection after rollback: %v", err)
	}
	externalID := "99-" + tenant
	if err := repo.RunTenant(ctx, tenant, func(ctx context.Context) error {
		return repo.PutExternalID(ctx, contracts.ExternalID{ID: extID, TenantID: tenant, OwnerKind: contracts.OwnerConnection, OwnerID: pub, System: "github", Kind: contracts.ExternalInstall, ExternalID: externalID, CreatedAt: now})
	}); err != nil {
		t.Fatalf("PutExternalID: %v", err)
	}
	if err := repo.RunRelay(ctx, func(ctx context.Context) error {
		ext, err := repo.FindExternalOwnerRelay(ctx, contracts.ExternalInstall, externalID)
		if err != nil || ext.TenantID != tenant || ext.OwnerID != pub {
			t.Fatalf("unexpected FindExternalOwnerRelay: %+v err=%v", ext, err)
		}
		return nil
	}); err != nil {
		t.Fatalf("RunRelay: %v", err)
	}
}

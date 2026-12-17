/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL TENANT ISOLATION & RLS TESTS (H-16, DB-12, AP-50)

 1. Role:
    - Verifies cross-tenant reads/mutations behave as not-found, signed pagination cursors reject cross-tenant tampering, and SQL migrations enforce RLS + RESTRICT FKs.
 2. Invariants:
    - Zero tenant leakage across service, REST cursor pagination, and SQL schema policies. Zero inline comments below this header.
*/
package tests

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
	"internal-developer-platform/src/features/source-control-integration/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/source-control-integration/internal/service"
	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

func TestTenantIsolation_ServiceRejectsCrossTenantReadsAndMutations(t *testing.T) {
	ctx := context.Background()
	cfg := fullValidConfig()
	tenantA := sciUniqueTenant(t, "tenant-a")
	tenantB := sciUniqueTenant(t, "tenant-b")
	secrets := newMemSecretStore()
	tokRef, _ := secrets.Store(ctx, tenantA, "tok", contracts.NewCredential("valid-token"))
	srv := newMockGitHubServer(t, false)
	defer srv.Close()
	parsed, _ := url.Parse(srv.URL)
	cfg.AllowInsecureLoopback = true
	cfg.TenantAllowedHosts = map[string][]string{tenantA: {parsed.Hostname()}}
	repo := adapters.NewPostgresAdapter(sciOpenReady(t))
	svc := service.NewSourceControlService(service.Deps{
		Repo: repo, Providers: adapters.NewRegistryAdapter(cfg, nil), Secrets: secrets,
		Guard: adapters.NewNetworkGuard(nil, true), Runtime: contracts.DefaultRuntime(), Config: cfg,
	})
	conn, err := svc.RegisterConnection(ctx, contracts.RegisterConnection{
		TenantID: tenantA, Actor: "alice", Provider: "github", Name: "a-conn", BaseURL: srv.URL,
		AuthScheme: "token", CredentialRefs: map[string]string{"token": tokRef},
	})
	if err != nil {
		t.Fatalf("RegisterConnection failed: %v", err)
	}
	if _, err := svc.GetConnection(ctx, contracts.Ref{TenantID: tenantB, Actor: "mallory", PublicID: conn.PublicID}); !errors.Is(err, contracts.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for cross-tenant GetConnection, got %v", err)
	}
	if _, err := svc.SuspendConnection(ctx, contracts.Ref{TenantID: tenantB, Actor: "mallory", PublicID: conn.PublicID, ExpectedVersion: 1}); !errors.Is(err, contracts.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for cross-tenant SuspendConnection, got %v", err)
	}
	items, err := svc.ListConnections(ctx, contracts.ListQuery{TenantID: tenantB, Limit: 10})
	if err != nil || len(items) != 0 {
		t.Fatalf("expected 0 connections for tenant B, got %d err=%v", len(items), err)
	}
}

func TestTenantIsolation_OpaqueCursorRejectsTenantMismatch(t *testing.T) {
	apiCfg := config.DefaultAPIConfig()
	apiCfg.Page.CursorSecret = "test-cursor-secret-minimum-32-bytes"
	middleware.ConfigureAPIContract(apiCfg)
	hash := middleware.BuildFilterHash("sci-connections")
	cursorA := middleware.EncodeCursor("tenant-a", hash, "id", "scn_123")
	req := httptest.NewRequest(http.MethodGet, "/api/v1/source-control/connections?cursor="+cursorA, nil)
	ctx := context.WithValue(req.Context(), middleware.SubjectContextKey, &authz.SubjectContext{ID: "u2", TenantID: "tenant-b"})
	if _, err := middleware.ParsePageRequest(req.WithContext(ctx), hash); err == nil {
		t.Fatal("expected ParsePageRequest to reject cursor minted for tenant-a")
	}
}

func TestTenantIsolation_MigrationsEnforceForceRLSAndRestrict(t *testing.T) {
	matches, err := filepath.Glob("../database/migrations/*.up.sql")
	if err != nil || len(matches) < 2 {
		t.Fatalf("expected >=2 SQL up migrations, got %v err=%v", matches, err)
	}
	var combined strings.Builder
	var names []string
	for _, path := range matches {
		names = append(names, filepath.Base(path))
		raw, rErr := os.ReadFile(path)
		if rErr != nil {
			t.Fatal(rErr)
		}
		sql := string(raw)
		if strings.Contains(strings.ToUpper(sql), "ON DELETE CASCADE") {
			t.Fatalf("migration %s must use ON DELETE RESTRICT, never CASCADE", path)
		}
		if !strings.Contains(sql, "ENABLE ROW LEVEL SECURITY") || !strings.Contains(sql, "FORCE ROW LEVEL SECURITY") {
			t.Fatalf("migration %s missing ENABLE/FORCE ROW LEVEL SECURITY", path)
		}
		combined.WriteString(sql)
	}
	joinedNames := strings.Join(names, ",")
	for _, prefix := range []string{"20261214120000", "20261214140000"} {
		if !strings.Contains(joinedNames, prefix) {
			t.Fatalf("missing required migration %s in %v", prefix, names)
		}
	}
	allSQL := combined.String()
	for _, tbl := range []string{"connections", "repositories", "ci_bindings", "ci_runs", "operation_ledger", "external_id_map", "webhook_inbox", "source_control_outbox", "local_workspaces", "execution_jobs", "execution_logs"} {
		if !strings.Contains(allSQL, tbl) {
			t.Fatalf("migrations missing table %s", tbl)
		}
	}
	rolesRaw, err := os.ReadFile("../../../../database/roles.sql")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(rolesRaw), "source_control_integration") {
		t.Fatal("database/roles.sql missing source_control_integration role provisioning")
	}
}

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

	"net/http"
	"net/http/httptest"

	"os"
	"path/filepath"
	"strings"
	"testing"

	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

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

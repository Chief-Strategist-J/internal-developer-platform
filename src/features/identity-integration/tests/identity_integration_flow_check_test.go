/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IDENTITY-INTEGRATION FLOW CHECK TESTS (DC-120)

 1. Role:
    - Verifies FLOW_CHECK_* invariant query declarations in identity-integration/internal/infrastructure/queries/.
    - Confirms queries return violating rows (never counts), use explicit columns, and reference schema-qualified tables.
 2. Invariants:
    - Runs completely without a database; executes live SQL checks only when DATABASE_URL is reachable.
    - Zero inline comments below this header.
*/
package tests

import (
	"context"
	"database/sql"
	"os"
	"strings"
	"testing"
	"time"

	_ "github.com/lib/pq"

	"internal-developer-platform/src/features/identity-integration/internal/infrastructure/queries"
)

func iifcFlowChecks() map[string]string {
	return map[string]string{
		"FLOW_CHECK_IDENTITY_INTEGRATION_OFFBOARDED_TENANT_ROWS": queries.FLOW_CHECK_IDENTITY_INTEGRATION_OFFBOARDED_TENANT_ROWS,
		"FLOW_CHECK_IDENTITY_INTEGRATION_OUTBOX_ORPHAN_TENANT":   queries.FLOW_CHECK_IDENTITY_INTEGRATION_OUTBOX_ORPHAN_TENANT,
	}
}

func TestDC120_IdentityIntegrationFlowCheckDeclarations(t *testing.T) {
	checks := iifcFlowChecks()
	if len(checks) == 0 {
		t.Fatal("expected at least one FLOW_CHECK_* query")
	}
	for name, sqlText := range checks {
		trimmed := strings.TrimSpace(sqlText)
		upper := strings.ToUpper(trimmed)
		if !strings.HasPrefix(upper, "SELECT ") {
			t.Errorf("%s must start with SELECT, got: %q", name, trimmed)
		}
		if strings.Contains(upper, "COUNT(") || strings.Contains(upper, "SELECT *") {
			t.Errorf("%s must return violating rows with explicit columns, not COUNT(*) or SELECT *", name)
		}
		if !strings.Contains(sqlText, "identity_integration.") {
			t.Errorf("%s must reference schema-qualified identity_integration tables", name)
		}
	}
}

func TestDC120_IdentityIntegrationFlowCheckQueriesExecutable(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL unset; skipping live Postgres execution of FLOW_CHECK_* queries")
	}
	pool, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = pool.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	var ready bool
	if err := pool.QueryRowContext(ctx, "SELECT to_regclass('identity_integration.tenant_ref') IS NOT NULL").Scan(&ready); err != nil || !ready {
		t.Skipf("identity_integration schema not available: %v", err)
	}
	for name, sqlText := range iifcFlowChecks() {
		rows, qErr := pool.QueryContext(ctx, sqlText)
		if qErr != nil {
			t.Fatalf("%s failed to execute: %v", name, qErr)
		}
		_ = rows.Close()
	}
}

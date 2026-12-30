/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE-CONTROL-INTEGRATION FLOW CHECK TESTS (DC-120)

 1. Role:
    - Verifies FLOW_CHECK_* invariant query declarations in source-control-integration/internal/infrastructure/queries/.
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

	"internal-developer-platform/src/features/source-control-integration/internal/infrastructure/queries"
)

func scifcFlowChecks() map[string]string {
	return map[string]string{
		"FLOW_CHECK_SOURCE_CONTROL_INTEGRATION_OFFBOARDED_TENANT_ROWS":         queries.FLOW_CHECK_SOURCE_CONTROL_INTEGRATION_OFFBOARDED_TENANT_ROWS,
		"FLOW_CHECK_SOURCE_CONTROL_INTEGRATION_TIMESTAMP_ORDER":                queries.FLOW_CHECK_SOURCE_CONTROL_INTEGRATION_TIMESTAMP_ORDER,
		"FLOW_CHECK_SOURCE_CONTROL_INTEGRATION_OUTBOX_STATE_DATA_DISAGREEMENT": queries.FLOW_CHECK_SOURCE_CONTROL_INTEGRATION_OUTBOX_STATE_DATA_DISAGREEMENT,
	}
}

func TestDC120_SourceControlIntegrationFlowCheckDeclarations(t *testing.T) {
	checks := scifcFlowChecks()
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
		if !strings.Contains(sqlText, "source_control_integration.") {
			t.Errorf("%s must reference schema-qualified source_control_integration tables", name)
		}
	}
}

func TestDC120_SourceControlIntegrationFlowCheckQueriesExecutable(t *testing.T) {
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
	if err := pool.QueryRowContext(ctx, "SELECT to_regclass('source_control_integration.tenant_ref') IS NOT NULL").Scan(&ready); err != nil || !ready {
		t.Skipf("source_control_integration schema not available: %v", err)
	}
	for name, sqlText := range scifcFlowChecks() {
		rows, qErr := pool.QueryContext(ctx, sqlText)
		if qErr != nil {
			t.Fatalf("%s failed to execute: %v", name, qErr)
		}
		_ = rows.Close()
	}
}

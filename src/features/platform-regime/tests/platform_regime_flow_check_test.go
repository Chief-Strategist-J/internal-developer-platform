/*
ALGORITHM & ARCHITECTURE BLUEPRINT: PLATFORM-REGIME FLOW CHECK TESTS (DC-120)

 1. Role:
    - Verifies FLOW_CHECK_* invariant query declarations in platform-regime/internal/infrastructure/queries/.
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

	"internal-developer-platform/src/features/platform-regime/internal/infrastructure/queries"
)

func prfcFlowChecks() map[string]string {
	return map[string]string{
		"FLOW_CHECK_PLATFORM_REGIME_OFFBOARDED_TENANT_ROWS":         queries.FLOW_CHECK_PLATFORM_REGIME_OFFBOARDED_TENANT_ROWS,
		"FLOW_CHECK_PLATFORM_REGIME_TIMESTAMP_ORDER":                queries.FLOW_CHECK_PLATFORM_REGIME_TIMESTAMP_ORDER,
		"FLOW_CHECK_PLATFORM_REGIME_OUTBOX_STATE_DATA_DISAGREEMENT": queries.FLOW_CHECK_PLATFORM_REGIME_OUTBOX_STATE_DATA_DISAGREEMENT,
	}
}

func TestDC120_PlatformRegimeFlowCheckDeclarations(t *testing.T) {
	checks := prfcFlowChecks()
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
		if !strings.Contains(sqlText, "platform_regime.") {
			t.Errorf("%s must reference schema-qualified platform_regime tables", name)
		}
	}
}

func TestDC120_PlatformRegimeFlowCheckQueriesExecutable(t *testing.T) {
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
	if err := pool.QueryRowContext(ctx, "SELECT to_regclass('platform_regime.tenant_ref') IS NOT NULL").Scan(&ready); err != nil || !ready {
		t.Skipf("platform_regime schema not available: %v", err)
	}
	for name, sqlText := range prfcFlowChecks() {
		rows, qErr := pool.QueryContext(ctx, sqlText)
		if qErr != nil {
			t.Fatalf("%s failed to execute: %v", name, qErr)
		}
		_ = rows.Close()
	}
}

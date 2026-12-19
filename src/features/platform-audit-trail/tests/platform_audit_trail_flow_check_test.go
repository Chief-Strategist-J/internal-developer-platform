/*
ALGORITHM & ARCHITECTURE BLUEPRINT: PLATFORM AUDIT TRAIL FLOW CHECK TESTS (DC-120)

 1. Role:
    - Verifies FLOW_CHECK_* invariant query declarations in platform-audit-trail/internal/infrastructure/queries/.
    - Confirms queries return violating rows (never counts), use explicit columns, and reference real schema tables/columns.
 2. Invariants:
    - Runs completely without a database; executes live SQL checks only when Postgres is reachable.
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

	"internal-developer-platform/src/features/platform-audit-trail/internal/infrastructure/queries"
)

func patfcFlowChecks() map[string]string {
	return map[string]string{
		"FLOW_CHECK_AUDIT_EVENTS_CHAIN_CONTINUITY":        queries.FLOW_CHECK_AUDIT_EVENTS_CHAIN_CONTINUITY,
		"FLOW_CHECK_AUDIT_CHAIN_ROOTS_COVERAGE":           queries.FLOW_CHECK_AUDIT_CHAIN_ROOTS_COVERAGE,
		"FLOW_CHECK_AUDIT_OUTBOX_PUBLISHED_MISSING_EVENT": queries.FLOW_CHECK_AUDIT_OUTBOX_PUBLISHED_MISSING_EVENT,
		"FLOW_CHECK_AUDIT_OUTBOX_STATE_DATA_DISAGREEMENT": queries.FLOW_CHECK_AUDIT_OUTBOX_STATE_DATA_DISAGREEMENT,
	}
}

func TestDC120_PlatformAuditTrailFlowCheckDeclarations(t *testing.T) {
	checks := patfcFlowChecks()
	for name, sqlText := range checks {
		trimmed := strings.TrimSpace(sqlText)
		upper := strings.ToUpper(trimmed)
		if !strings.HasPrefix(upper, "SELECT ") {
			t.Errorf("%s must start with SELECT, got: %q", name, trimmed)
		}
		if strings.Contains(upper, "COUNT(") || strings.Contains(upper, "SELECT *") {
			t.Errorf("%s must return violating rows with explicit columns, not COUNT(*) or SELECT *", name)
		}
		if !strings.Contains(sqlText, "platform_audit_trail.") {
			t.Errorf("%s must reference schema-qualified platform_audit_trail tables", name)
		}
	}
	if !strings.Contains(queries.FLOW_CHECK_AUDIT_EVENTS_CHAIN_CONTINUITY, "chain_seq") ||
		!strings.Contains(queries.FLOW_CHECK_AUDIT_EVENTS_CHAIN_CONTINUITY, "prev_hash") ||
		!strings.Contains(queries.FLOW_CHECK_AUDIT_EVENTS_CHAIN_CONTINUITY, "event_hash") {
		t.Error("FLOW_CHECK_AUDIT_EVENTS_CHAIN_CONTINUITY must reference chain_seq, prev_hash, and event_hash")
	}
	if !strings.Contains(queries.FLOW_CHECK_AUDIT_CHAIN_ROOTS_COVERAGE, "from_seq") ||
		!strings.Contains(queries.FLOW_CHECK_AUDIT_CHAIN_ROOTS_COVERAGE, "to_seq") ||
		!strings.Contains(queries.FLOW_CHECK_AUDIT_CHAIN_ROOTS_COVERAGE, "leaf_count") {
		t.Error("FLOW_CHECK_AUDIT_CHAIN_ROOTS_COVERAGE must reference from_seq, to_seq, and leaf_count")
	}
}

func TestDC120_PlatformAuditTrailFlowCheckQueriesExecutable(t *testing.T) {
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
	if err := pool.QueryRowContext(ctx, "SELECT to_regclass('platform_audit_trail.audit_events') IS NOT NULL").Scan(&ready); err != nil || !ready {
		t.Skipf("platform_audit_trail schema not available: %v", err)
	}
	for name, sqlText := range patfcFlowChecks() {
		rows, qErr := pool.QueryContext(ctx, sqlText)
		if qErr != nil {
			t.Fatalf("%s failed to execute: %v", name, qErr)
		}
		_ = rows.Close()
	}
}

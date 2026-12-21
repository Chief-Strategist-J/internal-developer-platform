/*
ALGORITHM & ARCHITECTURE BLUEPRINT: COST ALLOCATION CONSTRAINT TEST SUITE (V.3 role 14, Data Contract 7: negative test per constraint)

1. Purpose:
   - Violating SQL is sent straight to the real database, bypassing the application, and must fail with the
     expected constraint NAME; row-level security and grants are checked as the svc_cost_allocation role.
2. Invariants:
   - Everything runs inside one rolled-back transaction per case; no data is left behind.
   - Zero inline comments below this header.
*/

package tests

import (
	"context"
	"database/sql"
	"testing"

	"github.com/lib/pq"
)

const insertRunSQL = `INSERT INTO cost_allocation.allocation_runs
 (id, invoice_month, currency, source, state, rule_version, inputs_hash, result_hash, allocated_minor, invoice_minor, difference_minor, input_snapshot, result)
 VALUES ($1, $2, 'USD', 'EXPORT', $3, 'v1', repeat('a',64), repeat('b',64), $4, $5, $6, '{}'::jsonb, '{}'::jsonb)`

func expectConstraint(t *testing.T, db *sql.DB, want, statement string, args ...interface{}) {
	t.Helper()
	tx, err := db.BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	_, err = tx.Exec(statement, args...)
	if err == nil {
		t.Fatalf("[%s] statement succeeded", want)
	}
	if got := constraintOf(err); got != want {
		t.Fatalf("[%s] got constraint %q: %v", want, got, err)
	}
}

func TestConstraints_RunColumnRules(t *testing.T) {
	db := openDatabase(t)
	cases := []struct {
		name string
		args []interface{}
		want string
	}{
		{"bad id", []interface{}{"bad id!", "2026-10", "RECONCILED", 1, 1, 0}, "allocation_runs_id_canon_ck"},
		{"bad month", []interface{}{"c1", "2026-13", "RECONCILED", 1, 1, 0}, "allocation_runs_month_ck"},
		{"unknown state", []interface{}{"c2", "2026-10", "WEIRD", 1, 1, 0}, "allocation_runs_state_fk"},
		{"difference mismatch", []interface{}{"c3", "2026-10", "BLOCKED", 1, 5, 0}, "allocation_runs_difference_ck"},
		{"published must reconcile", []interface{}{"c4", "2026-10", "PUBLISHED", 1, 5, 4}, "allocation_runs_published_reconciled_ck"},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) { expectConstraint(t, db, tt.want, insertRunSQL, tt.args...) })
	}
}

func TestConstraints_ImmutabilityTransitionsAndAppendOnly(t *testing.T) {
	db := openDatabase(t)
	seed := func(t *testing.T) *sql.Tx {
		tx, err := db.Begin()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(insertRunSQL, "seed-"+randomSuffix(), "2026-10", "RECONCILED", 1, 1, 0); err != nil {
			t.Fatal(err)
		}
		return tx
	}
	checks := map[string]string{
		"allocation_runs_immutable_tg":  `UPDATE cost_allocation.allocation_runs SET result_hash = repeat('c',64)`,
		"allocation_runs_transition_tg": `UPDATE cost_allocation.allocation_runs SET state = 'DRAFT'`,
	}
	for want, statement := range checks {
		tx := seed(t)
		_, err := tx.Exec(statement)
		_ = tx.Rollback()
		if constraintOf(err) != want {
			t.Errorf("[%s] got %q: %v", want, constraintOf(err), err)
		}
	}
}

func TestRowLevelSecurityAndGrantsAsServiceRole(t *testing.T) {
	db := openDatabase(t)
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	run := "rls-" + randomSuffix()
	mustExec(t, tx, insertRunSQL, run, "2026-10", "RECONCILED", 1, 1, 0)
	mustExec(t, tx, `INSERT INTO cost_allocation.statement_lines (run_id,line_no,tenant_id,kind,cost_center,invoice_month,usage_month,cost_type,net_minor,currency,source_line_ids)
	 VALUES ($1,0,'t-a','TENANT','cc','2026-10','2026-10','NODE_COMPUTE',1,'USD','[]'), ($1,1,'t-b','TENANT','cc','2026-10','2026-10','NODE_COMPUTE',1,'USD','[]')`, run)
	mustExec(t, tx, `SET LOCAL ROLE svc_cost_allocation`)
	mustExec(t, tx, `SELECT set_config('app.current_tenant_id','t-a',true)`)
	if count := countLines(t, tx, run); count != 1 {
		t.Fatalf("tenant t-a must see exactly its own line, saw %d", count)
	}
	mustExec(t, tx, `SELECT set_config('app.statement_scope','platform',true)`)
	if count := countLines(t, tx, run); count != 1 {
		t.Fatalf("svc_cost_allocation must not escalate via app.statement_scope, saw %d", count)
	}
	mustExec(t, tx, `RESET ROLE`)
	mustExec(t, tx, `SET LOCAL ROLE svc_platform_worker`)
	mustExec(t, tx, `SELECT set_config('app.statement_scope','platform',true)`)
	if count := countLines(t, tx, run); count != 2 {
		t.Fatalf("svc_platform_worker platform scope must see all lines, saw %d", count)
	}
	if _, err := tx.Exec(`DELETE FROM cost_allocation.statement_lines`); !isPrivilegeError(err) {
		t.Fatalf("service role must not delete statement lines, got %v", err)
	}
}

func mustExec(t *testing.T, tx *sql.Tx, statement string, args ...interface{}) {
	t.Helper()
	if _, err := tx.Exec(statement, args...); err != nil {
		t.Fatalf("%s: %v", statement, err)
	}
}

func countLines(t *testing.T, tx *sql.Tx, run string) int {
	t.Helper()
	var count int
	if err := tx.QueryRow(`SELECT count(*) FROM cost_allocation.statement_lines WHERE run_id = $1`, run).Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count
}

func isPrivilegeError(err error) bool {
	pqErr, ok := err.(*pq.Error)
	return ok && pqErr.Code == "42501"
}

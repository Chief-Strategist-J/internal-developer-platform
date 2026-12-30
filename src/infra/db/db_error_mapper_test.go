/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SQLSTATE MAPPER VERIFICATION TEST (AP-37a)

1. Purpose:
  - Verifies MapPostgresError converts PostgreSQL constraint and SQLSTATE failures to safe typed
    ApplicationError / PortError values with zero leaked SQL details.

2. Invariants:
  - Zero inline comments inside function bodies (C-01).
*/
package db

import (
	stdErrors "errors"
	"strings"
	"testing"

	"github.com/lib/pq"

	sharedErrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/kernel"
)

func TestMapPostgresError_CoversSQLStatesWithoutLeakingSQL(t *testing.T) {
	nat := map[string]string{"em_projects_tenant_gcp_uq": "tenant_project"}
	rules := map[string]string{
		"fk_env_class":  "R-ENV-CLASS",
		"ck_budget_pos": "R-BUDGET-01",
	}

	dupErr := MapPostgresError(&pq.Error{Code: "23505", Constraint: "em_projects_tenant_gcp_uq", Message: "duplicate key secret"}, nat, rules)
	var portErr *kernel.PortError
	if !stdErrors.As(dupErr, &portErr) || portErr.Kind != kernel.PortErrorConflict || strings.Contains(dupErr.Error(), "duplicate key secret") {
		t.Fatalf("expected safe PortErrorConflict for 23505 natural key, got %+v", dupErr)
	}

	fkErr := MapPostgresError(&pq.Error{Code: "23503", Constraint: "fk_env_class", Detail: "SQL table leak"}, nat, rules)
	appErr, ok := sharedErrors.AsApplicationError(fkErr)
	if !ok || appErr.RuleID != "R-ENV-CLASS" || strings.Contains(fkErr.Error(), "SQL table leak") {
		t.Fatalf("expected safe RULE_VIOLATED with rule R-ENV-CLASS, got %+v", fkErr)
	}

	unmappedFK := MapPostgresError(&pq.Error{Code: "23503", Constraint: "fk_unknown", Detail: "secret detail"}, nat, rules)
	if !stdErrors.As(unmappedFK, &portErr) || portErr.Kind != kernel.PortErrorInternal || strings.Contains(unmappedFK.Error(), "secret detail") {
		t.Fatalf("expected safe PortErrorInternal for unmapped 23503, got %+v", unmappedFK)
	}

	chkErr := MapPostgresError(&pq.Error{Code: "23514", Constraint: "ck_budget_pos"}, nat, rules)
	appChk, ok := sharedErrors.AsApplicationError(chkErr)
	if !ok || appChk.RuleID != "R-BUDGET-01" {
		t.Fatalf("expected RULE_VIOLATED for 23514, got %+v", chkErr)
	}

	exclErr := MapPostgresError(&pq.Error{Code: "23P01", Constraint: ""}, nat, rules)
	appExcl, ok := sharedErrors.AsApplicationError(exclErr)
	if !ok || appExcl.RuleID != "DB_CONSTRAINT" {
		t.Fatalf("expected RULE_VIOLATED with fallback RuleID for 23P01, got %+v", exclErr)
	}

	nnErr := MapPostgresError(&pq.Error{Code: "23502", Message: "null value in column secret_col"}, nat, rules)
	if !stdErrors.As(nnErr, &portErr) || portErr.Kind != kernel.PortErrorInternal || strings.Contains(nnErr.Error(), "secret_col") {
		t.Fatalf("expected safe PortErrorInternal for 23502, got %+v", nnErr)
	}

	serErr := MapPostgresError(&pq.Error{Code: "40001"}, nat, rules)
	if !stdErrors.As(serErr, &portErr) || portErr.Kind != kernel.PortErrorUnavailable || !portErr.Retryable {
		t.Fatalf("expected retryable PortErrorUnavailable for 40001, got %+v", serErr)
	}

	roErr := MapPostgresError(&pq.Error{Code: "25006"}, nat, rules)
	if !stdErrors.As(roErr, &portErr) || portErr.Kind != kernel.PortErrorUnavailable {
		t.Fatalf("expected PortErrorUnavailable for 25006, got %+v", roErr)
	}

	toErr := MapPostgresError(&pq.Error{Code: "57014"}, nat, rules)
	appTo, ok := sharedErrors.AsApplicationError(toErr)
	if !ok || appTo.CanonicalCode != "DEADLINE_EXCEEDED" {
		t.Fatalf("expected DEADLINE_EXCEEDED for 57014, got %+v", toErr)
	}

	connErr := MapPostgresError(&pq.Error{Code: "08007"}, nat, rules)
	if !stdErrors.As(connErr, &portErr) || portErr.Kind != kernel.PortErrorUnavailable {
		t.Fatalf("expected PortErrorUnavailable for 08007, got %+v", connErr)
	}
}

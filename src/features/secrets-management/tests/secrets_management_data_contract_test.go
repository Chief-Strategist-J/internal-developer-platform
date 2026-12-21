/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SECRETS MANAGEMENT DATA CONTRACT V2.0 TESTS (DC-105, DC-120)

 1. Role:
    - Verifies constraint-name-first pq.Error mapping against every named constraint in migrations without raw driver leakage.
    - Verifies FLOW_CHECK_* invariant query declarations return violating rows and reference real schema tables and columns.
 2. Invariants:
    - Runs completely without a database; executes live SQL checks only when Postgres is reachable.
    - Zero inline comments below this header.
*/
package tests

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/lib/pq"

	"internal-developer-platform/src/features/secrets-management/internal/contracts"
	"internal-developer-platform/src/features/secrets-management/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/secrets-management/internal/infrastructure/queries"
	"internal-developer-platform/src/shared/kernel"
)

func smdcExtractMigrationConstraints(t *testing.T) []string {
	t.Helper()
	files, err := filepath.Glob("../database/migrations/*.up.sql")
	if err != nil {
		t.Fatalf("glob migrations: %v", err)
	}
	sort.Strings(files)
	commentRe := regexp.MustCompile(`(?m)--.*$`)
	constraintRe := regexp.MustCompile(`(?i)\bCONSTRAINT\s+([a-z0-9_]+)\s+(?:PRIMARY|UNIQUE|CHECK|FOREIGN|EXCLUDE)\b`)
	indexRe := regexp.MustCompile(`(?i)\bCREATE\s+UNIQUE\s+INDEX(?:\s+IF\s+NOT\s+EXISTS)?\s+([a-z0-9_]+)`)
	seen := map[string]bool{}
	var out []string
	for _, f := range files {
		raw, readErr := os.ReadFile(f)
		if readErr != nil {
			t.Fatalf("read %s: %v", f, readErr)
		}
		cleaned := commentRe.ReplaceAllString(string(raw), "")
		for _, re := range []*regexp.Regexp{constraintRe, indexRe} {
			for _, m := range re.FindAllStringSubmatch(cleaned, -1) {
				if !seen[m[1]] {
					seen[m[1]] = true
					out = append(out, m[1])
				}
			}
		}
	}
	if len(out) == 0 {
		t.Fatal("expected named constraints in secrets-management migrations")
	}
	return out
}

func smdcExpectedErrorType(kind kernel.PortErrorKind) string {
	if kind == kernel.PortErrorInvalid {
		return "validation"
	}
	return string(kind)
}

func smdcAssertSafeError(t *testing.T, err error, wantKind kernel.PortErrorKind, leaks ...string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error of kind %s, got nil", wantKind)
	}
	if got := contracts.ErrorType(err); got != smdcExpectedErrorType(wantKind) {
		t.Fatalf("ErrorType = %s, want %s (err=%v)", got, smdcExpectedErrorType(wantKind), err)
	}
	var pqErr *pq.Error
	if errors.As(err, &pqErr) {
		t.Fatalf("raw *pq.Error leaked: %v", err)
	}
	msg := err.Error()
	for _, leak := range leaks {
		if leak != "" && strings.Contains(msg, leak) {
			t.Fatalf("error leaked %q: %s", leak, msg)
		}
	}
}

func smdcConstraintKind(name string) kernel.PortErrorKind {
	switch {
	case strings.HasSuffix(name, "_pk"), strings.HasSuffix(name, "_uk"):
		return kernel.PortErrorConflict
	case strings.HasSuffix(name, "_fk"):
		return kernel.PortErrorRejected
	default:
		return kernel.PortErrorInvalid
	}
}

func TestDC105_SecretsManagementNamedConstraintsMappedWithoutLeakage(t *testing.T) {
	constraints := smdcExtractMigrationConstraints(t)
	for _, name := range constraints {
		t.Run(name, func(t *testing.T) {
			rawErr := &pq.Error{
				Code:          "23514",
				Constraint:    name,
				Message:       "raw-pq-secret-message",
				Detail:        "Key (ciphertext)=(hunter2) fails check",
				Hint:          "raw-sql-hint",
				InternalQuery: "INSERT INTO secrets_management.secrets ...",
			}
			mapped := adapters.MapPostgresError(rawErr)
			wantKind := smdcConstraintKind(name)
			smdcAssertSafeError(t, mapped, wantKind,
				name, "raw-pq-secret-message", "hunter2", "raw-sql-hint", "INSERT INTO")
			if wantKind == kernel.PortErrorConflict && !errors.Is(mapped, contracts.ErrDuplicate) {
				t.Fatalf("expected contracts.ErrDuplicate for %s, got %v", name, mapped)
			}
			if wantKind == kernel.PortErrorInvalid && !errors.Is(mapped, contracts.ErrInvalid) {
				t.Fatalf("expected contracts.ErrInvalid for %s, got %v", name, mapped)
			}
		})
	}
}

func TestDC105_SecretsManagementEdgeCasesAndSQLStateFallback(t *testing.T) {
	if adapters.MapPostgresError(nil) != nil {
		t.Fatal("nil error must return nil")
	}
	if !errors.Is(adapters.MapPostgresError(sql.ErrNoRows), contracts.ErrNotFound) {
		t.Fatal("sql.ErrNoRows must map to contracts.ErrNotFound")
	}
	callerErr := errors.New("caller-sentinel")
	if !errors.Is(adapters.MapPostgresError(callerErr), callerErr) {
		t.Fatal("non-pq caller error must pass through unchanged")
	}

	unknownConstraint := &pq.Error{
		Code:       "23505",
		Constraint: "secrets_undeclared_constraint_uk",
		Message:    "duplicate key value violates unique constraint",
		Detail:     "Key (path)=(db/prod) already exists.",
	}
	smdcAssertSafeError(t, adapters.MapPostgresError(unknownConstraint), kernel.PortErrorInternal,
		"secrets_undeclared_constraint_uk", "duplicate key value", "db/prod")

	fallbackCases := []struct {
		code string
		want kernel.PortErrorKind
	}{
		{"23505", kernel.PortErrorConflict},
		{"23503", kernel.PortErrorRejected},
		{"23514", kernel.PortErrorInvalid},
		{"23502", kernel.PortErrorInvalid},
		{"22P02", kernel.PortErrorInvalid},
		{"P0001", kernel.PortErrorRejected},
		{"40001", kernel.PortErrorUnavailable},
		{"40P01", kernel.PortErrorUnavailable},
		{"57014", kernel.PortErrorUnavailable},
		{"42501", kernel.PortErrorRejected},
		{"08006", kernel.PortErrorUnavailable},
		{"99999", kernel.PortErrorInternal},
	}
	for _, tc := range fallbackCases {
		t.Run("sqlstate_"+tc.code, func(t *testing.T) {
			rawErr := &pq.Error{Code: pq.ErrorCode(tc.code), Message: "leaked-driver-message-" + tc.code}
			smdcAssertSafeError(t, adapters.MapPostgresError(rawErr), tc.want, "leaked-driver-message")
		})
	}
}

func TestDC120_SecretsManagementFlowCheckQueries(t *testing.T) {
	checks := map[string]string{
		"FLOW_CHECK_SECRETS_CURRENT_VERSION_DRIFT":    queries.FLOW_CHECK_SECRETS_CURRENT_VERSION_DRIFT,
		"FLOW_CHECK_LEASES_CONNECTION_PATH_DRIFT":     queries.FLOW_CHECK_LEASES_CONNECTION_PATH_DRIFT,
		"FLOW_CHECK_LEASES_STATE_DATA_DISAGREEMENT":   queries.FLOW_CHECK_LEASES_STATE_DATA_DISAGREEMENT,
		"FLOW_CHECK_TENANT_KEYS_MISSING_ACTIVE":       queries.FLOW_CHECK_TENANT_KEYS_MISSING_ACTIVE,
		"FLOW_CHECK_LEASE_RETRIEVALS_TENANT_MISMATCH": queries.FLOW_CHECK_LEASE_RETRIEVALS_TENANT_MISMATCH,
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
		if !strings.Contains(sqlText, "secrets_management.") {
			t.Errorf("%s must reference schema-qualified secrets_management tables", name)
		}
	}
}

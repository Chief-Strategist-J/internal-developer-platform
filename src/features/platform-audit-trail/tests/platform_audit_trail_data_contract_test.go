/*
ALGORITHM & ARCHITECTURE BLUEPRINT: PLATFORM AUDIT TRAIL DATA CONTRACT V2.0 TESTS (DC-105, AP-09)

 1. Role:
    - Verifies constraint-name-first pq.Error mapping against every named constraint in migrations without raw driver leakage.
 2. Invariants:
    - Runs completely without a live database.
    - Zero inline comments below this header.
*/
package tests

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/lib/pq"

	"internal-developer-platform/src/features/platform-audit-trail/internal/contracts"
	"internal-developer-platform/src/features/platform-audit-trail/internal/infrastructure/adapters"
	"internal-developer-platform/src/shared/kernel"
)

var (
	patdcCommentRe    = regexp.MustCompile(`(?m)--.*$`)
	patdcConstraintRe = regexp.MustCompile(`(?i)\bCONSTRAINT\s+([a-z0-9_]+)\s+(?:PRIMARY|UNIQUE|CHECK|FOREIGN|EXCLUDE)\b`)
	patdcIndexRe      = regexp.MustCompile(`(?i)\bCREATE\s+UNIQUE\s+INDEX(?:\s+IF\s+NOT\s+EXISTS)?\s+([a-z0-9_]+)`)
)

func patdcCollectFromFile(t *testing.T, path string, seen map[string]bool, out []string) []string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	cleaned := patdcCommentRe.ReplaceAllString(string(raw), "")
	for _, re := range []*regexp.Regexp{patdcConstraintRe, patdcIndexRe} {
		for _, m := range re.FindAllStringSubmatch(cleaned, -1) {
			if !seen[m[1]] {
				seen[m[1]] = true
				out = append(out, m[1])
			}
		}
	}
	return out
}

func patdcExtractMigrationConstraints(t *testing.T) []string {
	t.Helper()
	files, err := filepath.Glob("../database/migrations/*.up.sql")
	if err != nil {
		t.Fatalf("glob migrations: %v", err)
	}
	sort.Strings(files)
	seen := map[string]bool{}
	var out []string
	for _, f := range files {
		out = patdcCollectFromFile(t, f, seen, out)
	}
	if len(out) == 0 {
		t.Fatal("expected named constraints in platform-audit-trail migrations")
	}
	return out
}

func patdcAssertSafeError(t *testing.T, err error, wantKind kernel.PortErrorKind, leaks ...string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error of kind %s, got nil", wantKind)
	}
	port := contracts.ToPortError(err)
	if port.Kind != wantKind {
		t.Fatalf("PortError.Kind = %s, want %s (err=%v)", port.Kind, wantKind, err)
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

func patdcConstraintExpectation(name string) (kernel.PortErrorKind, error, pq.ErrorCode) {
	if strings.HasSuffix(name, "_pk") || strings.HasSuffix(name, "_uq") {
		return kernel.PortErrorConflict, contracts.ErrDuplicateEvent, "23514"
	}
	return kernel.PortErrorInvalid, contracts.ErrInvalidEvent, "23505"
}

func TestDC105_PlatformAuditTrailNamedConstraintsMappedWithoutLeakage(t *testing.T) {
	constraints := patdcExtractMigrationConstraints(t)
	for _, name := range constraints {
		t.Run(name, func(t *testing.T) {
			wantKind, wantSentinel, misleadingCode := patdcConstraintExpectation(name)
			rawErr := &pq.Error{
				Code:          misleadingCode,
				Constraint:    name,
				Message:       "raw-pq-secret-message",
				Detail:        "Key (tenant_id)=(t-secret) violates constraint",
				Hint:          "raw-sql-hint",
				InternalQuery: "INSERT INTO platform_audit_trail.audit_events ...",
			}
			mapped := adapters.MapPostgresError(rawErr)
			patdcAssertSafeError(t, mapped, wantKind,
				name, "raw-pq-secret-message", "t-secret", "raw-sql-hint", "INSERT INTO")
			if !errors.Is(mapped, wantSentinel) {
				t.Fatalf("expected %v for %s, got %v", wantSentinel, name, mapped)
			}
		})
	}
}

func TestDC105_PlatformAuditTrailEdgeCasesAndUnknownConstraint(t *testing.T) {
	if adapters.MapPostgresError(nil) != nil {
		t.Fatal("nil error must return nil")
	}
	if mapped := adapters.MapPostgresError(context.DeadlineExceeded); !errors.Is(mapped, context.DeadlineExceeded) {
		t.Fatalf("deadline must wrap DeadlineExceeded, got %v", mapped)
	}
	callerErr := errors.New("caller-sentinel")
	if !errors.Is(adapters.MapPostgresError(callerErr), callerErr) {
		t.Fatal("non-pq caller error must pass through unchanged")
	}
	for _, code := range []pq.ErrorCode{"23505", "23514", "22023"} {
		unknownConstraint := &pq.Error{
			Code:          code,
			Constraint:    "audit_undeclared_constraint_ck",
			Message:       "raw-pq-undeclared-message",
			Detail:        "Key (id)=(secret-id) failed",
			InternalQuery: "INSERT INTO platform_audit_trail.audit_outbox ...",
		}
		patdcAssertSafeError(t, adapters.MapPostgresError(unknownConstraint), kernel.PortErrorInternal,
			"audit_undeclared_constraint_ck", "raw-pq-undeclared-message", "secret-id", "INSERT INTO")
	}
}

func TestDC105_PlatformAuditTrailSQLStateFallbackWithoutLeakage(t *testing.T) {
	cases := []struct {
		code     string
		wantKind kernel.PortErrorKind
		sentinel error
	}{
		{"23505", kernel.PortErrorConflict, contracts.ErrDuplicateEvent},
		{"P0001", kernel.PortErrorRejected, contracts.ErrAppendOnly},
		{"23514", kernel.PortErrorInvalid, contracts.ErrInvalidEvent},
		{"23502", kernel.PortErrorInvalid, contracts.ErrInvalidEvent},
		{"23503", kernel.PortErrorInvalid, contracts.ErrInvalidEvent},
		{"22001", kernel.PortErrorInvalid, contracts.ErrInvalidEvent},
		{"22023", kernel.PortErrorInvalid, contracts.ErrInvalidEvent},
		{"42501", kernel.PortErrorRejected, nil},
		{"08006", kernel.PortErrorUnavailable, nil},
		{"40001", kernel.PortErrorUnavailable, nil},
		{"53300", kernel.PortErrorUnavailable, nil},
		{"55P03", kernel.PortErrorUnavailable, nil},
		{"57014", kernel.PortErrorUnavailable, nil},
		{"42601", kernel.PortErrorInternal, nil},
		{"99999", kernel.PortErrorInternal, nil},
	}
	for _, tc := range cases {
		t.Run("sqlstate_"+tc.code, func(t *testing.T) {
			rawErr := &pq.Error{Code: pq.ErrorCode(tc.code), Message: "leaked-driver-message-" + tc.code, InternalQuery: "SELECT * FROM platform_audit_trail.audit_events"}
			mapped := adapters.MapPostgresError(rawErr)
			patdcAssertSafeError(t, mapped, tc.wantKind, "leaked-driver-message", "SELECT * FROM")
			if tc.sentinel != nil && !errors.Is(mapped, tc.sentinel) {
				t.Fatalf("expected %v for %s, got %v", tc.sentinel, tc.code, mapped)
			}
		})
	}
}

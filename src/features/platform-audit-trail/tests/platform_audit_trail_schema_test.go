package tests

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"internal-developer-platform/src/features/platform-audit-trail/internal/contracts"
	"internal-developer-platform/src/infra/db/queries"
	"internal-developer-platform/src/shared/kernel"
)

func patValidEvent(t *testing.T, tenant string) contracts.AuditEvent {
	t.Helper()
	id, err := contracts.DefaultIDGenerator{}.NewID()
	if err != nil {
		t.Fatal(err)
	}
	ev := contracts.AuditEvent{
		ID: id, Source: "role-based-access-control", Type: "role-based-access-control.audit.deleted.v1",
		Time: time.Date(2026, 12, 12, 10, 0, 0, 123456789, time.FixedZone("x", 3600)), TenantID: tenant, Tier: contracts.Tier0,
	}
	ev.Data.Actor.SubjectID = "user-1"
	ev.Data.Action.Verb = "Delete"
	ev.Data.Target = contracts.TargetResource{Type: "cluster", ResourceID: "c-1"}
	ev.Data.Outcome.Status = contracts.OutcomeSuccess
	return ev
}

func TestDC10_NormalizeAndValidateAcceptsAndNormalizes(t *testing.T) {
	got, err := contracts.NormalizeAndValidate(patValidEvent(t, " t1 "), contracts.DefaultMaxPayloadBytes)
	if err != nil {
		t.Fatal(err)
	}
	if got.TenantID != "t1" || got.Data.Action.Verb != "delete" || got.Time.Location() != time.UTC || got.Time.Nanosecond() != 123456789 {
		t.Fatalf("not normalized: %+v", got)
	}
}

func TestDC10_NormalizeAndValidateRejects(t *testing.T) {
	mutators := map[string]func(*contracts.AuditEvent){
		"non-uuidv7":     func(e *contracts.AuditEvent) { e.ID = "00000000-0000-4000-8000-000000000000" },
		"missing tenant": func(e *contracts.AuditEvent) { e.TenantID = "" },
		"bad type":       func(e *contracts.AuditEvent) { e.Type = "nope" },
		"bad outcome":    func(e *contracts.AuditEvent) { e.Data.Outcome.Status = "weird" },
		"zero time":      func(e *contracts.AuditEvent) { e.Time = time.Time{} },
		"bad tier":       func(e *contracts.AuditEvent) { e.Tier = 7 },
	}
	for name, mutate := range mutators {
		ev := patValidEvent(t, "t1")
		mutate(&ev)
		if _, err := contracts.NormalizeAndValidate(ev, contracts.DefaultMaxPayloadBytes); !errors.Is(err, contracts.ErrInvalidEvent) {
			t.Errorf("%s: expected ErrInvalidEvent, got %v", name, err)
		}
	}
	if _, err := contracts.NormalizeAndValidate(patValidEvent(t, "t1"), 8); !errors.Is(err, contracts.ErrInvalidEvent) {
		t.Errorf("payload bound not enforced: %v", err)
	}
}

func TestDC100_UnknownFieldsRejected(t *testing.T) {
	if _, err := contracts.ParseAuditData([]byte(`{"actor":{"subject_id":"a"},"bogus":1}`)); !errors.Is(err, contracts.ErrInvalidEvent) {
		t.Fatalf("unknown field accepted: %v", err)
	}
}

func TestDM51_RowRoundTripAndErrorWireForms(t *testing.T) {
	ev, err := contracts.NormalizeAndValidate(patValidEvent(t, "t1"), contracts.DefaultMaxPayloadBytes)
	if err != nil {
		t.Fatal(err)
	}
	row, err := contracts.ToRow(ev)
	if err != nil {
		t.Fatal(err)
	}
	back, err := contracts.FromRow(row)
	if err != nil || !reflect.DeepEqual(back, ev) {
		t.Fatalf("round trip mismatch: %v %+v vs %+v", err, back, ev)
	}
	for _, e := range []error{contracts.ErrInvalidEvent, contracts.ErrAppendOnly, contracts.ErrDuplicateEvent, contracts.ErrTxRequired} {
		if code := contracts.ErrorCode(e); code == "" || code == "AUDIT_INTERNAL" {
			t.Errorf("%v has no wire code", e)
		}
	}
}

func TestDM50_DomainErrorsCarryPortErrorKind(t *testing.T) {
	want := map[error]kernel.PortErrorKind{
		contracts.ErrInvalidEvent:   kernel.PortErrorInvalid,
		contracts.ErrAppendOnly:     kernel.PortErrorRejected,
		contracts.ErrDuplicateEvent: kernel.PortErrorConflict,
		contracts.ErrTxRequired:     kernel.PortErrorRejected,
	}
	for domainErr, kind := range want {
		if got := contracts.ToPortError(domainErr); got.Kind != kind || !errors.Is(got, domainErr) {
			t.Errorf("%v: kind %s, want %s", domainErr, got.Kind, kind)
		}
	}
	if got := contracts.ToPortError(errors.New("driver")); got.Kind != kernel.PortErrorInternal {
		t.Errorf("unknown error must map to internal, got %s", got.Kind)
	}
}

var patCheckLine = regexp.MustCompile(`(^|[^H] )CHECK \(`)
var patNamedCheck = regexp.MustCompile(`CONSTRAINT audit_\w+_ck CHECK \(`)

func TestDC140_EveryCheckConstraintIsNamedInMigrations(t *testing.T) {
	files, _ := filepath.Glob("../database/migrations/*.up.sql")
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range strings.Split(string(raw), "\n") {
			if patCheckLine.MatchString(line) && !patNamedCheck.MatchString(line) {
				t.Errorf("DC-50/DC-140: unnamed CHECK in %s: %s", f, strings.TrimSpace(line))
			}
		}
	}
}

func TestDC141_TenantGUCIsTransactionLocal(t *testing.T) {
	if !strings.Contains(queries.SetCurrentTenantSessionSQL, "set_config") || !strings.HasSuffix(strings.TrimSpace(queries.SetCurrentTenantSessionSQL), "true)") {
		t.Fatalf("tenant GUC must be set transaction-locally: %s", queries.SetCurrentTenantSessionSQL)
	}
}

/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INCIDENT MANAGEMENT HANDOFF POSTGRES TESTS (BR-INC-01..04, BR-CC-01, BR-CC-02)

 1. Role:
    - Drives the handoff handlers against real PostgreSQL with RLS: snapshot, read-back, confirmation and acceptance edges.
 2. Invariants:
    - Zero inline comments below this header.
*/
package tests

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"internal-developer-platform/src/app/apptest"
	restv1 "internal-developer-platform/src/features/incident-management/internal/api/rest/v1"
	"internal-developer-platform/src/features/incident-management/internal/contracts"
	"internal-developer-platform/src/features/incident-management/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/incident-management/internal/service"
	"internal-developer-platform/src/shared/constants"
)

const (
	imtSender    = "handoff-sender"
	imtRecipient = "handoff-recipient"
)

type imtHandoff struct {
	HandoffID string `json:"handoffId"`
	State     string `json:"state"`
	Version   int    `json:"version"`
	Notes     []struct {
		Position        int    `json:"position"`
		IncidentID      string `json:"incidentId"`
		StateAtSnapshot string `json:"stateAtSnapshot"`
		CurrentState    string `json:"currentState"`
	} `json:"notes"`
}

type imtCall struct {
	tenant, user, path, body string
	version                  int
}

type imtHandoffEnv struct {
	t      *testing.T
	db     *sql.DB
	repo   *adapters.PostgresAdapter
	mux    http.Handler
	tenant string
}

func newHandoffEnv(t *testing.T) imtHandoffEnv {
	t.Helper()
	db := imtOpenDB(t)
	repo := adapters.NewPostgresAdapter(db)
	cfg := contracts.Config{}.WithDefaults()
	h := restv1.NewIncidentHandler(service.NewIncidentService(service.Deps{
		Repo: repo, Pager: adapters.NewHTTPPager(cfg, nil), Runtime: contracts.DefaultRuntime(), Config: cfg,
	}), cfg)
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+restv1.RouteHandoffs, h.HandleHandoffCreate)
	mux.HandleFunc("GET "+restv1.RouteHandoffByID, h.HandleHandoffGet)
	mux.HandleFunc(restv1.RouteHandoffReadBack, h.HandleHandoffReadBack)
	mux.HandleFunc(restv1.RouteHandoffConfirm, h.HandleHandoffConfirm)
	mux.HandleFunc(restv1.RouteHandoffAccept, h.HandleHandoffAccept)
	return imtHandoffEnv{t: t, db: db, repo: repo, mux: apptest.As(mux), tenant: imtUniqueTenant()}
}

func (e imtHandoffEnv) send(c imtCall) *httptest.ResponseRecorder {
	method := http.MethodPost
	if c.body == "" {
		method = http.MethodGet
	}
	req := httptest.NewRequest(method, c.path, strings.NewReader(c.body))
	req.Header.Set(constants.HeaderXTenantID, c.tenant)
	req.Header.Set(apptest.HeaderPrincipal, c.user)
	req.Header.Set("Content-Type", "application/json")
	if c.version > 0 {
		req.Header.Set("If-Match", `"`+strconv.Itoa(c.version)+`"`)
	}
	rec := httptest.NewRecorder()
	e.mux.ServeHTTP(rec, req)
	return rec
}

func (e imtHandoffEnv) ok(c imtCall, status int) imtHandoff {
	e.t.Helper()
	rec := e.send(c)
	if rec.Code != status {
		e.t.Fatalf("%s: want %d, got %d: %s", c.path, status, rec.Code, rec.Body.String())
	}
	var env struct {
		Data imtHandoff `json:"data"`
	}
	imtMust(e.t, json.Unmarshal(rec.Body.Bytes(), &env))
	return env.Data
}

func (e imtHandoffEnv) refused(c imtCall, status int) {
	e.t.Helper()
	if rec := e.send(c); rec.Code != status {
		e.t.Fatalf("%s as %s: want %d, got %d: %s", c.path, c.user, status, rec.Code, rec.Body.String())
	}
}

func (e imtHandoffEnv) create(notes string) imtHandoff {
	e.t.Helper()
	return e.ok(imtCall{tenant: e.tenant, user: imtSender, path: restv1.RouteHandoffs,
		body: `{"toUserId":"` + imtRecipient + `","notes":` + notes + `}`}, http.StatusCreated)
}

func (e imtHandoffEnv) act(route string, h imtHandoff, extra string) imtCall {
	return imtCall{tenant: e.tenant, user: imtRecipient, path: route, version: h.Version,
		body: `{"handoffId":"` + h.HandoffID + `"` + extra + `}`}
}

func (e imtHandoffEnv) accepted(id string) int {
	e.t.Helper()
	var n int
	imtMust(e.t, e.db.QueryRow(`SELECT count(*) FROM incident_management.outbox WHERE tenant_id = $1 AND aggregate_id = $2 AND event_type = $3`,
		e.tenant, id, contracts.EventHandoffAccepted).Scan(&n))
	return n
}

func TestHandoff_ReadBackConfirmThenAccept(t *testing.T) {
	e := newHandoffEnv(t)
	now := time.Now().UTC().Truncate(time.Millisecond)
	inc := contracts.Incident{ID: "inc-" + e.tenant, TenantID: e.tenant, Fingerprint: "fp", Service: "s", Title: "t",
		Severity: contracts.Sev3, State: contracts.StateDeclared, Version: 1, OpenedAt: now, LastAlertAt: now}
	seedAppIncident(t, e.repo, e.tenant, inc)
	h := e.create(`[{"text":"check sensor","needsConfirmation":true,"dueAt":"2027-01-02T08:00:00Z"}]`)
	if len(h.Notes) != 2 || h.Notes[0].IncidentID != inc.ID {
		t.Fatalf("snapshot: %+v", h.Notes)
	}
	inc.State, inc.Version, inc.ResolvedAt = contracts.StateResolved, 2, &now
	imtMust(t, e.repo.RunTenant(t.Context(), e.tenant, func(ctx context.Context) error { return e.repo.UpdateIncident(ctx, inc) }))
	got := e.ok(imtCall{tenant: e.tenant, user: imtSender, path: restv1.RouteHandoffs + "/" + h.HandoffID}, http.StatusOK)
	if got.Notes[0].StateAtSnapshot != contracts.StateDeclared || got.Notes[0].CurrentState != contracts.StateResolved {
		t.Fatalf("snapshot must keep its state and show the current one: %+v", got.Notes[0])
	}
	e.refused(e.act(restv1.RouteHandoffAccept, h, ""), http.StatusUnprocessableEntity)
	stale := h
	h = e.ok(e.act(restv1.RouteHandoffReadBack, h, `,"position":1`), http.StatusOK)
	e.refused(e.act(restv1.RouteHandoffReadBack, stale, `,"position":2`), http.StatusPreconditionFailed)
	h = e.ok(e.act(restv1.RouteHandoffReadBack, h, `,"position":2`), http.StatusOK)
	e.refused(e.act(restv1.RouteHandoffAccept, h, ""), http.StatusUnprocessableEntity)
	e.refused(e.act(restv1.RouteHandoffConfirm, h, `,"position":1,"ownerUserId":"o"`), http.StatusUnprocessableEntity)
	h = e.ok(e.act(restv1.RouteHandoffConfirm, h, `,"position":2,"ownerUserId":"o"`), http.StatusOK)
	done := e.ok(e.act(restv1.RouteHandoffAccept, h, ""), http.StatusOK)
	e.refused(e.act(restv1.RouteHandoffAccept, h, ""), http.StatusPreconditionFailed)
	e.refused(e.act(restv1.RouteHandoffAccept, done, ""), http.StatusConflict)
	if done.State != contracts.HandoffAccepted || e.accepted(h.HandoffID) != 1 {
		t.Fatalf("want one accepted event and state accepted, got %s", done.State)
	}
}

func TestHandoff_RefusedCallers(t *testing.T) {
	e := newHandoffEnv(t)
	e.refused(imtCall{tenant: e.tenant, user: imtSender, path: restv1.RouteHandoffs, body: `{"toUserId":"` + imtSender + `","notes":[]}`}, http.StatusUnprocessableEntity)
	h := e.create(`[]`)
	for _, user := range []string{imtSender, "someone-else"} {
		call := e.act(restv1.RouteHandoffAccept, h, "")
		call.user = user
		e.refused(call, http.StatusForbidden)
	}
	unversioned := e.act(restv1.RouteHandoffAccept, h, "")
	unversioned.version = 0
	e.refused(unversioned, http.StatusPreconditionRequired)
	foreign := e.act(restv1.RouteHandoffAccept, h, "")
	foreign.tenant = e.tenant + "-other"
	e.refused(foreign, http.StatusNotFound)
	e.refused(imtCall{tenant: foreign.tenant, user: imtRecipient, path: restv1.RouteHandoffs + "/" + h.HandoffID}, http.StatusNotFound)
	if e.ok(e.act(restv1.RouteHandoffAccept, h, ""), http.StatusOK).State != contracts.HandoffAccepted {
		t.Fatal("a handoff with no notes must be acceptable by its recipient")
	}
}

func TestHandoff_ConcurrentAcceptHappensOnce(t *testing.T) {
	e := newHandoffEnv(t)
	h := e.create(`[]`)
	codes := make([]int, 2)
	var wg sync.WaitGroup
	for i := range codes {
		wg.Go(func() { codes[i] = e.send(e.act(restv1.RouteHandoffAccept, h, "")).Code })
	}
	wg.Wait()
	if codes[0]+codes[1] != http.StatusOK+http.StatusPreconditionFailed || e.accepted(h.HandoffID) != 1 {
		t.Fatalf("want one 200 and one 412, got %v", codes)
	}
}

func TestBRINC05_NothingIsDueUntilTheTenantSetsAGracePeriod(t *testing.T) {
	e := newHandoffEnv(t)
	cfg := contracts.Config{PagerTargets: e.tenant + ":lead:" + contracts.ProviderPagerDuty + ":unused"}.WithDefaults()
	svc := service.NewIncidentService(service.Deps{Repo: e.repo, Pager: adapters.NewHTTPPager(cfg, nil), Runtime: contracts.DefaultRuntime(), Config: cfg})
	h := e.create(`[]`)
	due := func(at time.Time) (found bool) {
		imtMust(t, e.repo.RunWorker(t.Context(), func(ctx context.Context) error {
			all, err := e.repo.DueHandoffs(ctx, at, 1<<30)
			for _, d := range all {
				found = found || d.HandoffID == h.HandoffID
			}
			return err
		}))
		return found
	}
	later := time.Now().Add(2 * time.Minute)
	if due(later) {
		t.Fatal("due without a tenant setting")
	}
	next := contracts.HandoffSettings{TenantID: e.tenant, GraceMinutes: 1, NotifyTarget: "nobody"}
	if _, err := svc.SaveHandoffSettings(t.Context(), imtSender, next); !errors.Is(err, contracts.ErrHandoffUnknownTarget) {
		t.Fatalf("unknown target: %v", err)
	}
	next.NotifyTarget = "lead"
	if _, err := svc.SaveHandoffSettings(t.Context(), imtSender, next); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SaveHandoffSettings(t.Context(), imtSender, next); !errors.Is(err, contracts.ErrHandoffSettingsStale) {
		t.Fatalf("stale save: %v", err)
	}
	if due(time.Now()) || !due(later) {
		t.Fatal("due only after the grace period")
	}
	e.ok(e.act(restv1.RouteHandoffAccept, h, ""), http.StatusOK)
	if due(later) {
		t.Fatal("an accepted handoff must not escalate")
	}
}

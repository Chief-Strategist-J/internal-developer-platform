/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INCIDENT MANAGEMENT LEASE BOUNDS TESTS (M-157, M-158, I-150)

 1. Role:
    - Startup inequalities, tick overrun without double paging, and fencing of a worker that lost its lease.
 2. Invariants:
    - Clock, ids and pager are fakes; no sleeps (TS-07). Zero inline comments below this header.
*/
package tests

import (
	"context"

	"encoding/json"
	"strings"
	"testing"
	"time"

	"internal-developer-platform/src/features/incident-management/internal/contracts"

	"internal-developer-platform/src/features/incident-management/internal/service"
)

func imtOpen(t *testing.T, svc *service.IncidentService, tenant string, services ...string) {
	t.Helper()
	for _, name := range services {
		raw, err := json.Marshal(contracts.Webhook{Version: contracts.WebhookVersion, Alerts: []contracts.Alert{{
			Status: contracts.AlertFiring, Fingerprint: name,
			Labels: map[string]string{"alertname": name, "service": name, "cluster": "c1", "environment": "prod", "severity": "high"},
		}}})
		imtMust(t, err)
		imtMust(t, svc.Receive(context.Background(), tenant, raw))
	}
	imtMust(t, svc.ProcessInbox(context.Background()))
}

func TestM158_LeaseShorterThanOneIncidentIsRefusedAtStartup(t *testing.T) {
	cfg := contracts.Config{}.WithDefaults()
	budget := cfg.ItemBudget()
	if want := time.Duration(cfg.MaxTierTargets()) * cfg.PagerTimeout; budget != want || budget == 0 {
		t.Fatalf("budget %s must be targets x pager timeout", budget)
	}
	short := cfg
	short.PageLease = budget - time.Nanosecond
	if err := short.Validate(); err == nil || !strings.Contains(err.Error(), "page_lease") {
		t.Fatalf("a lease shorter than one incident must fail fast, got %v", err)
	}
	exact := cfg
	exact.PageLease = budget
	if err := exact.Validate(); err != nil {
		t.Fatalf("a lease equal to one incident is valid: %v", err)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("defaults must be valid: %v", err)
	}
}

func TestM157_ShutdownShorterThanOneIncidentIsRefusedAtStartup(t *testing.T) {
	cfg := contracts.Config{}.WithDefaults()
	cfg.ShutdownDeadline = cfg.ItemBudget() - time.Nanosecond
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "shutdown") {
		t.Fatalf("got %v", err)
	}
	cfg.ShutdownDeadline = cfg.ItemBudget()
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
}

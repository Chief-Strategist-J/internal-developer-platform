/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INCIDENT MANAGEMENT RULE, MACHINE AND SCHEMA TESTS (DM-91, DC-100, P0-01)

 1. Role:
    - Pure decisions and the Alertmanager anti-corruption layer.
 2. Invariants:
    - No database, network, clock or random source (TS-04). Zero inline comments below this header.
*/
package tests

import (
	"errors"
	"testing"

	"internal-developer-platform/src/features/incident-management/internal/contracts"
	"internal-developer-platform/src/features/incident-management/internal/domain/machines"
	"internal-developer-platform/src/features/incident-management/internal/domain/rules"
)

func imtAlert(labels map[string]string) contracts.Alert {
	return contracts.Alert{Status: contracts.AlertFiring, Labels: labels}
}

func TestP001_FingerprintIsServiceClusterEnvironment(t *testing.T) {
	groups := rules.GroupAlerts([]contracts.Alert{
		imtAlert(map[string]string{"alertname": "IOPS", "service": "Checkout", "cluster": "c1", "environment": "prod", "severity": "warning"}),
		imtAlert(map[string]string{"alertname": "Latency", "service": "checkout ", "cluster": "c1", "environment": "prod", "severity": "critical"}),
		imtAlert(map[string]string{"alertname": "Latency", "service": "checkout", "cluster": "c2", "environment": "prod"}),
	}, contracts.DefaultSeverities())
	if len(groups) != 2 {
		t.Fatalf("expected 2 groups, got %d", len(groups))
	}
	for _, g := range groups {
		if g.Cluster == "c1" && (g.Severity != contracts.Sev1 || len(g.Alerts) != 2) {
			t.Errorf("group did not keep the worst severity: %+v", g)
		}
		if g.Cluster == "c2" && g.Severity != contracts.Sev2 {
			t.Errorf("missing severity must page as sev2, got %s", g.Severity)
		}
	}
}

func TestDM91_EveryStateAndCommandCell(t *testing.T) {
	want := map[[2]string]string{
		{contracts.StateDeclared, contracts.CommandPage}:        contracts.StatePaged,
		{contracts.StateDeclared, contracts.CommandAcknowledge}: contracts.StateAcknowledged,
		{contracts.StateDeclared, contracts.CommandResolve}:     contracts.StateResolved,
		{contracts.StatePaged, contracts.CommandPage}:           contracts.StatePaged,
		{contracts.StatePaged, contracts.CommandAcknowledge}:    contracts.StateAcknowledged,
		{contracts.StatePaged, contracts.CommandResolve}:        contracts.StateResolved,
		{contracts.StateAcknowledged, contracts.CommandResolve}: contracts.StateResolved,
	}
	states := []string{contracts.StateDeclared, contracts.StatePaged, contracts.StateAcknowledged, contracts.StateResolved}
	for _, state := range states {
		for _, command := range []string{contracts.CommandPage, contracts.CommandAcknowledge, contracts.CommandResolve} {
			got, err := machines.Transition(state, command)
			to, allowed := want[[2]string{state, command}]
			if allowed && (err != nil || got != to) {
				t.Errorf("%s/%s: got %s %v", state, command, got, err)
			}
			if !allowed && !errors.Is(err, contracts.ErrTransition) {
				t.Errorf("%s/%s must be refused", state, command)
			}
		}
	}
}

func FuzzDC100_DecodeWebhookNeverPanics(f *testing.F) {
	f.Add([]byte(`{"version":"4","alerts":[{"status":"firing","labels":{"service":"a"}}]}`))
	f.Add([]byte(`{"version":"4","alerts":null}`))
	f.Fuzz(func(t *testing.T, body []byte) {
		hook, err := contracts.DecodeWebhook(body, contracts.Config{}.WithDefaults())
		if err == nil && len(hook.Alerts) == 0 {
			t.Error("accepted a webhook without alerts")
		}
	})
}

func TestDC100_RejectsInvalidWebhooks(t *testing.T) {
	cfg := contracts.Config{}.WithDefaults()
	for _, body := range []string{
		``, `[]`, `{"version":"3","alerts":[{"status":"firing","labels":{"service":"a"}}]}`,
		`{"version":"4","alerts":[{"status":"other","labels":{"service":"a"}}]}`,
		`{"version":"4","alerts":[{"status":"firing","labels":{"cluster":"a"}}]}`,
		`{"version":"4","alerts":[{"status":"firing","labels":{"service":"a\u0000"}}]}`,
	} {
		if _, err := contracts.DecodeWebhook([]byte(body), cfg); !errors.Is(err, contracts.ErrInvalid) {
			t.Errorf("accepted %q: %v", body, err)
		}
	}
}

func TestI51_ConfigParsingDropsWeakOrMalformedEntries(t *testing.T) {
	tokens := contracts.ParseWebhookTokens("tenant-a:short, :"+imtToken+",tenant-a:"+imtToken, len(imtToken))
	if len(tokens) != 1 {
		t.Errorf("expected only the valid token, got %d", len(tokens))
	}
	if shared := contracts.ParseWebhookTokens("tenant-a:"+imtToken+",tenant-b:"+imtToken, len(imtToken)); len(shared) != 0 {
		t.Errorf("a credential shared by two tenants must authenticate neither, got %d", len(shared))
	}
	targets := contracts.ParsePagerTargets("tenant-a:primary:email:k,tenant-a:primary:pagerduty:,tenant-a:primary:opsgenie:k")
	if len(targets) != 1 {
		t.Errorf("expected one target, got %d", len(targets))
	}
}

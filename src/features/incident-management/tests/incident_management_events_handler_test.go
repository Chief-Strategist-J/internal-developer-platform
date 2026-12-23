/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INCIDENT MANAGEMENT DELIVERY AND ESCALATION TESTS (P0-01, P0-02, I-52)

 1. Role:
    - Dedup, duplicate and out-of-order delivery, escalation tiers, retries, acknowledge and resolve on the Postgres adapter.
 2. Invariants:
    - Clock, ids and pager are fakes; no sleeps (TS-07). Zero inline comments below this header.
*/
package tests

import (
	"database/sql"
	"encoding/json"

	"strconv"
	"testing"
	"time"

	"internal-developer-platform/src/features/incident-management/internal/contracts"
)

const imtToken = "0123456789abcdef0123456789abcdef"

type imtClock struct{ now time.Time }

func (c *imtClock) Now() time.Time { return c.now }

type imtIDs struct{ n int }

func (i *imtIDs) NewID() (string, error) {
	i.n++
	return "id-" + strconv.Itoa(1000+i.n), nil
}

func imtUniqueTenant() string { return "t-" + strconv.FormatInt(time.Now().UnixNano(), 36) }

func imtTimeline(t *testing.T, db *sql.DB, tenant, incidentID, kind string) int {
	t.Helper()
	var n int
	imtMust(t, db.QueryRow("SELECT count(*) FROM incident_management.incident_timeline WHERE tenant_id = $1 AND incident_id = $2 AND kind = $3", tenant, incidentID, kind).Scan(&n))
	return n
}

func imtMust(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func imtBody(t *testing.T, status, alertname, severity string) []byte {
	t.Helper()
	raw, err := json.Marshal(contracts.Webhook{Version: contracts.WebhookVersion, Alerts: []contracts.Alert{{
		Status: status, Fingerprint: alertname,
		Labels: map[string]string{"alertname": alertname, "service": "checkout", "cluster": "c1", "environment": "prod", "severity": severity},
	}}})
	imtMust(t, err)
	return raw
}

func imtCommand(inc contracts.Incident) contracts.Command {
	return contracts.Command{TenantID: inc.TenantID, Actor: "user-1", IncidentID: inc.ID, ExpectedVersion: inc.Version}
}

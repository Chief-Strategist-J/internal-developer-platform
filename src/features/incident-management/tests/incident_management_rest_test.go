/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INCIDENT MANAGEMENT HTTP AND PAGER TESTS (AP-95, I-51)

 1. Role:
    - Webhook status codes, fail-closed operator routes and the outbound provider request shape.
 2. Invariants:
    - No network: handlers use a recorder, the pager uses a fake transport (TS-30). Zero inline comments below this header.
*/
package tests

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	restv1 "internal-developer-platform/src/features/incident-management/internal/api/rest/v1"
	"internal-developer-platform/src/features/incident-management/internal/contracts"
	"internal-developer-platform/src/features/incident-management/internal/infrastructure/adapters"
	"internal-developer-platform/src/shared/constants"
)

func imtMux(t *testing.T) *http.ServeMux {
	cfg := contracts.Config{MaxWebhookBytes: 4096}.WithDefaults()
	mux := http.NewServeMux()
	restv1.NewIncidentRouter(restv1.NewIncidentHandler(imtNewFixture(t).svc, cfg), nil, nil).RegisterRoutes(mux)
	return mux
}

func TestAP95_WebhookStatusCodes(t *testing.T) {
	mux := imtMux(t)
	good := string(imtBody(t, contracts.AlertFiring, "IOPS", "critical"))
	cases := []struct {
		method, auth, body string
		want               int
	}{
		{http.MethodPost, "Bearer " + imtToken, good, http.StatusAccepted},
		{http.MethodPost, "", good, http.StatusUnauthorized},
		{http.MethodPost, imtToken, good, http.StatusUnauthorized},
		{http.MethodPost, "Bearer wrong", good, http.StatusUnauthorized},
		{http.MethodPost, "Bearer " + imtToken, "{", http.StatusBadRequest},
		{http.MethodPost, "Bearer " + imtToken, strings.Repeat("a", 5000), http.StatusRequestEntityTooLarge},
		{http.MethodGet, "Bearer " + imtToken, "", http.StatusMethodNotAllowed},
	}
	for _, c := range cases {
		req := httptest.NewRequest(c.method, constants.EndpointAlertmanagerWebhook, strings.NewReader(c.body))
		req.Header.Set("Authorization", c.auth)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != c.want {
			t.Errorf("%s %q: got %d want %d", c.method, c.auth, rec.Code, c.want)
		}
	}
}

func TestAP95_OperatorRoutesFailClosedWithoutRBAC(t *testing.T) {
	rec := httptest.NewRecorder()
	imtMux(t).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, constants.EndpointIncidents, nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("got %d", rec.Code)
	}
}

type imtTransport struct {
	status int
	seen   *http.Request
	body   string
}

func (tr *imtTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	raw, err := io.ReadAll(r.Body)
	tr.seen, tr.body = r, string(raw)
	return &http.Response{StatusCode: tr.status, Body: http.NoBody, Header: http.Header{}}, err
}

func TestI05_PagerRequestsCarryTheDedupKey(t *testing.T) {
	tr := &imtTransport{status: http.StatusAccepted}
	pager := adapters.NewHTTPPager(contracts.Config{}.WithDefaults(), tr)
	page := contracts.Page{DedupKey: "dk-1", Severity: contracts.Sev1, Summary: "s"}
	imtMust(t, pager.Page(context.Background(), contracts.Target{Provider: contracts.ProviderPagerDuty, Key: "rk"}, page))
	if !strings.Contains(tr.body, `"dedup_key":"dk-1"`) || !strings.Contains(tr.body, `"routing_key":"rk"`) {
		t.Errorf("pagerduty body: %s", tr.body)
	}
	imtMust(t, pager.Page(context.Background(), contracts.Target{Provider: contracts.ProviderOpsgenie, Key: "gk"}, page))
	if tr.seen.Header.Get("Authorization") != "GenieKey gk" || !strings.Contains(tr.body, `"alias":"dk-1"`) {
		t.Errorf("opsgenie request: %s", tr.body)
	}
	tr.status = http.StatusTooManyRequests
	err := pager.Page(context.Background(), contracts.Target{Provider: contracts.ProviderPagerDuty, Key: "rk"}, page)
	if !errors.Is(err, contracts.ErrPagerFailed) || strings.Contains(err.Error(), "rk") {
		t.Errorf("unexpected error: %v", err)
	}
}

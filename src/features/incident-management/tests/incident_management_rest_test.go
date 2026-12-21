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
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	restv1 "internal-developer-platform/src/features/incident-management/internal/api/rest/v1"
	"internal-developer-platform/src/features/incident-management/internal/contracts"
	"internal-developer-platform/src/features/incident-management/internal/infrastructure/adapters"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/constants"
	sharedErrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/kernel"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

func imtMux(t *testing.T) *http.ServeMux {
	cfg := contracts.Config{MaxWebhookBytes: 4096}.WithDefaults()
	mux := http.NewServeMux()
	restv1.NewIncidentRouter(restv1.NewIncidentHandler(imtNewFixture(t).svc, cfg), nil, nil).RegisterRoutes(mux)
	return mux
}

func imtWebhookSig(body, secret string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(body))
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

func TestAP95_WebhookStatusCodes(t *testing.T) {
	mux := imtMux(t)
	good := string(imtBody(t, contracts.AlertFiring, "IOPS", "critical"))
	validTS := strconv.FormatInt(time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC).Unix(), 10)
	staleTS := strconv.FormatInt(time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC).Unix(), 10)
	cases := []struct {
		method, auth, body, sig, ts string
		want                        int
	}{
		{http.MethodPost, "Bearer " + imtToken, good, imtWebhookSig(good, imtToken), validTS, http.StatusAccepted},
		{http.MethodPost, "", good, imtWebhookSig(good, imtToken), validTS, http.StatusUnauthorized},
		{http.MethodPost, imtToken, good, imtWebhookSig(good, imtToken), validTS, http.StatusUnauthorized},
		{http.MethodPost, "Bearer wrong", good, imtWebhookSig(good, imtToken), validTS, http.StatusUnauthorized},
		{http.MethodPost, "Bearer " + imtToken, good, "", validTS, http.StatusUnauthorized},
		{http.MethodPost, "Bearer " + imtToken, good, "sha256=deadbeef", validTS, http.StatusUnauthorized},
		{http.MethodPost, "Bearer " + imtToken, good, imtWebhookSig(good, imtToken), "", http.StatusUnauthorized},
		{http.MethodPost, "Bearer " + imtToken, good, imtWebhookSig(good, imtToken), staleTS, http.StatusUnauthorized},
		{http.MethodPost, "Bearer " + imtToken, "{", "sha256=deadbeef", validTS, http.StatusUnauthorized},
		{http.MethodPost, "Bearer " + imtToken, "{", imtWebhookSig("{", imtToken), validTS, http.StatusBadRequest},
		{http.MethodPost, "Bearer " + imtToken, strings.Repeat("a", 5000), "", validTS, http.StatusRequestEntityTooLarge},
		{http.MethodGet, "Bearer " + imtToken, "", "", "", http.StatusMethodNotAllowed},
	}
	for _, c := range cases {
		req := httptest.NewRequest(c.method, constants.EndpointAlertmanagerWebhook, strings.NewReader(c.body))
		req.Header.Set("Authorization", c.auth)
		if c.sig != "" {
			req.Header.Set("X-Hub-Signature-256", c.sig)
		}
		if c.ts != "" {
			req.Header.Set("X-Webhook-Timestamp", c.ts)
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != c.want {
			t.Errorf("%s %q (sig=%q ts=%q): got %d want %d", c.method, c.auth, c.sig, c.ts, rec.Code, c.want)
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
	var port *kernel.PortError
	if !errors.As(err, &port) || port.Kind != kernel.PortErrorThrottled || strings.Contains(err.Error(), "rk") {
		t.Errorf("unexpected error: %v", err)
	}
}

type imtStubPort struct {
	listErr error
	ackErr  error
}

func (s *imtStubPort) Authenticate(string) (string, error) { return "t-1", nil }
func (s *imtStubPort) AuthenticateWebhook(contracts.WebhookAuthInput) (string, error) {
	return "t-1", nil
}
func (s *imtStubPort) Receive(context.Context, string, []byte) error { return nil }
func (s *imtStubPort) Resolve(context.Context, contracts.Command) (contracts.Incident, error) {
	return contracts.Incident{}, nil
}
func (s *imtStubPort) Acknowledge(context.Context, contracts.Command) (contracts.Incident, error) {
	return contracts.Incident{}, s.ackErr
}
func (s *imtStubPort) List(context.Context, contracts.ListQuery) ([]contracts.Incident, error) {
	return nil, s.listErr
}

func imtCallSubject(handler http.HandlerFunc, method, target, body, ifMatch string) (*httptest.ResponseRecorder, sharedErrors.ProblemDetails) {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if ifMatch != "" {
		req.Header.Set("If-Match", ifMatch)
	}
	sub := &authz.SubjectContext{ID: "op-1", TenantID: "t-1"}
	req = req.WithContext(context.WithValue(req.Context(), middleware.SubjectContextKey, sub))
	rec := httptest.NewRecorder()
	handler(rec, req)
	var prob sharedErrors.ProblemDetails
	_ = json.Unmarshal(rec.Body.Bytes(), &prob)
	return rec, prob
}

func TestAPIEC28_ListIncidentsLimitValidation(t *testing.T) {
	cfg := contracts.Config{MaxListLimit: 100}.WithDefaults()
	h := restv1.NewIncidentHandler(&imtStubPort{}, cfg)
	for _, okTarget := range []string{constants.EndpointIncidents, constants.EndpointIncidents + "?limit=100"} {
		rec, _ := imtCallSubject(h.HandleList, http.MethodGet, okTarget, "", "")
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: want 200, got %d %s", okTarget, rec.Code, rec.Body.String())
		}
	}
	for _, limit := range []string{"101", "150", "250", "0"} {
		rec, prob := imtCallSubject(h.HandleList, http.MethodGet, constants.EndpointIncidents+"?limit="+limit, "", "")
		if rec.Code != http.StatusBadRequest || prob.Code != "VALIDATION_FAILED" {
			t.Fatalf("limit=%s: want 400 VALIDATION_FAILED, got %d %s (%s)", limit, rec.Code, prob.Code, rec.Body.String())
		}
		if len(prob.Errors) == 0 || prob.Errors[0].Pointer != "#/limit" {
			t.Fatalf("limit=%s: want errors[].pointer=#/limit, got %+v", limit, prob.Errors)
		}
	}
}

func TestAP32_IncidentDeadlineExceededMapsTo504(t *testing.T) {
	cfg := contracts.Config{}.WithDefaults()
	hList := restv1.NewIncidentHandler(&imtStubPort{listErr: context.DeadlineExceeded}, cfg)
	rec, prob := imtCallSubject(hList.HandleList, http.MethodGet, constants.EndpointIncidents, "", "")
	if rec.Code != http.StatusGatewayTimeout || prob.Code != "DEADLINE_EXCEEDED" || !prob.Retryable {
		t.Fatalf("list deadline: want 504 DEADLINE_EXCEEDED, got %d %s (%s)", rec.Code, prob.Code, rec.Body.String())
	}
	hAck := restv1.NewIncidentHandler(&imtStubPort{ackErr: fmt.Errorf("tx timeout: %w", context.DeadlineExceeded)}, cfg)
	rec, prob = imtCallSubject(hAck.HandleAcknowledge, http.MethodPost, constants.EndpointIncidentsAcknowledge, `{"incidentId":"inc-1"}`, `"1"`)
	if rec.Code != http.StatusGatewayTimeout || prob.Code != "DEADLINE_EXCEEDED" || !prob.Retryable {
		t.Fatalf("ack wrapped deadline: want 504 DEADLINE_EXCEEDED, got %d %s (%s)", rec.Code, prob.Code, rec.Body.String())
	}
}

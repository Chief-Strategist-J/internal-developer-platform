package tests

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"internal-developer-platform/src/features/service-catalog/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/service-catalog/internal/infrastructure/ports"
	"internal-developer-platform/src/shared/constants"
)

type netCall struct {
	method, path, body, match, tenant string
}

type netReply struct {
	status int
	data   map[string]any
	list   []any
}

func netDo(h http.Handler, c netCall) netReply {
	req := httptest.NewRequest(c.method, c.path, strings.NewReader(c.body))
	req.Header.Set("Idempotency-Key", uuid.NewString())
	if c.method == http.MethodPatch {
		req.Header.Set("Content-Type", "application/merge-patch+json")
	}
	if c.match != "" {
		req.Header.Set(constants.HeaderIfMatch, `"`+c.match+`"`)
	}
	if c.tenant != "" {
		req.Header.Set(constants.HeaderXTenantID, c.tenant)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var envelope struct {
		Data any `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &envelope)
	out := netReply{status: rec.Code}
	out.data, _ = envelope.Data.(map[string]any)
	out.list, _ = envelope.Data.([]any)
	return out
}

func expect(t *testing.T, h http.Handler, c netCall, status int) netReply {
	t.Helper()
	got := netDo(h, c)
	if got.status != status {
		t.Fatalf("%s %s: status %d, want %d (%v)", c.method, c.path, got.status, status, got.data)
	}
	return got
}

const settingsBody = `{"requestsPerSecond":2,"route53SigningRegion":"us-east-1","reconcileAfterSeconds":1,"reconcileBatchSize":5}`

func TestEveryDomainEndpointAndTenantIsolation(t *testing.T) {
	db := openDomainsDB(t)
	_, h, tenant := buildDomainsTestModule(t, db, "")
	cleanupDomainsTenants(t, db, tenant)
	other := tenant + "-other"

	expect(t, h, netCall{method: "GET", path: "/api/v1/dns-settings"}, 404)
	expect(t, h, netCall{method: "PUT", path: "/api/v1/dns-settings", body: `{"requestsPerSecond":0}`}, 400)
	expect(t, h, netCall{method: "PUT", path: "/api/v1/dns-settings", body: settingsBody}, 200)
	expect(t, h, netCall{method: "PUT", path: "/api/v1/dns-settings", body: settingsBody}, 412)
	expect(t, h, netCall{method: "PUT", path: "/api/v1/dns-settings", body: settingsBody, match: "1"}, 200)
	expect(t, h, netCall{method: "GET", path: "/api/v1/dns-settings", tenant: other}, 404)

	host := hexID("h")[2:] + ".example.com"
	created := expect(t, h, netCall{method: "POST", path: "/api/v1/domains", body: `{"hostname":"` + host +
		`","environment":"production","targetPort":8080,"dnsProvider":"CLOUD_DNS","dnsZoneRef":"zone","cloudConnectionId":"conn"}`}, 201)
	id := created.data["id"].(string)
	base := "/api/v1/domains/" + id
	record := `{"type":"A","name":"` + host + `","ttl":300,"values":["192.0.2.1"]}`

	if got := expect(t, h, netCall{method: "GET", path: "/api/v1/domains"}, 200); len(got.list) != 1 {
		t.Fatalf("list: %v", got.list)
	}
	expect(t, h, netCall{method: "GET", path: base}, 200)
	expect(t, h, netCall{method: "PATCH", path: base, body: `{"targetPort":9090}`, match: "1"}, 200)
	expect(t, h, netCall{method: "POST", path: base + "/verify"}, 200)
	expect(t, h, netCall{method: "GET", path: base + "/records"}, 200)
	expect(t, h, netCall{method: "GET", path: base + "/certificate-status"}, 200)
	expect(t, h, netCall{method: "POST", path: base + "/records", body: record}, 503)
	missing := base + "/records/dnsr_00000000000000000000000000"
	expect(t, h, netCall{method: "PATCH", path: missing, body: `{"ttl":60}`, match: "1"}, 404)
	expect(t, h, netCall{method: "DELETE", path: missing, match: "1"}, 404)
	expect(t, h, netCall{method: "POST", path: base + "/gateway", body: `{"gatewayId":"mgw_0123456789abcdef0123456789"}`}, 409)
	expect(t, h, netCall{method: "DELETE", path: base + "/gateway", match: "3"}, 409)

	for _, c := range []netCall{
		{method: "GET", path: base},
		{method: "GET", path: base + "/records"},
		{method: "GET", path: base + "/certificate-status"},
		{method: "PATCH", path: base, body: `{"targetPort":1}`, match: "3"},
		{method: "DELETE", path: base, match: "3"},
		{method: "POST", path: base + "/verify"},
		{method: "POST", path: base + "/records", body: record},
		{method: "POST", path: base + "/gateway", body: `{"gatewayId":"mgw_0123456789abcdef0123456789"}`},
	} {
		c.tenant = other
		expect(t, h, c, 404)
	}
	current := expect(t, h, netCall{method: "GET", path: base}, 200)
	version := json.Number(strings.TrimSuffix(toJSON(current.data["version"]), ".0")).String()
	expect(t, h, netCall{method: "DELETE", path: base, match: version}, 202)
}

func toJSON(v any) string {
	raw, _ := json.Marshal(v)
	return string(raw)
}

func TestUnsettledRecordsFollowTenantSettings(t *testing.T) {
	db := openDomainsDB(t)
	_, h, tenant := buildDomainsTestModule(t, db, "")
	cleanupDomainsTenants(t, db, tenant)
	expect(t, h, netCall{method: "PUT", path: "/api/v1/dns-settings", body: settingsBody}, 200)
	repo := adapters.NewPostgresServiceCatalogAdapter(db)
	unsettled, err := repo.ListUnsettledRecords(context.Background())
	if err != nil {
		t.Fatalf("list unsettled as platform worker: %v", err)
	}
	for _, item := range unsettled {
		if item.Key == (ports.DomainKey{TenantID: tenant}) {
			t.Fatalf("a tenant without records was listed: %+v", item)
		}
	}
}

func hexID(prefix string) string {
	raw := uuid.New()
	return fmt.Sprintf("%s_%x", prefix, raw[:13])
}

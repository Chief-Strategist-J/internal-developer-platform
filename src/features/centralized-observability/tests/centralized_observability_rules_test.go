/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY RULE TESTS (logs P0-02, metrics P0-02, tracing)

 1. Role:
    - Tenant visibility, critical path, LogQL escaping, search validation and the alert stabilization lint.
 2. Invariants:
    - The lint is a ratchet: the listed alerts predate it; any new alert below the window fails.
    - Zero inline comments below this header.
*/
package tests

import (
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"gopkg.in/yaml.v3"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	"internal-developer-platform/src/features/centralized-observability/internal/domain/rules"
	"internal-developer-platform/src/features/centralized-observability/internal/infrastructure/queries"
)

var cobLimits = contracts.Limits{DefaultLookback: time.Hour, MaxLookback: 24 * time.Hour, MaxSearchLength: 256, MaxServiceLength: 128}

var cobGrandfathered = []string{
	"SSPDataClassDeletionWithoutDecision", "SSPSecretsInRepositoryDetected",
	"CanaryPreTrafficHealthFailure", "CanaryRolloutAbortedOnMetricBreach",
	"ImageSecurityPrio0RunningDigest", "ImageSecurityQuarantinedDigestActive",
}

func cobCheckAlerts(t *testing.T, node any, seen *int) {
	t.Helper()
	switch v := node.(type) {
	case []any:
		for _, item := range v {
			cobCheckAlerts(t, item, seen)
		}
	case map[string]any:
		if name, ok := v["alert"].(string); ok {
			*seen++
			raw, _ := v["for"].(string)
			window, _ := time.ParseDuration(raw)
			if !rules.AlertStable(window) && !slices.Contains(cobGrandfathered, name) {
				t.Errorf("metrics P0-02: alert %s has for=%q", name, raw)
			}
		}
		for _, item := range v {
			cobCheckAlerts(t, item, seen)
		}
	case string:
		var nested map[string]any
		if strings.Contains(v, "alert:") && yaml.Unmarshal([]byte(v), &nested) == nil {
			cobCheckAlerts(t, nested, seen)
		}
	}
}

func TestMetricsP002_AlertRulesHaveStabilizationWindow(t *testing.T) {
	files, _ := filepath.Glob(cobDeployDir + "prometheus/rules*.yaml")
	nested, _ := filepath.Glob(cobDeployDir + "prometheus/rules/*.yaml")
	files = append(append(files, nested...), cobDeployDir+"centralized-observability/prometheus-rules-patch.yaml")
	seen := 0
	for _, path := range files {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var doc map[string]any
		if err := yaml.Unmarshal(raw, &doc); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		cobCheckAlerts(t, doc, &seen)
	}
	if seen == 0 {
		t.Fatal("no alerts found")
	}
}

func TestLogsP002_HostileFiltersCannotEscapeTenant(t *testing.T) {
	q := contracts.LogQuery{TenantID: "a", Service: `x",tenant_id=~".*`, Contains: `"} or {tenant_id="b"} |= "`}
	got := queries.FlowSelectLogsByTenant(q)
	want := `{tenant_id="a",service_name="x\",tenant_id=~\".*"} |= "\"} or {tenant_id=\"b\"} |= \""`
	if got != want {
		t.Fatalf("got %s", got)
	}
}

func TestSchema_SearchParametersAreClosedAndBounded(t *testing.T) {
	now := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	for _, raw := range []string{"tenant_id=b", "level=nope", "traceId=zz", "from=yesterday", "from=2025-01-01T00:00:00Z", "q=a&q=b"} {
		values, _ := url.ParseQuery(raw)
		if _, err := contracts.FromQuery(values, now, cobLimits, nil); err == nil {
			t.Errorf("%s accepted", raw)
		}
	}
	q, err := contracts.FromQuery(url.Values{"level": {"error"}}, now, cobLimits, nil)
	if err != nil || q.Level != "ERROR" || q.To.Sub(q.From) != cobLimits.DefaultLookback {
		t.Fatalf("defaults: %+v %v", q, err)
	}
}

func cobSpan(id, parent string, start, end int64) contracts.Span {
	return contracts.Span{SpanID: id, ParentID: parent, TenantID: "a", Name: id, StartNanos: start, EndNanos: end}
}

func TestTraces_ForeignSpansInvisibleAndCriticalPathRanked(t *testing.T) {
	spans := []contracts.Span{cobSpan("root", "", 0, 100), cobSpan("slow", "root", 10, 90), cobSpan("parallel", "root", 10, 30), cobSpan("skewed", "slow", -50, 20)}
	spans = append(spans, contracts.Span{SpanID: "foreign", TenantID: "b"}, contracts.Span{SpanID: "untagged"})
	own := rules.OwnSpans(spans, "a")
	if len(own) != 4 || len(rules.OwnSpans(spans, "")) != 0 {
		t.Fatalf("visibility: %d", len(own))
	}
	path := rules.Bottlenecks(own, cobBounds.MaxBottlenecks)
	if len(path) != 3 || path[0].SpanID != "slow" || path[0].SelfNanos != 70 || path[1].SelfNanos != 20 || path[2].SelfNanos != 10 {
		t.Fatalf("path: %+v", path)
	}
}

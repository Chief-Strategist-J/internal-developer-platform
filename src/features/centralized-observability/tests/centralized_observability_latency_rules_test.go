package tests

import (
	"math"
	"testing"
	"time"

	"internal-developer-platform/src/features/centralized-observability/internal/domain/rules"
)

func TestLatencyGridKeepsGapsAndComparesThePriorWindow(t *testing.T) {
	from, to := time.Unix(200, 0), time.Unix(320, 0)
	p95 := map[int64]float64{140: 100, 260: 150, 320: math.NaN()}
	points := rules.LatencyGrid(from, to, 60, [3]map[int64]float64{{}, p95, {}})
	if len(points) != 2 || points[0].P95 == nil || points[0].P50 != nil || points[1].P95 != nil {
		t.Fatalf("unexpected grid: %+v", points)
	}
	current, previous, delta := rules.CompareP95(p95, from, to)
	if current == nil || previous == nil || delta == nil || *delta != 50 {
		t.Fatalf("unexpected delta: %v %v %v", current, previous, delta)
	}
	if step := rules.LatencyStep(24*time.Hour, time.Hour, 60, 86400); step != 1440 {
		t.Fatalf("unexpected step %d", step)
	}
}

func TestOnlyTenantAdminsWriteTenantViews(t *testing.T) {
	if rules.CheckViewWrite("tenant", "u1", "u1", false) == nil || rules.CheckViewWrite("private", "u1", "u2", true) == nil {
		t.Fatal("a non admin wrote a tenant view or a private view was written by another user")
	}
	if err := rules.CheckViewWrite("tenant", "u1", "u2", true); err != nil {
		t.Fatal(err)
	}
}

package tests

import (
	"testing"
	"time"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	"internal-developer-platform/src/features/centralized-observability/internal/domain/rules"
)

func TestRegionIsDegradedOrOffline(t *testing.T) {
	now, period, hour, week := time.Now(), 60, 200.0, 100.0
	sample := contracts.RegionSample{HourMedianMs: &hour, WeekMedianMs: &week, PeriodSecond: &period}
	sample.LastSeenAt = &now
	if got := rules.ClassifyRegion(sample, 25, now); got.State != contracts.RegionDegraded || *got.DeltaPercent != 100 {
		t.Fatalf("unexpected %+v", got)
	}
	if got := rules.ClassifyRegion(sample, 25, now.Add(3*time.Minute)); got.State != contracts.RegionOffline {
		t.Fatalf("a silent region must be offline: %+v", got)
	}
}

func TestBRHOST01_HostsRankByCPUAndMissingMetricsAreCounted(t *testing.T) {
	report := contracts.HotHostsReport{AlertPercent: 85}
	servers := []contracts.RegisteredHost{{ID: "srv-a", Name: "alpha", Host: "10.0.0.1"}, {ID: "srv-b", Name: "beta", Host: "10.0.0.2"}}
	loads := []contracts.HostLoad{{Instance: "node-1:9100", Name: "node-1:9100", CPUPercent: 40}, {Instance: "10.0.0.1:9100", CPUPercent: 90}}
	rules.RankHosts(&report, loads, servers, 1)
	if report.TotalHosts != 3 || report.WithoutMetrics != 1 || report.AboveCount != 1 {
		t.Fatalf("unexpected counts %+v", report)
	}
	if len(report.Hosts) != 1 || report.Hosts[0].Name != "alpha" || !report.Hosts[0].AboveAlert {
		t.Fatalf("unexpected ranking %+v", report.Hosts)
	}
}

func TestStatusViewHidesServiceNames(t *testing.T) {
	page := contracts.StatusPage{StatusPageSpec: contracts.StatusPageSpec{Name: "Public", Components: []contracts.StatusComponent{{ServiceName: "svc-internal", Alias: "API"}}}}
	view := rules.PublicView(page, contracts.ServiceStatusReport{}, contracts.UptimeReport{})
	if len(view.Components) != 1 || view.Components[0].Alias != "API" || view.Components[0].State != contracts.ServiceUnknown {
		t.Fatalf("unexpected view %+v", view)
	}
	if rules.CheckStatusPage(page.StatusPageSpec, 0) == nil {
		t.Fatal("the component cap must apply")
	}
}

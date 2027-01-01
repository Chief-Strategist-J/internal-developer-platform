/*
ALGORITHM & ARCHITECTURE BLUEPRINT: HOT HOSTS SERVICE (V.3 role 10, BR-HOST-01..04)

 1. Role:
    - Reads 5 minute CPU and memory of every node from the tenant's Prometheus and ranks them.
 2. Invariants:
    - A source error is returned, never an empty fleet. Zero inline comments below this header.
*/
package service

import (
	"context"
	"time"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	"internal-developer-platform/src/features/centralized-observability/internal/domain/rules"
	"internal-developer-platform/src/features/centralized-observability/internal/infrastructure/queries"
)

func (s *OperationsService) registeredHosts(ctx context.Context, tenantID string) ([]contracts.RegisteredHost, error) {
	all, after := []contracts.RegisteredHost{}, ""
	for {
		page, err := s.d.Servers.Hosts(ctx, tenantID, after, s.d.Settings.WorkerBatch)
		if err != nil || len(page) == 0 {
			return all, err
		}
		all, after = append(all, page...), page[len(page)-1].ID
		if len(page) < s.d.Settings.WorkerBatch {
			return all, nil
		}
	}
}

func (s *OperationsService) hostLoads(ctx context.Context, tenantID string) ([]contracts.HostLoad, error) {
	cpu, err := s.promQuery(ctx, tenantID, queries.FleetCPU)
	if err != nil {
		return nil, err
	}
	memory, err := s.promQuery(ctx, tenantID, queries.FleetMemory)
	if err != nil {
		return nil, err
	}
	used := map[string]float64{}
	for _, m := range memory {
		used[m.Metric["instance"]] = m.Value
	}
	loads := make([]contracts.HostLoad, 0, len(cpu))
	for _, c := range cpu {
		load := contracts.HostLoad{Instance: c.Metric["instance"], Name: c.Metric["instance"], CPUPercent: c.Value}
		if v, ok := used[load.Instance]; ok {
			load.MemoryPercent = &v
		}
		if zone := c.Metric["zone"]; zone != "" {
			load.Zone = &zone
		}
		loads = append(loads, load)
	}
	return loads, nil
}

func (s *OperationsService) HotHosts(ctx context.Context, tenantID string) (contracts.HotHostsReport, error) {
	report := contracts.HotHostsReport{AsOf: time.Now().UTC()}
	settings, err := s.OverviewSettings(ctx, tenantID)
	if err != nil {
		return report, err
	}
	report.AlertPercent = *settings.HostAlertPercent
	servers, err := s.registeredHosts(ctx, tenantID)
	if err != nil {
		return report, err
	}
	loads, err := s.hostLoads(ctx, tenantID)
	if err != nil {
		return report, err
	}
	rules.RankHosts(&report, loads, servers, *settings.HostTopN)
	return report, nil
}

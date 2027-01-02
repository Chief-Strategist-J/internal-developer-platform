/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INCIDENT MANAGEMENT READ SERVICE (V.3 role 06)

 1. Role:
    - Gets one incident and pages its timeline.
 2. Invariants:
    - An incident of another tenant and a missing one are the same not-found. Zero inline comments below this header.
*/
package service

import (
	"context"

	"internal-developer-platform/src/features/incident-management/internal/contracts"
)

func (s *IncidentService) Get(ctx context.Context, tenantID, id string) (contracts.Incident, error) {
	var out contracts.Incident
	err := s.observe(ctx, "get", func(ctx context.Context) error {
		return s.repo.RunTenant(ctx, tenantID, func(ctx context.Context) (err error) {
			out, err = s.repo.GetIncident(ctx, tenantID, id)
			return err
		})
	})
	return out, err
}

func (s *IncidentService) Timeline(ctx context.Context, q contracts.TimelineQuery) ([]contracts.TimelineEntry, error) {
	var out []contracts.TimelineEntry
	err := s.observe(ctx, "timeline", func(ctx context.Context) error {
		return s.repo.RunTenant(ctx, q.TenantID, func(ctx context.Context) (err error) {
			if _, err = s.repo.GetIncident(ctx, q.TenantID, q.IncidentID); err != nil {
				return err
			}
			out, err = s.repo.ListTimeline(ctx, q)
			return err
		})
	})
	return out, err
}

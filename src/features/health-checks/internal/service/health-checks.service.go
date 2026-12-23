// Package service provides domain health evaluation logic.
//
// Architectural Blueprint:
// - Step 06 Service: Evaluates overall platform health and subsystem readiness.
// - Spawns service spans via the instrument library.
// - 100% comment-free function bodies.
package service

import (
	"context"
	"time"

	healthContracts "internal-developer-platform/src/features/health-checks/internal/contracts"
	healthPorts "internal-developer-platform/src/features/health-checks/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability/instrument"
)

type HealthCheckService struct {
	repo healthPorts.HealthCheckerRepositoryPort
	now  func() time.Time
}

func NewHealthCheckService(r healthPorts.HealthCheckerRepositoryPort) *HealthCheckService {
	return &HealthCheckService{repo: r}
}

func (s *HealthCheckService) WithClock(now func() time.Time) *HealthCheckService {
	s.now = now
	return s
}

func (s *HealthCheckService) currentTime() time.Time {
	if s.now != nil {
		return s.now().UTC()
	}
	return time.Time{}
}

func (s *HealthCheckService) EvaluateSystemHealth(ctx context.Context) healthContracts.SystemHealthReport {
	res, _ := instrument.SpanResult(ctx, healthContracts.SpanServiceSystemHealth, func(ctx context.Context) (healthContracts.SystemHealthReport, error) {
		dbHealth := s.repo.GetDatabaseHealth(ctx)
		cacheHealth := s.repo.GetCacheHealth(ctx)

		overall := healthContracts.StatusHealthy
		if dbHealth.Status == healthContracts.StatusUnhealthy || cacheHealth.Status == healthContracts.StatusUnhealthy {
			overall = healthContracts.StatusUnhealthy
		} else if dbHealth.Status == healthContracts.StatusDegraded || cacheHealth.Status == healthContracts.StatusDegraded {
			overall = healthContracts.StatusDegraded
		}

		return healthContracts.SystemHealthReport{
			Status:    overall,
			Timestamp: s.currentTime().Format(time.RFC3339),
			Components: []healthContracts.ComponentHealth{
				dbHealth,
				cacheHealth,
			},
		}, nil
	})
	return res
}

func (s *HealthCheckService) CheckLiveness(ctx context.Context) bool {
	res, _ := instrument.SpanResult(ctx, healthContracts.SpanServiceLiveness, func(ctx context.Context) (bool, error) {
		return true, nil
	})
	return res
}

func (s *HealthCheckService) CheckReadiness(ctx context.Context) bool {
	res, _ := instrument.SpanResult(ctx, healthContracts.SpanServiceReadiness, func(ctx context.Context) (bool, error) {
		dbHealth := s.repo.GetDatabaseHealth(ctx)
		return dbHealth.Status != healthContracts.StatusUnhealthy, nil
	})
	return res
}

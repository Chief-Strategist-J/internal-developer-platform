/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY APPS & DOCKER SERVICE (V.3 role 06, G-11)

 1. Role:
    - Orchestrates /apps/{appId}/{health,metrics,logs,alerts} and /docker/hosts/{hostId}/metrics.
 2. Invariants:
    - Pure dependencies; zero net/http, os, or infra/config imports in service/.
    - Every function <= 28 lines; <= 5 parameters; zero inline comments below header.
*/
package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	"internal-developer-platform/src/features/centralized-observability/internal/domain/rules"
	"internal-developer-platform/src/features/centralized-observability/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

func (s *ObservabilityService) ConfigureAppObservability(prom ports.MetricsAlertStore, appLookup ports.ObsAppLookupPort, docker ports.DockerHostMetricsPort, lims contracts.Limits) {
	s.prom = prom
	s.appLookup = appLookup
	s.docker = docker
	s.appLimits = lims
}

func (s *ObservabilityService) SetObsAppLookup(l ports.ObsAppLookupPort) {
	s.appLookup = l
}

func (s *ObservabilityService) SetDockerHostMetrics(d ports.DockerHostMetricsPort) {
	s.docker = d
}

func (s *ObservabilityService) ensureObsAppExists(ctx context.Context, tenantID, appID string) error {
	if err := rules.ValidateObsAppID(appID); err != nil {
		return instrument.Originate("validation", err)
	}
	if s.appLookup == nil {
		return nil
	}
	ok, err := s.appLookup.ApplicationExists(ctx, tenantID, appID)
	if err != nil {
		return err
	}
	if !ok {
		return instrument.Originate("not_found", sharedErrors.NewNotFoundError("application not found"))
	}
	return nil
}

func (s *ObservabilityService) GetAppHealth(ctx context.Context, tenantID, appID string) (contracts.AppHealth, error) {
	return instrument.SpanResult(ctx, contracts.FeatureName+".service.get_app_health", func(ctx context.Context) (contracts.AppHealth, error) {
		if err := s.ensureObsAppExists(ctx, tenantID, appID); err != nil {
			return contracts.AppHealth{}, err
		}
		now := time.Now().UTC()
		out := contracts.AppHealth{AppID: appID, Status: "UNKNOWN", Environments: []contracts.AppEnvironmentHealth{}, ObservedAt: now}
		if s.prom == nil {
			return out, nil
		}
		upByEnv, err := s.prom.QueryInstantUp(ctx, tenantID, appID)
		if err != nil {
			return contracts.AppHealth{}, err
		}
		return aggregateHealthByEnv(out, upByEnv, now), nil
	})
}

func aggregateHealthByEnv(out contracts.AppHealth, upByEnv map[string]string, now time.Time) contracts.AppHealth {
	overall := "UNKNOWN"
	for env, st := range upByEnv {
		overall = combineHealthStatus(overall, st)
		out.Environments = append(out.Environments, contracts.AppEnvironmentHealth{
			Name:   env,
			Status: st,
			Checks: []contracts.AppHealthCheckResult{{Name: "readiness", Status: st, LastCheckedAt: now}},
		})
	}
	out.Status = overall
	return out
}

func combineHealthStatus(cur, next string) string {
	if cur == "UNHEALTHY" || next == "UNHEALTHY" {
		return "UNHEALTHY"
	}
	if next == "HEALTHY" {
		return "HEALTHY"
	}
	return cur
}

func (s *ObservabilityService) GetAppMetrics(ctx context.Context, q AppMetricsQuery) (contracts.AppMetrics, error) {
	return instrument.SpanResult(ctx, contracts.FeatureName+".service.get_app_metrics", func(ctx context.Context) (contracts.AppMetrics, error) {
		if err := s.ensureObsAppExists(ctx, q.TenantID, q.AppID); err != nil {
			return contracts.AppMetrics{}, err
		}
		if err := rules.ValidateObsEnvOptional(q.Environment); err != nil {
			return contracts.AppMetrics{}, instrument.Originate("validation", err)
		}
		if err := rules.ValidateMetricWindow(q.From, q.To, q.StepSeconds, s.appLimits.MaxStepSeconds); err != nil {
			return contracts.AppMetrics{}, instrument.Originate("validation", err)
		}
		return s.fetchPromAppMetrics(ctx, q)
	})
}

type AppMetricsQuery struct {
	TenantID    string
	AppID       string
	Environment string
	From        time.Time
	To          time.Time
	StepSeconds int
}

func (s *ObservabilityService) fetchPromAppMetrics(ctx context.Context, q AppMetricsQuery) (contracts.AppMetrics, error) {
	out := contracts.AppMetrics{
		AppID: q.AppID, Environment: q.Environment,
		Window: contracts.MetricWindow{From: q.From, To: q.To, StepSeconds: q.StepSeconds},
		Series: []contracts.MetricSeries{},
	}
	if s.prom == nil {
		return out, nil
	}
	cpuQL := fmt.Sprintf(`rate(container_cpu_usage_seconds_total{tenant_id=%q,app_id=%q}[5m])*100`, q.TenantID, q.AppID)
	pts, err := s.prom.QueryRange(ctx, cpuQL, q.From, q.To, q.StepSeconds)
	if err != nil {
		return out, err
	}
	out.Series = append(out.Series, contracts.MetricSeries{Name: "cpu_utilization", Unit: "percent", Points: pts})
	return out, nil
}

type AppLogsQuery struct {
	TenantID    string
	AppID       string
	Environment string
	From        time.Time
	To          time.Time
}

func (s *ObservabilityService) ListAppLogs(ctx context.Context, q AppLogsQuery) ([]contracts.AppLogLine, error) {
	return instrument.SpanResult(ctx, contracts.FeatureName+".service.list_app_logs", func(ctx context.Context) ([]contracts.AppLogLine, error) {
		if err := s.ensureObsAppExists(ctx, q.TenantID, q.AppID); err != nil {
			return nil, err
		}
		if err := rules.ValidateObsEnvOptional(q.Environment); err != nil {
			return nil, instrument.Originate("validation", err)
		}
		page, err := s.SearchLogs(ctx, contracts.LogQuery{
			TenantID: q.TenantID, Service: q.AppID, Contains: q.Environment, From: q.From, To: q.To, Limit: s.appLimits.DefaultAppLogLimit,
		})
		if err != nil {
			return nil, err
		}
		return convertLogRecords(page.Records), nil
	})
}

func convertLogRecords(recs []contracts.LogRecord) []contracts.AppLogLine {
	out := make([]contracts.AppLogLine, 0, len(recs))
	for i, r := range recs {
		out = append(out, contracts.AppLogLine{
			Sequence: int64(i + 1), Timestamp: r.Time,
			Stream: "STDOUT", Source: r.Service, Message: r.Line,
		})
	}
	return out
}

func (s *ObservabilityService) ListAppAlerts(ctx context.Context, tenantID, appID, status string) ([]contracts.AppAlert, error) {
	return instrument.SpanResult(ctx, contracts.FeatureName+".service.list_app_alerts", func(ctx context.Context) ([]contracts.AppAlert, error) {
		if err := s.ensureObsAppExists(ctx, tenantID, appID); err != nil {
			return nil, err
		}
		if err := rules.ValidateAlertStatus(status); err != nil {
			return nil, instrument.Originate("validation", err)
		}
		if s.prom == nil {
			return []contracts.AppAlert{}, nil
		}
		return s.prom.ListAppAlerts(ctx, tenantID, appID, strings.ToUpper(status))
	})
}

func (s *ObservabilityService) GetDockerHostMetrics(ctx context.Context, tenantID, hostID string, w contracts.MetricWindow) (contracts.HostMetrics, error) {
	return instrument.SpanResult(ctx, contracts.FeatureName+".service.get_docker_host_metrics", func(ctx context.Context) (contracts.HostMetrics, error) {
		if err := rules.ValidateObsHostID(hostID); err != nil {
			return contracts.HostMetrics{}, instrument.Originate("validation", err)
		}
		if err := rules.ValidateMetricWindow(w.From, w.To, w.StepSeconds, s.appLimits.MaxStepSeconds); err != nil {
			return contracts.HostMetrics{}, instrument.Originate("validation", err)
		}
		out := contracts.HostMetrics{HostID: hostID, Window: w, Series: []contracts.MetricSeries{}}
		if s.docker == nil {
			return out, nil
		}
		series, err := s.docker.GetDockerHostStats(ctx, tenantID, hostID)
		if err != nil {
			return out, err
		}
		out.Series = series
		return out, nil
	})
}

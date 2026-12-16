/*
ALGORITHM & ARCHITECTURE BLUEPRINT: AUTOMATED ROLLBACK SETTINGS WIRING (V.3 role 15, L-02)

1. Purpose:
   - Maps rollback.settings_bounds / false_positive_window / outbox config into service dependencies.
2. Invariants:
   - Pure mapping; zero goroutines or connections. Zero inline comments below this header.
*/

package automatedrollback

import (
	"database/sql"

	"internal-developer-platform/src/features/automated-rollback/internal/contracts"
	"internal-developer-platform/src/features/automated-rollback/internal/infrastructure/lifecycle"
	"internal-developer-platform/src/features/automated-rollback/internal/service"
	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/shared/kernel"
)

func boundsFromConfig(cfg *config.AppConfig) contracts.SettingsBounds {
	if cfg == nil {
		return contracts.SettingsBounds{}
	}
	b := cfg.Rollback.SettingsBounds
	return contracts.SettingsBounds{
		ErrDeltaMax: b.ErrDeltaMax, LatRatioMax: b.LatRatioMax, MinSampleMin: b.MinSampleMin,
		SaturationMaxCeiling: b.SaturationMaxCeiling, SoakMin: seconds(b.SoakSecondsMin), SLOTargetMin: b.SLOTargetMin,
		ProbeThresholdMin: b.ProbeThresholdMin, MaxPerWindowCeiling: b.MaxPerWindowCeiling,
		DrainMin: seconds(b.DrainSecondsMin), CorrelationMinFloor: b.CorrelationMinFloor,
	}
}

func applySettingsDeps(deps *service.ServiceDeps, cfg *config.AppConfig) {
	if cfg == nil {
		return
	}
	deps.SettingsBounds = boundsFromConfig(cfg)
	deps.FalsePositiveWindow = seconds(cfg.Rollback.FalsePositiveWindowSecs)
	deps.OutboxMaxAttempts = cfg.Rollback.Outbox.MaxAttempts
}

func outboxLifecycles(svc *service.AutomatedRollbackService, cfg *config.AppConfig, pool *sql.DB) []kernel.Lifecycle {
	if cfg == nil || cfg.Rollback.Outbox.RelayIntervalSeconds <= 0 || cfg.Rollback.Outbox.BatchSize <= 0 {
		return nil
	}
	ob := cfg.Rollback.Outbox
	relay := lifecycle.NewOutboxRelayLifecycle(svc, seconds(ob.RelayIntervalSeconds), ob.BatchSize)
	relay.SetExclusive(db.NewExclusive(pool, relay.Name()))
	return []kernel.Lifecycle{relay}
}

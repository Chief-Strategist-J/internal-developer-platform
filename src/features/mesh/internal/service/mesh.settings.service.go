/*
ALGORITHM & ARCHITECTURE BLUEPRINT: Mesh SETTINGS SERVICE

  - Anyone with read access sees the settings; only a PlatformAdmin saves them.
*/
package service

import (
	"context"

	"internal-developer-platform/src/features/mesh/internal/contracts"
	"internal-developer-platform/src/features/mesh/internal/domain/rules"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

func (s *MeshService) PlatformSettings(ctx context.Context, _ contracts.Scope) (contracts.PlatformSettings, error) {
	return traced(ctx, "settings", s.store.Settings)
}

func (s *MeshService) SaveSettings(ctx context.Context, scope contracts.Scope, cmd contracts.SettingsCommand) (contracts.PlatformSettings, error) {
	return traced(ctx, "save_settings", func(ctx context.Context) (contracts.PlatformSettings, error) {
		if !scope.Platform {
			return contracts.PlatformSettings{}, sharedErrors.NewForbiddenError("only a PlatformAdmin can change mesh settings")
		}
		if issues := rules.ValidSettings(cmd); len(issues) > 0 {
			problem := sharedErrors.NewRuleViolationError(contracts.RuleSettings, issues[0].Detail)
			problem.Fields = issues
			return contracts.PlatformSettings{}, problem
		}
		next := contracts.PlatformSettings{
			Configured: true, RequestTimeoutSeconds: cmd.RequestTimeoutSeconds, MaxItems: cmd.MaxItems,
			DefaultWindowSeconds: cmd.DefaultWindowSeconds, MaxWindowSeconds: cmd.MaxWindowSeconds,
			WindowChoicesMinutes: cmd.WindowChoicesMinutes, Version: cmd.Version + 1,
		}
		return next, s.store.SaveSettings(ctx, scope, next)
	})
}

func (s *MeshService) PlatformLimits(ctx context.Context) (defaultWindowSeconds, maxWindowSeconds, maxItems int, err error) {
	limits, err := s.store.Limits(ctx)
	return limits.DefaultWindowSeconds, limits.MaxWindowSeconds, limits.MaxItems, err
}

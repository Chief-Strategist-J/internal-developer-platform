/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR BUILD REQUIREMENTS SERVICE (V.3 role 03)

 1. Role:
    - Resolves the effective image prefix (tenant override, else platform default), lists the deploy requirements with level, status, why and fix, and saves the one value a tenant may edit.
 2. Invariants:
    - Editable values are validated here and saved with compare-and-swap on the version; platform switches are shown read-only with the reason.
    - Zero inline comments below this header.
*/
package service

import (
	"context"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/domain/rules"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

func (s *DeploymentOrchestratorService) tenantBuildSettings(ctx context.Context, tenantID string) (contracts.TenantBuildSettings, bool) {
	store, ok := s.repo.(ports.BuildSettingsPort)
	if !ok {
		return contracts.TenantBuildSettings{TenantID: tenantID}, false
	}
	settings, found, err := store.GetBuildSettings(ctx, tenantID)
	recovered(ctx, "tenant_build_settings_defaulted", err)
	return settings, err == nil && found
}

func (s *DeploymentOrchestratorService) effectiveImagePrefix(ctx context.Context, tenantID string) (string, string) {
	if tenant, found := s.tenantBuildSettings(ctx, tenantID); found && tenant.ImageRepositoryPrefix != "" {
		return tenant.ImageRepositoryPrefix, contracts.SettingSourceTenant
	}
	if s.build.settings.ImageRepositoryPrefix != "" {
		return s.build.settings.ImageRepositoryPrefix, contracts.SettingSourcePlatform
	}
	return "", contracts.SettingSourceUnset
}

func (s *DeploymentOrchestratorService) BuildSettingsView(ctx context.Context, tenantID string) contracts.BuildSettingsView {
	var out contracts.BuildSettingsView
	_ = instrument.Span(ctx, "deployment-orchestrator.build_settings_view.service", func(ctx context.Context) error {
		out = s.buildSettingsView(ctx, tenantID)
		return nil
	})
	return out
}

func (s *DeploymentOrchestratorService) buildSettingsView(ctx context.Context, tenantID string) contracts.BuildSettingsView {
	tenant, _ := s.tenantBuildSettings(ctx, tenantID)
	prefix, source := s.effectiveImagePrefix(ctx, tenantID)
	return contracts.BuildSettingsView{
		Version: tenant.Version,
		Items: []contracts.SettingItem{
			s.serverBuildItem(), s.executorItem(),
			{
				Key: contracts.SettingKeyImagePrefix, Title: contracts.TitleImagePrefix, Group: contracts.SettingGroupBuild, Level: contracts.SettingLevelCritical,
				Met: prefix != "", Value: prefix, Source: source, Editable: true, Why: contracts.WhyImagePrefix, Fix: contracts.FixImagePrefix,
				Options: []contracts.SettingOption{{Value: contracts.OptionLocalValue, Label: contracts.OptionLocalLabel}},
			},
			s.keepImagesItem(tenant), s.imageGateItem(), s.ciBuildItem(ctx, tenantID),
		},
		Guides: contracts.BuildFailureGuides(),
	}
}

func (s *DeploymentOrchestratorService) keepImagesItem(tenant contracts.TenantBuildSettings) contracts.SettingItem {
	keep, source := s.build.settings.KeepImages, contracts.SettingSourcePlatform
	if tenant.KeepImages != nil {
		keep, source = *tenant.KeepImages, contracts.SettingSourceTenant
	}
	return contracts.SettingItem{
		Key: contracts.SettingKeyKeepImages, Title: contracts.TitleKeepImages, Group: contracts.SettingGroupBuild, Level: contracts.SettingLevelOptional,
		Met: true, Value: onOff(keep), Source: source, Editable: true, Why: contracts.WhyKeepImages, Fix: contracts.FixKeepImages,
		Options: []contracts.SettingOption{{Value: contracts.SettingValueOn, Label: "Keep"}, {Value: contracts.SettingValueOff, Label: "Remove"}},
	}
}

func (s *DeploymentOrchestratorService) serverBuildItem() contracts.SettingItem {
	met := s.build.settings.ServerEnabled && s.build.builder != nil
	return contracts.SettingItem{
		Key: contracts.SettingKeyServerBuild, Title: contracts.TitleServerBuild, Group: contracts.SettingGroupBuild, Level: contracts.SettingLevelCritical,
		Met: met, Value: onOff(met), Source: contracts.SettingSourcePlatform, Why: contracts.WhyServerBuild, Fix: contracts.FixServerBuild, ReadOnlyReason: contracts.ReadOnlyPlatform,
	}
}

func (s *DeploymentOrchestratorService) executorItem() contracts.SettingItem {
	executor := s.build.settings.ServerExecutor
	return contracts.SettingItem{
		Key: contracts.SettingKeyExecutor, Title: contracts.TitleExecutor, Group: contracts.SettingGroupBuild, Level: contracts.SettingLevelCritical,
		Met: executor != "", Value: executor, Source: contracts.SettingSourcePlatform, Why: contracts.WhyExecutor, Fix: contracts.FixExecutor, ReadOnlyReason: contracts.ReadOnlyPlatform,
	}
}

func (s *DeploymentOrchestratorService) imageGateItem() contracts.SettingItem {
	met := s.build.gate != nil
	return contracts.SettingItem{
		Key: contracts.SettingKeyImageGate, Title: contracts.TitleImageGate, Group: contracts.SettingGroupSecurity, Level: contracts.SettingLevelCritical,
		Met: met, Value: onOff(met), Source: contracts.SettingSourcePlatform, Why: contracts.WhyImageGate, Fix: contracts.FixImageGate, ReadOnlyReason: contracts.ReadOnlyPlatform,
	}
}

func (s *DeploymentOrchestratorService) ciBuildItem(ctx context.Context, tenantID string) contracts.SettingItem {
	met := s.buildPolicy(ctx, tenantID, contracts.BuildModeCI).CIAllowed
	return contracts.SettingItem{
		Key: contracts.SettingKeyCIBuild, Title: contracts.TitleCIBuild, Group: contracts.SettingGroupBuild, Level: contracts.SettingLevelOptional,
		Met: met, Value: onOff(met), Source: contracts.SettingSourcePlatform, Why: contracts.WhyCIBuild, Fix: contracts.FixCIBuild, ReadOnlyReason: contracts.ReadOnlyPlatform,
	}
}

func onOff(on bool) string {
	if on {
		return contracts.SettingValueOn
	}
	return contracts.SettingValueOff
}

func (s *DeploymentOrchestratorService) UpdateBuildSettings(ctx context.Context, tenantID string, req contracts.UpdateBuildSettingsRequest) (contracts.BuildSettingsView, error) {
	return instrument.SpanResult(ctx, "deployment-orchestrator.update_build_settings.service", func(ctx context.Context) (contracts.BuildSettingsView, error) {
		store, ok := s.repo.(ports.BuildSettingsPort)
		if !ok {
			return contracts.BuildSettingsView{}, sharedErrors.NewInternalError(contracts.MsgBuildGateOff)
		}
		if req.ImageRepositoryPrefix == "" && req.KeepImages == nil {
			return contracts.BuildSettingsView{}, sharedErrors.NewValidationError(contracts.MsgPrefixRequired).At("image_repository_prefix")
		}
		if req.ImageRepositoryPrefix != "" && !rules.ValidImagePrefix(req.ImageRepositoryPrefix) {
			return contracts.BuildSettingsView{}, sharedErrors.NewValidationError(contracts.MsgPrefixInvalid).At("image_repository_prefix")
		}
		err := store.SaveBuildSettings(ctx, contracts.TenantBuildSettings{TenantID: tenantID, ImageRepositoryPrefix: req.ImageRepositoryPrefix, KeepImages: req.KeepImages, Version: req.Version})
		if err != nil {
			return contracts.BuildSettingsView{}, err
		}
		return s.BuildSettingsView(ctx, tenantID), nil
	})
}

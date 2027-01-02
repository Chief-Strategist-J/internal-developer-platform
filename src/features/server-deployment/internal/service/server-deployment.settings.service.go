/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SERVER DEPLOYMENT TENANT SETTINGS SERVICE (V.3 role 08)

 1. Role:
    - Reads and saves tenant overrides; every use of an overridable value goes through effective.
*/
package service

import (
	"context"

	"internal-developer-platform/src/features/server-deployment/internal/contracts"
	"internal-developer-platform/src/features/server-deployment/internal/domain/rules"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

func (s *Service) effective(ctx context.Context, tenantID string) (contracts.Config, error) {
	o, _, err := s.store.Settings(ctx, tenantID)
	return rules.ApplySettings(s.cfg, o), err
}

func (s *Service) Settings(ctx context.Context, tenantID string) (contracts.SettingsView, error) {
	o, version, err := s.store.Settings(ctx, tenantID)
	if err != nil {
		return contracts.SettingsView{}, err
	}
	cfg := rules.ApplySettings(s.cfg, o)
	item := func(value any, overridden bool) contracts.Setting {
		if overridden {
			return contracts.Setting{Value: value, Source: contracts.SourceTenant}
		}
		return contracts.Setting{Value: value, Source: contracts.SourcePlatform}
	}
	return contracts.SettingsView{Version: version, Settings: map[string]contracts.Setting{
		"acme_directory_url":     item(cfg.ACMEDirectoryURL, o.ACMEDirectoryURL != ""),
		"acme_email":             item(cfg.ACMEEmail, o.ACMEEmail != ""),
		"acme_http_port":         item(cfg.ACMEHTTPPort, o.ACMEHTTPPort != 0),
		"traefik_image":          item(cfg.TraefikImage, o.TraefikImage != ""),
		"cert_alert_window_days": item(cfg.CertAlertWindowDays, o.CertAlertWindowDays != 0),
		"log_retention_hours":    item(cfg.LogRetentionHours, o.LogRetentionHours != 0),
	}}, nil
}

func (s *Service) SaveSettings(ctx context.Context, a contracts.Actor, _ string, req contracts.UpdateSettingsRequest) (contracts.SettingsView, error) {
	if err := rules.Settings(req.SettingOverrides); err != nil {
		return contracts.SettingsView{}, err
	}
	var next contracts.SettingOverrides
	if !req.Reset {
		stored, _, err := s.store.Settings(ctx, a.TenantID)
		if err != nil {
			return contracts.SettingsView{}, err
		}
		next = rules.MergeSettings(stored, req.SettingOverrides)
	}
	// Stored renewals keep the challenge port they were issued with.
	current, err := s.effective(ctx, a.TenantID)
	if err != nil {
		return contracts.SettingsView{}, err
	}
	if rules.ApplySettings(s.cfg, next).ACMEHTTPPort != current.ACMEHTTPPort {
		issued, err := s.store.HasCertificates(ctx, a.TenantID)
		if err != nil {
			return contracts.SettingsView{}, err
		}
		if issued {
			return contracts.SettingsView{}, sharedErrors.NewConflictError("acme_http_port cannot change while certificates exist")
		}
	}
	if err := s.store.SaveSettings(ctx, a.TenantID, next, req.Version, event(a, contracts.EventSettingsSaved, contracts.SettingsAggregate, a.TenantID)); err != nil {
		return contracts.SettingsView{}, err
	}
	return s.Settings(ctx, a.TenantID)
}

/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DOCKER SETTINGS SERVICE (V.3 role 06)

 1. Role:
    - Reads, replaces and resets the per-tenant Docker settings overrides and resolves effective settings (tenant row over server default) for every engine call.
 2. Invariants:
    - Overrides are validated against the server ceilings before they are stored; PUT replaces all six overrides (omitted means default).
    - Updates and resets are compare-and-swap on the row version (If-Match); the first write needs no If-Match, a first write that sends one is stale.
    - Engine API version, response bound and the endpoint allow-lists are never read from or written to the tenant row. Zero inline comments below this header.
*/
package service

import (
	"context"
	"strings"
	"time"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/domain/rules"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

func (s *DockerService) settingsRow(ctx context.Context, tenant string) (*contracts.DockerSettingsRow, error) {
	if s.settings == nil {
		return nil, nil
	}
	return s.settings.Get(ctx, tenant)
}

func (s *DockerService) settingsReady() error {
	if err := s.ready(); err != nil {
		return err
	}
	if s.settings == nil {
		return sharedErrors.NewDownstreamUnavailableError("docker settings store is not configured")
	}
	return nil
}

func (s *DockerService) GetSettings(ctx context.Context, tenant string) (contracts.DockerSettingsView, error) {
	return dockerTrace(ctx, "GetSettings", "", func(ctx context.Context) (contracts.DockerSettingsView, error) {
		if err := s.settingsReady(); err != nil {
			return contracts.DockerSettingsView{}, err
		}
		row, err := s.settings.Get(ctx, tenant)
		if err != nil {
			return contracts.DockerSettingsView{}, err
		}
		return rules.DockerSettingsViewOf(s.params, row), nil
	})
}

func (s *DockerService) PutSettings(ctx context.Context, who CreateActor, ifMatch string, req contracts.UpdateDockerSettingsRequest) (contracts.DockerSettingsView, error) {
	return dockerTrace(ctx, "PutSettings", "", func(ctx context.Context) (contracts.DockerSettingsView, error) {
		var zero contracts.DockerSettingsView
		if err := s.settingsReady(); err != nil {
			return zero, err
		}
		if err := rules.DockerValidateSettings(req, s.params); err != nil {
			return zero, err
		}
		cur, err := s.settings.Get(ctx, who.TenantID)
		if err != nil {
			return zero, err
		}
		at := s.currentTime().UTC()
		var saved contracts.DockerSettingsRow
		if cur == nil {
			if strings.TrimSpace(ifMatch) != "" {
				return zero, sharedErrors.NewPreconditionFailedError("If-Match does not match current docker settings version")
			}
			saved, err = s.settings.Create(ctx, contracts.DockerSettingsRow{TenantID: who.TenantID, Overrides: req, Version: 1, CreatedAt: at, UpdatedAt: at})
		} else {
			saved, err = s.replaceSettings(ctx, *cur, ifMatch, req, at)
		}
		if err != nil {
			return zero, err
		}
		return rules.DockerSettingsViewOf(s.params, &saved), nil
	})
}

func (s *DockerService) replaceSettings(ctx context.Context, cur contracts.DockerSettingsRow, ifMatch string, req contracts.DockerSettingsOverrides, at time.Time) (contracts.DockerSettingsRow, error) {
	want, err := rules.ParseIfMatchVersion(ifMatch)
	if err != nil {
		return contracts.DockerSettingsRow{}, err
	}
	if want != cur.Version {
		return contracts.DockerSettingsRow{}, sharedErrors.NewPreconditionFailedError("If-Match does not match current docker settings version")
	}
	next := cur
	next.Overrides, next.Version, next.UpdatedAt = req, cur.Version+1, at
	return s.settings.Save(ctx, next, cur.Version)
}

func (s *DockerService) ResetSettings(ctx context.Context, who CreateActor, ifMatch string) error {
	_, err := dockerTrace(ctx, "ResetSettings", "", func(ctx context.Context) (struct{}, error) {
		if err := s.settingsReady(); err != nil {
			return struct{}{}, err
		}
		cur, err := s.settings.Get(ctx, who.TenantID)
		if err != nil || cur == nil {
			return struct{}{}, err
		}
		want, err := rules.ParseIfMatchVersion(ifMatch)
		if err != nil {
			return struct{}{}, err
		}
		if want != cur.Version {
			return struct{}{}, sharedErrors.NewPreconditionFailedError("If-Match does not match current docker settings version")
		}
		return struct{}{}, s.settings.Delete(ctx, who.TenantID, cur.Version)
	})
	return err
}

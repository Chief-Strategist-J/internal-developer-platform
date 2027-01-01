/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IMAGE SECURITY REGISTRY & CATALOG SERVICE (V.3 role 07, OB v4.0)

 1. Role:
    - Implements registry CRUD, OCI /v2/ connectivity testing, credential sealing via secrets port,
    and immutable image catalog queries.
 2. Invariants:
    - Never echoes RegistryCredentials in logs, errors, spans, or DTO responses.
    - Every function <= 30 non-blank lines; <= 5 parameters; zero inline comments below this header.
*/
package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"strings"
	"time"

	"internal-developer-platform/src/features/image-security/internal/contracts"
	"internal-developer-platform/src/features/image-security/internal/domain/rules"
	"internal-developer-platform/src/features/image-security/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

func (s *ImageSecurityService) ConfigureRegistryDependencies(
	regRepo ports.RegistryRepositoryPort,
	oci ports.OCIRegistryPort,
	sec ports.RegistrySecretsPort,
	usage ports.RegistryUsagePort,
	cfg config.ImageSecurityRegistryConfig,
) {
	s.regRepo = regRepo
	s.ociRegistry = oci
	s.regSecrets = sec
	s.regUsage = usage
	s.regCfg = cfg
}

func (s *ImageSecurityService) SetRegistryUsage(usage ports.RegistryUsagePort) {
	s.regUsage = usage
}

func (s *ImageSecurityService) requireRegRepo() error {
	if s.regRepo == nil {
		return sharedErrors.NewInternalError("registry repository is not configured")
	}
	return nil
}

func (s *ImageSecurityService) CreateRegistry(ctx context.Context, tenantID string, req contracts.CreateRegistryRequest) (contracts.Registry, error) {
	return instrument.SpanResult(ctx, "image-security.create_registry.service", func(ctx context.Context) (contracts.Registry, error) {
		if err := s.requireRegRepo(); err != nil {
			return contracts.Registry{}, err
		}
		if err := instrument.Span(ctx, "image-security.rules.validate_create_registry", func(context.Context) error {
			return rules.ValidateCreateRegistry(req, s.regCfg.AllowInsecureLoopback, s.regCfg.AllowedRegistryHosts)
		}); err != nil {
			return contracts.Registry{}, err
		}
		if err := s.enforceRegistryQuota(ctx, tenantID); err != nil {
			return contracts.Registry{}, err
		}
		reg := s.buildNewRegistry(tenantID, req)
		if err := s.sealRegistryCredentials(ctx, &reg, req.Credentials); err != nil {
			return contracts.Registry{}, err
		}
		evt := ports.OutboxEvent{
			ID: newRandomHexID("evt"), AggregateType: "registry", AggregateID: reg.ID,
			EventType: "image_security.registry.created", Payload: map[string]any{"registryId": reg.ID, "name": reg.Name, "type": reg.Type},
		}
		return s.regRepo.CreateRegistry(ctx, reg, evt)
	})
}

func (s *ImageSecurityService) enforceRegistryQuota(ctx context.Context, tenantID string) error {
	if s.regCfg.MaxRegistriesPerTenant <= 0 {
		return nil
	}
	total, err := s.regRepo.CountRegistries(ctx, tenantID)
	if err != nil {
		return err
	}
	if total >= s.regCfg.MaxRegistriesPerTenant {
		return sharedErrors.NewConflictError("tenant registry limit reached")
	}
	return nil
}

func (s *ImageSecurityService) buildNewRegistry(tenantID string, req contracts.CreateRegistryRequest) contracts.Registry {
	now := time.Now().UTC()
	hasCreds := req.Credentials != nil || strings.TrimSpace(req.CredentialRef) != ""
	return contracts.Registry{
		TenantID: tenantID, ID: newRandomHexID("reg"), Name: req.Name,
		Type: req.Type, URL: strings.TrimSpace(req.URL), Namespace: strings.TrimSpace(req.Namespace),
		AuthType: req.AuthType, CredentialRef: strings.TrimSpace(req.CredentialRef),
		HasCredentials: hasCreds, Status: contracts.RegistryStatusUnverified,
		IsDefault: req.IsDefault, Version: 1, CreatedAt: now, UpdatedAt: &now,
	}
}

func (s *ImageSecurityService) sealRegistryCredentials(ctx context.Context, reg *contracts.Registry, creds *contracts.RegistryCredentials) error {
	if creds == nil {
		return nil
	}
	if s.regSecrets == nil {
		return sharedErrors.NewDownstreamUnavailableError("secrets-management bridge is unavailable")
	}
	ref, err := instrument.ClientSpanResult(ctx, "image-security.adapter.registry_secrets.store", func(ctx context.Context) (string, error) {
		return s.regSecrets.StoreRegistrySecret(ctx, reg.TenantID, reg.ID, ports.RegistrySecretPayload{
			Username: creds.Username, Secret: creds.Secret,
		})
	})
	if err != nil {
		return err
	}
	reg.CredentialRef = ref
	reg.HasCredentials = true
	return nil
}

func (s *ImageSecurityService) ListRegistries(ctx context.Context, filter contracts.RegistryListFilter) ([]contracts.Registry, error) {
	return instrument.SpanResult(ctx, "image-security.list_registries.service", func(ctx context.Context) ([]contracts.Registry, error) {
		if err := s.requireRegRepo(); err != nil {
			return nil, err
		}
		if filter.Type != "" && !rules.IsValidRegistryType(contracts.RegistryType(filter.Type)) {
			return nil, sharedErrors.NewValidationError("type filter must be a valid RegistryType").AtQuery("type")
		}
		return s.regRepo.ListRegistries(ctx, filter)
	})
}

func (s *ImageSecurityService) GetRegistry(ctx context.Context, tenantID, registryID string) (contracts.Registry, error) {
	return instrument.SpanResult(ctx, "image-security.get_registry.service", func(ctx context.Context) (contracts.Registry, error) {
		if err := s.requireRegRepo(); err != nil {
			return contracts.Registry{}, err
		}
		if !rules.IsValidRegistryID(registryID) {
			return contracts.Registry{}, sharedErrors.NewValidationError("registryId must match ^reg_[0-9a-f]{26}$").At("registryId")
		}
		return s.regRepo.GetRegistryByID(ctx, tenantID, registryID)
	})
}

func (s *ImageSecurityService) UpdateRegistry(ctx context.Context, tenantID, registryID, ifMatch string, req contracts.UpdateRegistryRequest) (contracts.Registry, error) {
	return instrument.SpanResult(ctx, "image-security.update_registry.service", func(ctx context.Context) (contracts.Registry, error) {
		if err := s.requireRegRepo(); err != nil {
			return contracts.Registry{}, err
		}
		want, err := rules.ParseIfMatchVersion(ifMatch)
		if err != nil {
			return contracts.Registry{}, err
		}
		cur, err := s.GetRegistry(ctx, tenantID, registryID)
		if err != nil {
			return contracts.Registry{}, err
		}
		if want != cur.Version {
			return contracts.Registry{}, sharedErrors.NewPreconditionFailedError("If-Match version does not match current registry version")
		}
		return s.commitRegistryPatch(ctx, cur, req, want)
	})
}

func (s *ImageSecurityService) commitRegistryPatch(ctx context.Context, cur contracts.Registry, req contracts.UpdateRegistryRequest, want int64) (contracts.Registry, error) {
	next, err := instrument.SpanResult(ctx, "image-security.rules.apply_registry_patch", func(context.Context) (contracts.Registry, error) {
		patched, _, patchErr := rules.ApplyRegistryPatch(cur, req, s.regCfg.AllowInsecureLoopback, s.regCfg.AllowedRegistryHosts)
		return patched, patchErr
	})
	if err != nil {
		return contracts.Registry{}, err
	}
	if err := s.sealRegistryCredentials(ctx, &next, req.Credentials); err != nil {
		return contracts.Registry{}, err
	}
	now := time.Now().UTC()
	next.UpdatedAt = &now
	evt := ports.OutboxEvent{
		ID: newRandomHexID("evt"), AggregateType: "registry", AggregateID: next.ID,
		EventType: "image_security.registry.updated", Payload: map[string]any{"registryId": next.ID, "status": next.Status},
	}
	return s.regRepo.UpdateRegistry(ctx, next, want, evt)
}

func (s *ImageSecurityService) DeleteRegistry(ctx context.Context, tenantID, registryID, ifMatch string) error {
	return instrument.Span(ctx, "image-security.delete_registry.service", func(ctx context.Context) error {
		if err := s.requireRegRepo(); err != nil {
			return err
		}
		want, err := rules.ParseIfMatchVersion(ifMatch)
		if err != nil {
			return err
		}
		cur, err := s.GetRegistry(ctx, tenantID, registryID)
		if err != nil {
			return err
		}
		if want != cur.Version {
			return sharedErrors.NewPreconditionFailedError("If-Match version does not match current registry version")
		}
		if err := s.ensureRegistryUnused(ctx, tenantID, registryID); err != nil {
			return err
		}
		evt := ports.OutboxEvent{
			ID: newRandomHexID("evt"), AggregateType: "registry", AggregateID: cur.ID,
			EventType: "image_security.registry.deleted", Payload: map[string]any{"registryId": cur.ID},
		}
		return s.regRepo.DeleteRegistry(ctx, tenantID, registryID, want, evt)
	})
}

func (s *ImageSecurityService) ensureRegistryUnused(ctx context.Context, tenantID, registryID string) error {
	if s.regUsage == nil {
		return nil
	}
	used, err := instrument.ClientSpanResult(ctx, "image-security.adapter.registry_usage.is_referenced", func(ctx context.Context) (bool, error) {
		return s.regUsage.IsRegistryReferenced(ctx, tenantID, registryID)
	})
	if err != nil {
		return err
	}
	if used {
		return sharedErrors.NewConflictError("registry is referenced by active applications or deployments")
	}
	return nil
}

func (s *ImageSecurityService) TestRegistry(ctx context.Context, tenantID, registryID string) (contracts.RegistryTestResult, error) {
	return instrument.SpanResult(ctx, "image-security.test_registry.service", func(ctx context.Context) (contracts.RegistryTestResult, error) {
		if err := s.requireRegRepo(); err != nil {
			return contracts.RegistryTestResult{}, err
		}
		if s.ociRegistry == nil {
			return contracts.RegistryTestResult{}, sharedErrors.NewDownstreamUnavailableError("OCI probe adapter is not configured")
		}
		reg, err := s.GetRegistry(ctx, tenantID, registryID)
		if err != nil {
			return contracts.RegistryTestResult{}, err
		}
		secret, err := s.loadRegistrySecret(ctx, reg)
		if err != nil {
			return contracts.RegistryTestResult{}, err
		}
		res, err := s.ociRegistry.ProbeRegistry(ctx, reg, secret)
		if err != nil {
			return contracts.RegistryTestResult{}, err
		}
		nextStatus := contracts.RegistryStatusFailed
		if res.Reachable && res.Authenticated {
			nextStatus = contracts.RegistryStatusVerified
		}
		if err := s.regRepo.UpdateRegistryTestResult(ctx, tenantID, registryID, nextStatus, res); err != nil {
			return contracts.RegistryTestResult{}, err
		}
		return res, nil
	})
}

func (s *ImageSecurityService) loadRegistrySecret(ctx context.Context, reg contracts.Registry) (*ports.RegistrySecretPayload, error) {
	if reg.AuthType == contracts.RegistryAuthAnonymous || reg.CredentialRef == "" {
		return nil, nil
	}
	if s.regSecrets == nil {
		return nil, sharedErrors.NewDownstreamUnavailableError("secrets-management bridge is unavailable")
	}
	payload, err := instrument.ClientSpanResult(ctx, "image-security.adapter.registry_secrets.read", func(ctx context.Context) (ports.RegistrySecretPayload, error) {
		return s.regSecrets.ReadRegistrySecret(ctx, reg.TenantID, reg.CredentialRef)
	})
	if err != nil {
		return nil, err
	}
	return &payload, nil
}

func (s *ImageSecurityService) ListImages(ctx context.Context, filter contracts.ImageListFilter) ([]contracts.RegistryImage, error) {
	return instrument.SpanResult(ctx, "image-security.list_images.service", func(ctx context.Context) ([]contracts.RegistryImage, error) {
		if err := s.requireRegRepo(); err != nil {
			return nil, err
		}
		if err := validateImageListFilter(filter); err != nil {
			return nil, err
		}
		return s.regRepo.ListImages(ctx, filter)
	})
}

func validateImageListFilter(f contracts.ImageListFilter) error {
	if f.RegistryID != "" && !rules.IsValidRegistryID(f.RegistryID) {
		return sharedErrors.NewValidationError("registryId filter must match ^reg_[0-9a-f]{26}$").AtQuery("registryId")
	}
	if f.AppID != "" && !rules.IsValidAppID(f.AppID) {
		return sharedErrors.NewValidationError("appId filter must match ^app_[0-9a-f]{26}$").AtQuery("appId")
	}
	if f.Digest != "" && !rules.IsValidDigest(f.Digest) {
		return sharedErrors.NewValidationError("digest filter must match ^sha256:[0-9a-f]{64}$").AtQuery("digest")
	}
	return nil
}

func (s *ImageSecurityService) GetImage(ctx context.Context, tenantID, imageID string) (contracts.RegistryImage, error) {
	return instrument.SpanResult(ctx, "image-security.get_image.service", func(ctx context.Context) (contracts.RegistryImage, error) {
		if err := s.requireRegRepo(); err != nil {
			return contracts.RegistryImage{}, err
		}
		if !rules.IsValidImageID(imageID) {
			return contracts.RegistryImage{}, sharedErrors.NewValidationError("imageId must match ^img_[0-9a-f]{26}$")
		}
		return s.regRepo.GetImageByID(ctx, tenantID, imageID)
	})
}

func newRandomHexID(prefix string) string {
	b := make([]byte, 13)
	_, _ = rand.Read(b)
	return prefix + "_" + hex.EncodeToString(b)
}

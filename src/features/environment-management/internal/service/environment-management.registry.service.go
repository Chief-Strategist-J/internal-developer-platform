/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ENVIRONMENT REGISTRY SERVICE (V.3 role 06)

 1. Role:
    - Orchestrates EnvironmentClass, EnvironmentType, Environment, EphemeralPreview,
      CrossEnvFlow, Promotion, and AccessRequest lifecycles against domain rules.
 2. Invariants:
    - Zero inline comments below this header.
*/
package service

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"internal-developer-platform/src/features/environment-management/internal/contracts"
	"internal-developer-platform/src/features/environment-management/internal/domain/rules"
	"internal-developer-platform/src/features/environment-management/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability/instrument"
)

type EnvironmentRegistryService struct {
	repo ports.EnvironmentRegistryRepositoryPort
}

func NewEnvironmentRegistryService(repo ports.EnvironmentRegistryRepositoryPort) *EnvironmentRegistryService {
	return &EnvironmentRegistryService{repo: repo}
}

func (s *EnvironmentRegistryService) UpsertEnvClass(ctx context.Context, c contracts.EnvironmentClass) (contracts.EnvironmentClass, error) {
	now := time.Now().UTC()
	if c.ID == "" {
		c.ID = uuid.NewString()
	}
	if c.CreatedAt.IsZero() {
		c.CreatedAt = now
	}
	if c.EffectiveFrom.IsZero() {
		c.EffectiveFrom = now
	}
	if c.Version <= 0 {
		c.Version = 1
	} else {
		c.Version++
	}
	c.UpdatedAt = now
	if err := s.repo.UpsertEnvClass(ctx, c); err != nil {
		return contracts.EnvironmentClass{}, err
	}
	return c, nil
}

func (s *EnvironmentRegistryService) ListEnvClasses(ctx context.Context) ([]contracts.EnvironmentClass, error) {
	return s.repo.ListEnvClasses(ctx)
}

func (s *EnvironmentRegistryService) UpsertEnvType(ctx context.Context, t contracts.EnvironmentType) (contracts.EnvironmentType, error) {
	if _, err := s.repo.GetEnvClass(ctx, t.ClassRef); err != nil {
		return contracts.EnvironmentType{}, fmt.Errorf("invalid class_ref: %w", err)
	}
	now := time.Now().UTC()
	if t.ID == "" {
		t.ID = uuid.NewString()
	}
	if t.CreatedAt.IsZero() {
		t.CreatedAt = now
	}
	if t.EffectiveFrom.IsZero() {
		t.EffectiveFrom = now
	}
	if t.Version <= 0 {
		t.Version = 1
	} else {
		t.Version++
	}
	t.UpdatedAt = now
	if err := s.repo.UpsertEnvType(ctx, t); err != nil {
		return contracts.EnvironmentType{}, err
	}
	return t, nil
}

func (s *EnvironmentRegistryService) ListEnvTypes(ctx context.Context) ([]contracts.EnvironmentType, error) {
	return s.repo.ListEnvTypes(ctx)
}

func (s *EnvironmentRegistryService) PlanEnvironment(ctx context.Context, req contracts.CreateEnvironmentRequest) (contracts.EnvironmentPlan, error) {
	return instrument.SpanResult(ctx, "environment-management.service.plan", func(ctx context.Context) (contracts.EnvironmentPlan, error) {
		envType, err := s.repo.GetEnvType(ctx, req.TypeRef)
		if err != nil {
			return contracts.EnvironmentPlan{}, err
		}
		envClass, err := s.repo.GetEnvClass(ctx, envType.ClassRef)
		if err != nil {
			return contracts.EnvironmentPlan{}, err
		}
		if err := rules.ValidateRegionsSubset(req.Regions, envClass.AllowedRegions); err != nil {
			return contracts.EnvironmentPlan{}, err
		}
		projectIDs := make(map[string]string, len(req.Regions))
		for _, region := range req.Regions {
			if req.Mode == contracts.EnvironmentModeAdopt && req.ExistingProjectIDs[region] != "" {
				projectIDs[region] = req.ExistingProjectIDs[region]
				continue
			}
			pid, err := rules.GenerateOpaqueProjectID(envClass.Name)
			if err != nil {
				return contracts.EnvironmentPlan{}, err
			}
			projectIDs[region] = pid
		}
		identities := map[string]string{
			"workload": fmt.Sprintf("sa-%s-%s@%s.iam.gserviceaccount.com", req.TenantRef, req.AppRef, projectIDs[req.Regions[0]]),
		}
		return contracts.EnvironmentPlan{
			TenantRef:  req.TenantRef,
			AppRef:     req.AppRef,
			TypeRef:    envType.ID,
			ClassRef:   envClass.ID,
			Regions:    req.Regions,
			ProjectIDs: projectIDs,
			Identities: identities,
			CostBand:   "standard",
		}, nil
	})
}

func (s *EnvironmentRegistryService) CreateOrAdoptEnvironment(ctx context.Context, req contracts.CreateEnvironmentRequest) (contracts.Environment, error) {
	return instrument.SpanResult(ctx, "environment-management.service.create_or_adopt", func(ctx context.Context) (contracts.Environment, error) {
		plan, err := s.PlanEnvironment(ctx, req)
		if err != nil {
			return contracts.Environment{}, err
		}
		for _, pid := range plan.ProjectIDs {
			retired, err := s.repo.IsProjectIDRetired(ctx, pid)
			if err != nil {
				return contracts.Environment{}, err
			}
			if retired {
				return contracts.Environment{}, fmt.Errorf("project ID %s is retired and cannot be reused", pid)
			}
		}
		now := time.Now().UTC()
		state := contracts.EnvironmentStateReady
		var findings []string
		if req.Mode == contracts.EnvironmentModeAdopt {
			state = contracts.EnvironmentStateAdopting
			findings = []string{"quarantine_audit_pending"}
		}
		env := contracts.Environment{
			EnvUID:        uuid.NewString(),
			TenantRef:     req.TenantRef,
			AppRef:        req.AppRef,
			TypeRef:       plan.TypeRef,
			ClassRef:      plan.ClassRef,
			Mode:          req.Mode,
			Regions:       plan.Regions,
			ProjectIDs:    plan.ProjectIDs,
			Identities:    plan.Identities,
			State:         state,
			AuditFindings: findings,
			Version:       1,
			CreatedAt:     now,
			UpdatedAt:     now,
		}
		if err := s.repo.SaveEnvironment(ctx, env); err != nil {
			return contracts.Environment{}, err
		}
		return env, nil
	})
}

func (s *EnvironmentRegistryService) GetEnvironment(ctx context.Context, envUID string) (contracts.Environment, error) {
	return s.repo.GetEnvironment(ctx, envUID)
}

func (s *EnvironmentRegistryService) UpdateEnvironment(ctx context.Context, envUID string, req contracts.UpdateEnvironmentRequest) (contracts.Environment, error) {
	env, err := s.repo.GetEnvironment(ctx, envUID)
	if err != nil {
		return contracts.Environment{}, err
	}
	envClass, err := s.repo.GetEnvClass(ctx, env.ClassRef)
	if err != nil {
		return contracts.Environment{}, err
	}
	if len(req.AddRegions) > 0 {
		if err := rules.ValidateRegionsSubset(req.AddRegions, envClass.AllowedRegions); err != nil {
			return contracts.Environment{}, err
		}
		for _, r := range req.AddRegions {
			if _, exists := env.ProjectIDs[r]; !exists {
				pid, err := rules.GenerateOpaqueProjectID(envClass.Name)
				if err != nil {
					return contracts.Environment{}, err
				}
				env.Regions = append(env.Regions, r)
				env.ProjectIDs[r] = pid
			}
		}
	}
	env.Version++
	env.UpdatedAt = time.Now().UTC()
	if err := s.repo.SaveEnvironment(ctx, env); err != nil {
		return contracts.Environment{}, err
	}
	return env, nil
}

func (s *EnvironmentRegistryService) RetireEnvironment(ctx context.Context, envUID string) (contracts.Environment, error) {
	return instrument.SpanResult(ctx, "environment-management.service.retire", func(ctx context.Context) (contracts.Environment, error) {
		env, err := s.repo.GetEnvironment(ctx, envUID)
		if err != nil {
			return contracts.Environment{}, err
		}
		now := time.Now().UTC()
		for _, pid := range env.ProjectIDs {
			if err := s.repo.RetireProjectID(ctx, pid, now); err != nil {
				return contracts.Environment{}, err
			}
		}
		env.State = contracts.EnvironmentStateRetired
		env.Version++
		env.UpdatedAt = now
		if err := s.repo.SaveEnvironment(ctx, env); err != nil {
			return contracts.Environment{}, err
		}
		return env, nil
	})
}

func (s *EnvironmentRegistryService) CreatePreview(ctx context.Context, req contracts.CreatePreviewRequest) (contracts.EphemeralPreview, error) {
	return instrument.SpanResult(ctx, "environment-management.service.create_preview", func(ctx context.Context) (contracts.EphemeralPreview, error) {
		envType, err := s.repo.GetEnvType(ctx, req.TypeRef)
		if err != nil {
			return contracts.EphemeralPreview{}, err
		}
		envClass, err := s.repo.GetEnvClass(ctx, envType.ClassRef)
		if err != nil {
			return contracts.EphemeralPreview{}, err
		}
		clampedTTL, err := rules.ClampPreviewTTL(req.TTLSeconds, envClass.TTLMaxSeconds)
		if err != nil {
			return contracts.EphemeralPreview{}, err
		}
		env, err := s.CreateOrAdoptEnvironment(ctx, contracts.CreateEnvironmentRequest{
			TenantRef: req.TenantRef,
			AppRef:    req.AppRef,
			TypeRef:   req.TypeRef,
			Mode:      contracts.EnvironmentModeCreate,
			Regions:   envClass.AllowedRegions[:1],
		})
		if err != nil {
			return contracts.EphemeralPreview{}, err
		}
		now := time.Now().UTC()
		reapAt := now.Add(time.Duration(clampedTTL) * time.Second)
		env.ReapAt = &reapAt
		if err := s.repo.SaveEnvironment(ctx, env); err != nil {
			return contracts.EphemeralPreview{}, err
		}
		preview := contracts.EphemeralPreview{
			ID:         uuid.NewString(),
			TenantRef:  req.TenantRef,
			AppRef:     req.AppRef,
			PRRef:      req.PRRef,
			EnvUID:     env.EnvUID,
			TTLSeconds: clampedTTL,
			ReapAt:     reapAt,
			State:      contracts.EnvironmentStateReady,
			CreatedAt:  now,
			UpdatedAt:  now,
		}
		if err := s.repo.SavePreview(ctx, preview); err != nil {
			return contracts.EphemeralPreview{}, err
		}
		return preview, nil
	})
}

func (s *EnvironmentRegistryService) ExtendPreview(ctx context.Context, id string, req contracts.ExtendPreviewRequest) (contracts.EphemeralPreview, error) {
	preview, err := s.repo.GetPreview(ctx, id)
	if err != nil {
		return contracts.EphemeralPreview{}, err
	}
	env, err := s.repo.GetEnvironment(ctx, preview.EnvUID)
	if err != nil {
		return contracts.EphemeralPreview{}, err
	}
	envClass, err := s.repo.GetEnvClass(ctx, env.ClassRef)
	if err != nil {
		return contracts.EphemeralPreview{}, err
	}
	nextReap, err := rules.ValidatePreviewExtension(preview, req.AdditionalSeconds, envClass.TTLMaxSeconds)
	if err != nil {
		return contracts.EphemeralPreview{}, err
	}
	preview.ReapAt = nextReap
	preview.UpdatedAt = time.Now().UTC()
	if err := s.repo.SavePreview(ctx, preview); err != nil {
		return contracts.EphemeralPreview{}, err
	}
	return preview, nil
}

func (s *EnvironmentRegistryService) DeletePreview(ctx context.Context, id string) (contracts.EphemeralPreview, error) {
	preview, err := s.repo.GetPreview(ctx, id)
	if err != nil {
		return contracts.EphemeralPreview{}, err
	}
	if _, err := s.RetireEnvironment(ctx, preview.EnvUID); err != nil {
		return contracts.EphemeralPreview{}, err
	}
	preview.State = contracts.EnvironmentStateRetired
	preview.UpdatedAt = time.Now().UTC()
	if err := s.repo.SavePreview(ctx, preview); err != nil {
		return contracts.EphemeralPreview{}, err
	}
	return preview, nil
}

func (s *EnvironmentRegistryService) ReapExpiredPreviews(ctx context.Context, now time.Time) (int, error) {
	return instrument.SpanResult(ctx, "environment-management.service.reap_previews", func(ctx context.Context) (int, error) {
		expired, err := s.repo.ListExpiredPreviews(ctx, now)
		if err != nil {
			return 0, err
		}
		reaped := 0
		for _, p := range expired {
			if _, err := s.DeletePreview(ctx, p.ID); err != nil {
				return reaped, err
			}
			reaped++
		}
		return reaped, nil
	})
}

func (s *EnvironmentRegistryService) CreateFlow(ctx context.Context, req contracts.CreateFlowRequest) (contracts.CrossEnvFlow, error) {
	return instrument.SpanResult(ctx, "environment-management.service.create_flow", func(ctx context.Context) (contracts.CrossEnvFlow, error) {
		srcEnv, err := s.repo.GetEnvironment(ctx, req.SourceEnv)
		if err != nil {
			return contracts.CrossEnvFlow{}, err
		}
		tgtEnv, err := s.repo.GetEnvironment(ctx, req.TargetEnv)
		if err != nil {
			return contracts.CrossEnvFlow{}, err
		}
		srcClass, err := s.repo.GetEnvClass(ctx, srcEnv.ClassRef)
		if err != nil {
			return contracts.CrossEnvFlow{}, err
		}
		tgtClass, err := s.repo.GetEnvClass(ctx, tgtEnv.ClassRef)
		if err != nil {
			return contracts.CrossEnvFlow{}, err
		}
		if err := rules.ValidateFlowCreation(srcClass.Name, tgtClass.Name, req); err != nil {
			return contracts.CrossEnvFlow{}, err
		}
		now := time.Now().UTC()
		flow := contracts.CrossEnvFlow{
			ID:         uuid.NewString(),
			SourceEnv:  req.SourceEnv,
			TargetEnv:  req.TargetEnv,
			Kind:       req.Kind,
			Services:   req.Services,
			Methods:    req.Methods,
			Identities: req.Identities,
			Direction:  req.Direction,
			State:      contracts.FlowStatePendingApproval,
			ExpiresAt:  now.Add(time.Duration(req.TTLSeconds) * time.Second),
			CreatedAt:  now,
			UpdatedAt:  now,
		}
		if err := s.repo.SaveFlow(ctx, flow); err != nil {
			return contracts.CrossEnvFlow{}, err
		}
		return flow, nil
	})
}

func (s *EnvironmentRegistryService) ApproveFlow(ctx context.Context, id string, req contracts.ApproveFlowRequest) (contracts.CrossEnvFlow, error) {
	flow, err := s.repo.GetFlow(ctx, id)
	if err != nil {
		return contracts.CrossEnvFlow{}, err
	}
	now := time.Now().UTC()
	flow.State = contracts.FlowStateActive
	flow.Approver = req.Approver
	flow.ApprovedAt = &now
	flow.UpdatedAt = now
	if err := s.repo.SaveFlow(ctx, flow); err != nil {
		return contracts.CrossEnvFlow{}, err
	}
	return flow, nil
}

func (s *EnvironmentRegistryService) RevokeFlow(ctx context.Context, id string) (contracts.CrossEnvFlow, error) {
	flow, err := s.repo.GetFlow(ctx, id)
	if err != nil {
		return contracts.CrossEnvFlow{}, err
	}
	flow.State = contracts.FlowStateRevoked
	flow.UpdatedAt = time.Now().UTC()
	if err := s.repo.SaveFlow(ctx, flow); err != nil {
		return contracts.CrossEnvFlow{}, err
	}
	return flow, nil
}

func (s *EnvironmentRegistryService) ListFlows(ctx context.Context, envUID string) ([]contracts.CrossEnvFlow, error) {
	return s.repo.ListFlowsByEnv(ctx, envUID)
}

func (s *EnvironmentRegistryService) CreatePromotion(ctx context.Context, targetEnvUID string, req contracts.CreatePromotionRequest) (contracts.Promotion, error) {
	return instrument.SpanResult(ctx, "environment-management.service.create_promotion", func(ctx context.Context) (contracts.Promotion, error) {
		tgtEnv, err := s.repo.GetEnvironment(ctx, targetEnvUID)
		if err != nil {
			return contracts.Promotion{}, err
		}
		srcEnv, err := s.repo.GetEnvironment(ctx, req.SourceEnv)
		if err != nil {
			return contracts.Promotion{}, err
		}
		tgtType, err := s.repo.GetEnvType(ctx, tgtEnv.TypeRef)
		if err != nil {
			return contracts.Promotion{}, err
		}
		srcType, err := s.repo.GetEnvType(ctx, srcEnv.TypeRef)
		if err != nil {
			return contracts.Promotion{}, err
		}
		if err := rules.ValidatePromotionCreation(srcType.Name, tgtType, req); err != nil {
			return contracts.Promotion{}, err
		}
		now := time.Now().UTC()
		promo := contracts.Promotion{
			ID:            uuid.NewString(),
			TargetEnv:     targetEnvUID,
			SourceEnv:     req.SourceEnv,
			Digest:        req.Digest,
			PlanHash:      req.PlanHash,
			Requester:     req.Requester,
			State:         contracts.PromotionStatePendingApproval,
			GatesStatus:   map[string]string{"digest_verified": "passed"},
			RolloutStatus: "PENDING",
			CreatedAt:     now,
			UpdatedAt:     now,
		}
		if err := s.repo.SavePromotion(ctx, promo); err != nil {
			return contracts.Promotion{}, err
		}
		return promo, nil
	})
}

func (s *EnvironmentRegistryService) ApprovePromotion(ctx context.Context, id string, req contracts.ApprovePromotionRequest) (contracts.Promotion, error) {
	promo, err := s.repo.GetPromotion(ctx, id)
	if err != nil {
		return contracts.Promotion{}, err
	}
	if err := rules.ValidatePromotionApproval(promo, req); err != nil {
		return contracts.Promotion{}, err
	}
	promo.Approver = req.Approver
	promo.State = contracts.PromotionStateApproved
	promo.RolloutStatus = "READY"
	promo.UpdatedAt = time.Now().UTC()
	if err := s.repo.SavePromotion(ctx, promo); err != nil {
		return contracts.Promotion{}, err
	}
	return promo, nil
}

func (s *EnvironmentRegistryService) GetPromotion(ctx context.Context, id string) (contracts.Promotion, error) {
	return s.repo.GetPromotion(ctx, id)
}

func (s *EnvironmentRegistryService) CreateAccessRequest(ctx context.Context, envUID string, req contracts.CreateAccessRequest) (contracts.AccessRequest, error) {
	return instrument.SpanResult(ctx, "environment-management.service.create_access_request", func(ctx context.Context) (contracts.AccessRequest, error) {
		if _, err := s.repo.GetEnvironment(ctx, envUID); err != nil {
			return contracts.AccessRequest{}, err
		}
		if err := rules.ValidateAccessRequest(req, 14400); err != nil {
			return contracts.AccessRequest{}, err
		}
		now := time.Now().UTC()
		grant := contracts.AccessRequest{
			ID:              uuid.NewString(),
			EnvUID:          envUID,
			Requester:       req.Requester,
			Role:            req.Role,
			Justification:   req.Justification,
			DurationSeconds: req.DurationSeconds,
			State:           contracts.AccessGrantStateActive,
			ExpiresAt:       now.Add(time.Duration(req.DurationSeconds) * time.Second),
			CreatedAt:       now,
			UpdatedAt:       now,
		}
		if err := s.repo.SaveAccessRequest(ctx, grant); err != nil {
			return contracts.AccessRequest{}, err
		}
		return grant, nil
	})
}

func (s *EnvironmentRegistryService) ListAccessGrants(ctx context.Context, envUID string) ([]contracts.AccessRequest, error) {
	return s.repo.ListAccessRequestsByEnv(ctx, envUID)
}

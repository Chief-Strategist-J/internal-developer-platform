/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INFRASTRUCTURE AS CODE SERVICE (V.3 role 06)

1. Purpose:
   - Orchestrates run creation (step 1 VALIDATE), dry-run planning, approval, cancellation and reads over the rules, machine,
     workflow, repository and outbound ports. Long-running progress (steps 2-8) lives in the pipeline sub-service.
2. Invariants:
   - Tenant, requester and approver come ONLY from the verified Principal passed by the handler; an empty or foreign principal is refused.
   - Every by-id read is scoped to the principal tenant (404 on mismatch); lists are scoped to the principal tenant.
   - State change and outbox event commit in one repository call; dependency failures surface as typed PortErrors, never raw errors.
   - No goroutines, no clock reads, no environment access: time and ids are injected.
   - Zero inline comments below this header.
*/

package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"go.opentelemetry.io/otel/attribute"
	"strings"
	"time"

	"internal-developer-platform/src/features/infrastructure-as-code/internal/contracts"
	"internal-developer-platform/src/features/infrastructure-as-code/internal/domain/machines"
	"internal-developer-platform/src/features/infrastructure-as-code/internal/domain/rules"
	"internal-developer-platform/src/features/infrastructure-as-code/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability/instrument"
	sharederrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/kernel"
)

const (
	prefixRun      = "iacrun_"
	prefixResource = "iacres_"
	prefixSavings  = "iacsav_"
	prefixDrift    = "iacdrf_"
	prefixEvent    = "iacevt_"
)

type ServiceDeps struct {
	Repo            ports.RepositoryPort
	Engine          ports.EnginePort
	Pricing         ports.PricingPort
	SCM             ports.SCMPort
	State           ports.StatePort
	Publish         ports.PublisherPort
	ProgRepo        ports.ProgramRepositoryPort
	ConnVerifier    ports.CloudConnectionVerifierPort
	Inventory       ports.CloudInventoryPort
	Access          ports.ConnectorAccessPort
	Secrets         ports.ConnectorSecretPort
	PlanPolicyCheck ports.TFPlanPolicyCheckPort
	Policy          contracts.Policy
	Now             func() time.Time
	NewID           func(prefix string) string
	Setup           []string
}

type InfrastructureAsCodeService struct {
	deps ServiceDeps
}

func NewInfrastructureAsCodeService(deps ServiceDeps) *InfrastructureAsCodeService {
	return &InfrastructureAsCodeService{deps: deps}
}

func (s *InfrastructureAsCodeService) SetPlanPolicyCheckPort(p ports.TFPlanPolicyCheckPort) {
	s.deps.PlanPolicyCheck = p
}

func (s *InfrastructureAsCodeService) Policy() contracts.Policy {
	return s.deps.Policy
}

func requirePrincipal(who contracts.Principal) error {
	if strings.TrimSpace(who.ID) == "" || strings.TrimSpace(who.TenantID) == "" {
		return sharederrors.NewUnauthorizedError("a verified principal with tenant is required")
	}
	return nil
}

func translate(err error) error {
	var appErr *sharederrors.ApplicationError
	var portErr *kernel.PortError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &appErr), errors.As(err, &portErr):
		return err
	case errors.Is(err, contracts.ErrNotFound):
		return sharederrors.NewNotFoundError("requested resource was not found")
	case errors.Is(err, contracts.ErrConflict), errors.Is(err, contracts.ErrVersion):
		return sharederrors.NewConflictError("the resource changed concurrently or the request conflicts with an earlier one")
	}
	return sharederrors.NewInternalError("internal error", err)
}

func (s *InfrastructureAsCodeService) newEvent(tenant, aggregate, eventType string, extra map[string]any) contracts.OutboxEvent {
	payload := map[string]any{"tenantId": tenant, "aggregateId": aggregate, "type": eventType}
	for k, v := range extra {
		payload[k] = v
	}
	raw := contracts.MarshalJSONBytes(payload)
	return contracts.OutboxEvent{ID: s.deps.NewID(prefixEvent), TenantID: tenant, AggregateID: aggregate, EventType: eventType, Payload: raw, OccurredAt: s.deps.Now()}
}

func (s *InfrastructureAsCodeService) keyedEvent(tenant, aggregate, eventType, id string, extra map[string]any) contracts.OutboxEvent {
	ev := s.newEvent(tenant, aggregate, eventType, extra)
	ev.ID = id
	return ev
}

func (s *InfrastructureAsCodeService) transitionEvent(run contracts.Run, reason string) *contracts.OutboxEvent {
	ev := s.newEvent(run.TenantID, run.PublicID, contracts.EventRunTransition, map[string]any{"status": run.Status, "reason": reason, "stackKey": run.StackKey})
	return &ev
}

func ruled(ctx context.Context, table string, fn func() error) error {
	return instrument.SpanWithDepth(ctx, contracts.SpanRulesPrefix+table, instrument.D2, func(context.Context) error {
		return fn()
	})
}

func (s *InfrastructureAsCodeService) move(ctx context.Context, run contracts.Run, to, reason string) (contracts.Run, error) {
	var next contracts.Run
	err := instrument.SpanWithDepth(ctx, contracts.SpanMachineTransit, instrument.D2, func(context.Context) (err error) {
		next, err = machines.Transition(run, to, reason, s.deps.Now())
		return err
	}, attribute.String(contracts.AttrFromStatus, run.Status), attribute.String(contracts.AttrRunStatus, to))
	if err != nil {
		return run, translate(err)
	}
	if err = s.deps.Repo.SaveRun(ctx, next, s.transitionEvent(next, reason)); err != nil {
		return run, translate(err)
	}
	next.Version++
	return next, nil
}

func hashRequest(parts ...any) string {
	raw := contracts.MarshalJSONBytes(parts)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func (s *InfrastructureAsCodeService) GetRun(ctx context.Context, who contracts.Principal, publicID string) (contracts.Run, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"get_run", func(ctx context.Context) (contracts.Run, error) {
		return s.getRun(ctx, who, publicID)
	})
}

func (s *InfrastructureAsCodeService) getRun(ctx context.Context, who contracts.Principal, publicID string) (contracts.Run, error) {
	if err := requirePrincipal(who); err != nil {
		return contracts.Run{}, err
	}
	run, err := s.deps.Repo.GetRun(ctx, who.TenantID, publicID)
	return run, translate(err)
}

func (s *InfrastructureAsCodeService) ListRuns(ctx context.Context, who contracts.Principal, f contracts.RunFilter) ([]contracts.Run, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"list_runs", func(ctx context.Context) ([]contracts.Run, error) {
		return s.listRuns(ctx, who, f)
	})
}

func (s *InfrastructureAsCodeService) listRuns(ctx context.Context, who contracts.Principal, f contracts.RunFilter) ([]contracts.Run, error) {
	if err := requirePrincipal(who); err != nil {
		return nil, err
	}
	runs, err := s.deps.Repo.ListRuns(ctx, who.TenantID, f)
	return runs, translate(err)
}

func (s *InfrastructureAsCodeService) Approve(ctx context.Context, who contracts.Principal, publicID, planHash string) (contracts.Run, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"approve", func(ctx context.Context) (contracts.Run, error) {
		return s.approve(ctx, who, publicID, planHash)
	})
}

func (s *InfrastructureAsCodeService) approve(ctx context.Context, who contracts.Principal, publicID, planHash string) (contracts.Run, error) {
	if err := requirePrincipal(who); err != nil {
		return contracts.Run{}, err
	}
	run, err := s.deps.Repo.GetRun(ctx, who.TenantID, publicID)
	if err != nil {
		return run, translate(err)
	}
	var approved contracts.Run
	err = ruled(ctx, "approval", func() (err error) {
		approved, err = rules.ApplyApproval(s.deps.Policy, run, who, planHash, s.deps.Now())
		return err
	})
	if err != nil {
		return run, err
	}
	if !rules.ApprovalsSatisfied(approved) {
		return s.saveApproval(ctx, approved)
	}
	return s.move(ctx, approved, contracts.StatusApproved, "all required approvals recorded")
}

func (s *InfrastructureAsCodeService) saveApproval(ctx context.Context, run contracts.Run) (contracts.Run, error) {
	run.UpdatedAt = s.deps.Now()
	if err := s.deps.Repo.SaveRun(ctx, run, s.transitionEvent(run, "approval recorded")); err != nil {
		return run, translate(err)
	}
	run.Version++
	return run, nil
}

func (s *InfrastructureAsCodeService) Cancel(ctx context.Context, who contracts.Principal, publicID, reason string) (contracts.Run, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"cancel", func(ctx context.Context) (contracts.Run, error) {
		return s.cancel(ctx, who, publicID, reason)
	})
}

func (s *InfrastructureAsCodeService) cancel(ctx context.Context, who contracts.Principal, publicID, reason string) (contracts.Run, error) {
	if err := requirePrincipal(who); err != nil {
		return contracts.Run{}, err
	}
	run, err := s.deps.Repo.GetRun(ctx, who.TenantID, publicID)
	if err != nil {
		return run, translate(err)
	}
	if who.ID != run.RequesterID && !rules.HasRole(who, s.deps.Policy.SettingsRole) {
		return run, sharederrors.NewForbiddenError("only the requester or the settings administrator may cancel a run")
	}
	if !machines.Cancellable(run.Status) {
		return run, sharederrors.NewConflictError("a run can only be cancelled before apply starts")
	}
	next, err := s.move(ctx, run, contracts.StatusCancelled, "cancelled: "+reason)
	if err != nil {
		return run, err
	}
	return next, translate(s.deps.Repo.Unlock(ctx, next.TenantID, next.StackKey, next.PublicID))
}

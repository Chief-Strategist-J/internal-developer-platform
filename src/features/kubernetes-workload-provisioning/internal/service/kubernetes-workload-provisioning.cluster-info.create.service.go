/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CLUSTER INFORMATION CREATE OPERATIONS (V.3 role 15)

 1. Role:
    - Namespace and persistent volume claim creation: validate, server-side dry run, apply, audit.
 2. Invariants:
    - The tenant label on a created namespace comes from the principal, never from the body.
    - Zero inline comments below this header.
*/
package service

import (
	"context"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/domain/rules"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

type CreateActor struct {
	TenantID      string
	ActorID       string
	ClusterID     string
	TraceID       string
	RequestID     string
	CorrelationID string
	CausationID   string
	DryRun        bool
}

func (s *ClusterInfoService) writeGuard() error {
	if err := s.guard(); err != nil {
		return err
	}
	if s.writer == nil {
		return sharedErrors.NewDownstreamUnavailableError("cluster writes are not available")
	}
	return nil
}

func (s *ClusterInfoService) CreateNamespace(ctx context.Context, who CreateActor, req contracts.CreateNamespaceRequest) (contracts.CreateResult, error) {
	return traceOp(ctx, "CreateNamespace", func(ctx context.Context) (contracts.CreateResult, error) {
		return s.createNamespace(ctx, who, req)
	})
}

func (s *ClusterInfoService) createNamespace(ctx context.Context, who CreateActor, req contracts.CreateNamespaceRequest) (contracts.CreateResult, error) {
	if err := s.writeGuard(); err != nil {
		return contracts.CreateResult{}, err
	}
	preset, err := rules.ClusterValidateNamespace(req, s.params)
	if err != nil {
		return contracts.CreateResult{}, err
	}
	if err = s.checkNamespaceCap(ctx, who.TenantID); err != nil {
		return contracts.CreateResult{}, err
	}
	labels := mergeSafeNamespaceLabels(req.Labels, s.params, who.TenantID)
	spec := contracts.NamespaceCreateSpec{
		Name: req.Name, QuotaName: s.params.QuotaName, Quota: preset,
		Labels: labels, Annotations: copyStringMap(req.Annotations),
	}
	result, err := s.applyCreate(ctx, who, applyPlan{kind: contracts.KindNamespace, name: req.Name, action: contracts.AuditActionCreateNS}, func(dry bool) error {
		return s.writer.CreateNamespace(ctx, spec, dry)
	})
	if sharedErrors.IsConflictError(err) {
		return result, sharedErrors.NewValidationError(contracts.MsgNamespaceReserved)
	}
	if err == nil && result.Created {
		clusterID := firstNonBlank(who.ClusterID, contracts.ClusterIDDefault)
		s.emitClusterEvent(ctx, who, eventSpec{Type: contracts.EventTypeNamespaceCreated, Aggregate: contracts.EventAggNamespace, AggID: clusterID + "/" + req.Name, Action: contracts.AuditActionCreateNS, ClusterID: clusterID, Extra: namespaceCreatedExtra(req)})
	}
	return result, err
}

func (s *ClusterInfoService) checkNamespaceCap(ctx context.Context, tenant string) error {
	if tenant == "" {
		return sharedErrors.NewUnauthorizedError("authenticated tenant principal is required")
	}
	page, err := s.reader.TenantNamespaces(ctx, tenant)
	if err != nil {
		return err
	}
	if page.Truncated || len(page.Items) >= s.params.MaxNamespaces {
		return sharedErrors.NewPlanLimitReachedError(contracts.RuleNamespaceCap, "namespace limit reached for this tenant")
	}
	return nil
}

func (s *ClusterInfoService) CreateClaim(ctx context.Context, who CreateActor, req contracts.CreateClaimRequest) (contracts.CreateResult, error) {
	return traceOp(ctx, "CreateClaim", func(ctx context.Context) (contracts.CreateResult, error) {
		return s.createClaim(ctx, who, req)
	})
}

func (s *ClusterInfoService) createClaim(ctx context.Context, who CreateActor, req contracts.CreateClaimRequest) (contracts.CreateResult, error) {
	if err := s.writeGuard(); err != nil {
		return contracts.CreateResult{}, err
	}
	if _, err := s.scope(ctx, who.TenantID, req.Namespace); err != nil {
		return contracts.CreateResult{}, err
	}
	classes, err := s.storageClassPage(ctx)
	if err != nil {
		return contracts.CreateResult{}, err
	}
	if err = rules.ClusterValidateClaim(req, s.params, classNames(classes.Items)); err != nil {
		return contracts.CreateResult{}, err
	}
	plan := applyPlan{kind: "PersistentVolumeClaim", namespace: req.Namespace, name: req.Name, action: contracts.AuditActionCreatePVC}
	return s.applyCreate(ctx, who, plan, func(dry bool) error { return s.writer.CreateClaim(ctx, req, dry) })
}

func classNames(items []contracts.StorageClassInfo) []string {
	out := make([]string, 0, len(items))
	for _, sc := range items {
		out = append(out, sc.Name)
	}
	return out
}

type applyPlan struct {
	kind      string
	namespace string
	name      string
	action    string
}

func (s *ClusterInfoService) applyCreate(ctx context.Context, who CreateActor, plan applyPlan, do func(dryRun bool) error) (contracts.CreateResult, error) {
	result := contracts.CreateResult{Kind: plan.kind, Namespace: plan.namespace, Name: plan.name, DryRun: who.DryRun}
	err := instrument.Span(ctx, contracts.SpanClusterInfoPrefix+plan.action, func(context.Context) error {
		if err := do(true); err != nil {
			return err
		}
		if who.DryRun {
			return nil
		}
		if err := do(false); err != nil {
			return err
		}
		result.Created = true
		return nil
	})
	if err == nil {
		s.invalidate(who.TenantID)
	}
	s.recordAudit(ctx, who, plan, err == nil)
	return result, err
}

func (s *ClusterInfoService) recordAudit(ctx context.Context, who CreateActor, plan applyPlan, ok bool) {
	if s.audit == nil || !ok {
		return
	}
	s.audit.Record(ctx, contracts.ClusterAuditEntry{
		TenantID: who.TenantID, ActorID: who.ActorID, Action: plan.action, Target: plan.namespace + "/" + plan.name, DryRun: who.DryRun, At: s.currentTime(),
	})
}

func mergeSafeNamespaceLabels(in map[string]string, p contracts.ClusterInfoParams, tenant string) map[string]string {
	out := copyStringMap(in)
	if out == nil {
		out = map[string]string{}
	}
	delete(out, p.LegacyTenantLabel)
	out[p.TenantLabelKey] = tenant
	out[contracts.LabelManagedBy] = contracts.ManagedByValue
	return out
}

func copyStringMap(in map[string]string) map[string]string {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

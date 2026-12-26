/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INFRASTRUCTURE AS CODE DRIFT AND SWEEPER SUB-SERVICE (V.3 role 06, Invariant B)

1. Purpose:
   - Scheduled read-only drift scans with writer attribution and classification, unmanaged-resource findings,
     finding resolution (codify, revert, import), TTL expiry runs for non-data resources and stuck-lock alerts.
2. Invariants:
   - Unknown-principal drift freezes the stack and pages security; data-bearing drift is never auto-reverted.
   - Locks are never force-released here: a stuck lock only pages the platform (IAC-13).
   - TTL expiry only creates a normal destroy run for non-data resources; it never applies anything itself.
   - Zero inline comments below this header.
*/

package service

import (
	"context"
	"errors"
	"strings"
	"time"

	"internal-developer-platform/src/features/infrastructure-as-code/internal/contracts"
	"internal-developer-platform/src/features/infrastructure-as-code/internal/domain/rules"
	"internal-developer-platform/src/infra/observability/instrument"
	sharederrors "internal-developer-platform/src/shared/errors"
)

const (
	sweeperPrincipal = "system:iac-sweeper"
	kindReadonly     = "readonly"
	stackKeyParts    = 4
	idSuffixLen      = 24
)

func (s *InfrastructureAsCodeService) ListDrift(ctx context.Context, who contracts.Principal, stackKey string, page contracts.PageAfter) ([]contracts.DriftFinding, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"list_drift", func(ctx context.Context) ([]contracts.DriftFinding, error) {
		return s.listDrift(ctx, who, stackKey, page)
	})
}

func (s *InfrastructureAsCodeService) listDrift(ctx context.Context, who contracts.Principal, stackKey string, page contracts.PageAfter) ([]contracts.DriftFinding, error) {
	if err := requirePrincipal(who); err != nil {
		return nil, err
	}
	items, err := s.deps.Repo.ListDrift(ctx, who.TenantID, stackKey, page)
	return items, translate(err)
}

func (s *InfrastructureAsCodeService) ResolveDrift(ctx context.Context, who contracts.Principal, id, action string) (contracts.DriftFinding, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"resolve_drift", func(ctx context.Context) (contracts.DriftFinding, error) {
		return s.resolveDrift(ctx, who, id, action)
	})
}

func (s *InfrastructureAsCodeService) resolveDrift(ctx context.Context, who contracts.Principal, id, action string) (contracts.DriftFinding, error) {
	if err := requirePrincipal(who); err != nil {
		return contracts.DriftFinding{}, err
	}
	f, err := s.deps.Repo.GetDrift(ctx, who.TenantID, id)
	if err != nil {
		return f, translate(err)
	}
	if err = ruled(ctx, "drift_resolution", func() error { return rules.ResolveAllowed(s.deps.Policy, f, action, who) }); err != nil {
		return f, err
	}
	if action == contracts.ResolveRevert {
		if err = s.revertRun(ctx, who, f); err != nil {
			return f, err
		}
	}
	f.Status, f.Resolution, f.ResolvedBy = contracts.DriftResolved, action, who.ID
	ev := s.newEvent(who.TenantID, f.PublicID, contracts.EventDrift, map[string]any{"resolution": action, "actor": who.ID})
	return f, translate(s.deps.Repo.SaveDrift(ctx, f, &ev))
}

func (s *InfrastructureAsCodeService) revertRun(ctx context.Context, who contracts.Principal, f contracts.DriftFinding) error {
	items, err := s.deps.Repo.ListResources(ctx, who.TenantID, contracts.ResourceFilter{}, contracts.PageAfter{})
	if err != nil {
		return translate(err)
	}
	module := strings.SplitN(f.Address, ".", 2)[0]
	for _, res := range items {
		if res.StackKey == f.StackKey && res.Module == module && res.Status == contracts.ResourceActive {
			run, rErr := s.resourceRun(ctx, who, res, contracts.OpUpdate)
			if rErr != nil {
				return rErr
			}
			run.IdempotencyKey, run.RequestHash, run.SourceRef = "iac-drift-revert:"+who.TenantID+":"+f.PublicID, hashRequest(f.PublicID), f.PublicID
			_, rErr = s.persistNew(ctx, run)
			return rErr
		}
	}
	return sharederrors.NewConflictError("no managed resource matches this drift finding")
}

func stackParts(key string) (cloud, tenant, env, kind string, ok bool) {
	p := strings.Split(key, "/")
	if len(p) != stackKeyParts {
		return "", "", "", "", false
	}
	return p[0], p[1], p[2], p[3], true
}

func (s *InfrastructureAsCodeService) readonlyIdentity(st contracts.Stack) (contracts.RunnerIdentity, bool) {
	cloud, tenant, env, kind, ok := stackParts(st.Key)
	class, known := s.deps.Policy.EnvClasses[env]
	if !ok || !known {
		return contracts.RunnerIdentity{}, false
	}
	engine, err := rules.EngineFor(s.deps.Policy, kind)
	if err != nil {
		return contracts.RunnerIdentity{}, false
	}
	run := contracts.Run{PublicID: "drift-" + s.deps.NewID(""), TenantID: tenant, Cloud: cloud, Env: env, EnvClass: class, StackKind: kindReadonly}
	id := rules.ResolveIdentity(s.deps.Policy, run)
	id.Engine = engine
	return id, true
}

func driftID(tenant, stack, address string) string {
	return prefixDrift + hashRequest(tenant, stack, address)[:idSuffixLen]
}

func (s *InfrastructureAsCodeService) recordFinding(ctx context.Context, st contracts.Stack, f contracts.DriftFinding) error {
	f.PublicID, f.ID, f.TenantID, f.StackKey = driftID(st.TenantID, st.Key, f.Address), driftID(st.TenantID, st.Key, f.Address), st.TenantID, st.Key
	_, err := s.deps.Repo.GetDrift(ctx, st.TenantID, f.PublicID)
	if err == nil {
		return nil
	}
	if !errors.Is(err, contracts.ErrNotFound) {
		return translate(err)
	}
	f.Status, f.CreatedAt = contracts.DriftOpen, s.deps.Now()
	ev := s.newEvent(st.TenantID, f.PublicID, contracts.EventDrift, map[string]any{"treatment": f.Treatment, "stackKey": st.Key})
	return translate(s.deps.Repo.SaveDrift(ctx, f, &ev))
}

func (s *InfrastructureAsCodeService) scanStack(ctx context.Context, st contracts.Stack) error {
	id, ok := s.readonlyIdentity(st)
	if !ok {
		return nil
	}
	scan, err := s.deps.Engine.Drift(ctx, st.TenantID, st.Key, id)
	if err != nil {
		return err
	}
	now := s.deps.Now()
	pageErr, err := s.recordDrift(ctx, &st, scan.Changes, now)
	if err != nil {
		return err
	}
	if err = s.recordUnmanaged(ctx, st, scan.Unmanaged, now); err != nil {
		return err
	}
	return pageErr
}

func (s *InfrastructureAsCodeService) recordDrift(ctx context.Context, st *contracts.Stack, changes []contracts.DriftChange, now time.Time) (error, error) {
	var pageErr error
	for _, c := range changes {
		var treat string
		var due time.Time
		if err := ruled(ctx, "drift_classification", func() error {
			treat, due = rules.ClassifyDrift(s.deps.Policy, c, now)
			return nil
		}); err != nil {
			return nil, err
		}
		f := contracts.DriftFinding{Kind: contracts.DriftDrifted, Address: c.Address, Writer: c.WriterKind, WriterPrincipal: c.WriterPrincipal, Security: c.Security, DataBearing: c.DataBearing, Treatment: treat, DueAt: due}
		if err := s.recordFinding(ctx, *st, f); err != nil {
			return nil, err
		}
		if treat == rules.TreatFreeze {
			st.Status = contracts.StackFrozen
			if aErr := s.deps.Repo.AppendOutbox(ctx, s.newEvent(st.TenantID, st.Key, contracts.EventPageSecurity, map[string]any{"reason": "unknown principal changed a resource", "address": c.Address})); aErr != nil && pageErr == nil {
				pageErr = translate(aErr)
			}
		}
	}
	return pageErr, nil
}

func (s *InfrastructureAsCodeService) recordUnmanaged(ctx context.Context, st contracts.Stack, items []contracts.Unmanaged, now time.Time) error {
	for _, u := range items {
		f := contracts.DriftFinding{Kind: contracts.DriftUnmanaged, Address: u.Address, Writer: contracts.WriterUnknown, Treatment: rules.ClassifyUnmanaged(u), DueAt: now.Add(s.deps.Policy.DriftSLA)}
		if err := s.recordFinding(ctx, st, f); err != nil {
			return err
		}
	}
	st.LastDriftAt = now
	return translate(s.deps.Repo.SaveStack(ctx, st))
}

func (s *InfrastructureAsCodeService) SweepDrift(ctx context.Context, limit int) error {
	return instrument.Span(ctx, contracts.SpanServicePrefix+"sweep_drift", func(ctx context.Context) error {
		return s.sweepDrift(ctx, limit)
	})
}

func (s *InfrastructureAsCodeService) sweepDrift(ctx context.Context, limit int) error {
	before := s.deps.Now().Add(-s.deps.Policy.DriftInterval)
	stacks, err := s.deps.Repo.PlatformStacksForDrift(ctx, before, limit)
	if err != nil {
		return translate(err)
	}
	var first error
	for _, st := range stacks {
		if sErr := s.scanStack(ctx, st); sErr != nil && first == nil {
			first = sErr
		}
	}
	return first
}

func (s *InfrastructureAsCodeService) SweepExpired(ctx context.Context, limit int) error {
	return instrument.Span(ctx, contracts.SpanServicePrefix+"sweep_expired", func(ctx context.Context) error {
		return s.sweepExpired(ctx, limit)
	})
}

func (s *InfrastructureAsCodeService) sweepExpired(ctx context.Context, limit int) error {
	items, err := s.deps.Repo.PlatformExpiredResources(ctx, s.deps.Now(), limit)
	if err != nil {
		return translate(err)
	}
	var first error
	for _, res := range items {
		if res.DataBearing {
			continue
		}
		if dErr := s.expireOne(ctx, res); dErr != nil && first == nil {
			first = dErr
		}
	}
	return first
}

func (s *InfrastructureAsCodeService) expireOne(ctx context.Context, res contracts.Resource) error {
	who := contracts.Principal{ID: sweeperPrincipal, TenantID: res.TenantID}
	run, err := s.resourceRun(ctx, who, res, contracts.OpDestroy)
	if err != nil {
		return err
	}
	run.Automated, run.Retention = true, contracts.DeleteConfirmed
	run.IdempotencyKey, run.RequestHash = "iac-ttl:"+res.TenantID+":"+res.PublicID, hashRequest(res.PublicID)
	_, err = s.persistNew(ctx, run)
	return err
}

func (s *InfrastructureAsCodeService) SweepLocks(ctx context.Context) error {
	return instrument.Span(ctx, contracts.SpanServicePrefix+"sweep_locks", func(ctx context.Context) error {
		return s.sweepLocks(ctx)
	})
}

func (s *InfrastructureAsCodeService) sweepLocks(ctx context.Context) error {
	stuck, err := s.deps.Repo.PlatformStuckLocks(ctx, s.deps.Now().Add(-s.deps.Policy.LockMaxAge))
	if err != nil {
		return translate(err)
	}
	for _, st := range stuck {
		ev := s.keyedEvent(st.TenantID, st.Key, contracts.EventPagePlatform, "lockstuck:"+st.TenantID+":"+st.Key+":"+st.LockRunID, map[string]any{"reason": "stack lock exceeded lock.max_age", "runId": st.LockRunID})
		if aErr := s.deps.Repo.AppendOutbox(ctx, ev); aErr != nil {
			return translate(aErr)
		}
	}
	return nil
}

func (s *InfrastructureAsCodeService) DriveActive(ctx context.Context, limit int) error {
	return instrument.Span(ctx, contracts.SpanServicePrefix+"drive_active", func(ctx context.Context) error {
		return s.driveActive(ctx, limit)
	})
}

func (s *InfrastructureAsCodeService) driveActive(ctx context.Context, limit int) error {
	now := s.deps.Now()
	runs, err := s.deps.Repo.PlatformActiveRuns(ctx, now.Add(-s.deps.Policy.ApprovalTimeout), now.Add(-s.deps.Policy.PlanMaxAge), limit)
	if err != nil {
		return translate(err)
	}
	var first error
	for _, run := range runs {
		if _, dErr := s.Drive(ctx, run); dErr != nil && first == nil {
			first = dErr
		}
	}
	return first
}

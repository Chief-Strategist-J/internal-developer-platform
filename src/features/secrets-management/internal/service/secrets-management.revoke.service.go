/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SECRETS MANAGEMENT REVOCATION AND SWEEP (V.3 role 06, DM-102, Case 03, SEC-KILL-01)

 1. Role:
    - RevokeLease, SweepLeases and the lease half of the secret kill switch.
 2. Invariants:
    - The intent to revoke commits before the target database is touched, so a crash is resumed by the sweeper.
    - A lease still being issued is only dropped after the issue window, when creation can no longer be in flight.
    - Every upstream failure counts an attempt; after the limit the lease is orphaned for operators.
    - A sweep never starts a revocation that cannot finish before its context deadline; a started revocation is uninterruptible and bounded by the upstream timeout (M-157).
    - Retry delay is jittered from the runtime id source, so tests are deterministic (M-54).
    - Zero inline comments below this header.
*/
package service

import (
	"context"
	"errors"

	"internal-developer-platform/src/features/secrets-management/internal/contracts"
	"internal-developer-platform/src/features/secrets-management/internal/domain/rules"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
)

func (s *SecretsService) queueRevocation(ctx context.Context, lease contracts.Lease, reason, actor string) (contracts.Lease, error) {
	due := s.rt.Clock.Now()
	if window := lease.IssuedAt.Add(contracts.Seconds(s.cfg.IssueTimeoutSeconds)); lease.State == contracts.LeaseIssuing && window.After(due) {
		due = window
	}
	state, err := transitionLease(ctx, lease.State, contracts.LeaseRevoking)
	if err != nil {
		return lease, err
	}
	lease.State, lease.Reason, lease.DueAt = state, reason, &due
	lease.Attempts, lease.Version = 0, lease.Version+1
	if err = s.repo.UpdateLease(ctx, lease); err != nil {
		return lease, err
	}
	return lease, s.audit(ctx, leaseRecord(contracts.EventLeaseRevocationRequested, lease, actor))
}

func (s *SecretsService) dropUpstream(ctx context.Context, lease contracts.Lease) error {
	dsn, err := s.connection(ctx, lease.TenantID, lease.ConnectionPath, false)
	if err != nil {
		return err
	}
	defer dsn.Zeroize()
	target, err := s.databases.Target(dsn)
	if err != nil {
		return err
	}
	if target.String() != lease.Target {
		return contracts.ErrTargetRejected
	}
	return s.databases.Revoke(ctx, dsn, lease.Username)
}

func (s *SecretsService) outcome(ctx context.Context, lease contracts.Lease, failure error) (contracts.Lease, string) {
	now, event := s.rt.Clock.Now(), ""
	lease.Version++
	if failure == nil {
		lease.State, lease.LastErrorCode, lease.DueAt, lease.RevokedAt = contracts.LeaseRevoked, "", nil, &now
		return lease, contracts.EventLeaseRevoked
	}
	lease.Attempts++
	lease.LastErrorCode = contracts.ErrorCode(failure)
	next := now.Add(contracts.Seconds(rules.RevokeBackoffSeconds(lease.Attempts, s.cfg, s.jitterUnit(ctx))))
	lease.DueAt = &next
	if lease.Attempts >= s.cfg.MaxRevokeAttempts {
		lease.State, lease.DueAt, event = contracts.LeaseOrphaned, nil, contracts.EventLeaseOrphaned
	}
	return lease, event
}

func (s *SecretsService) jitterUnit(ctx context.Context) float64 {
	id, err := s.rt.IDs.NewID()
	if err != nil {
		instrument.Log(ctx, observability.LogLevelWarn, "revocation backoff jitter unavailable", observability.String("error", err.Error()))
		return rules.JitterUnit("")
	}
	return rules.JitterUnit(id)
}

func (s *SecretsService) mayStartUnit(ctx context.Context) bool {
	if ctx.Err() != nil {
		return false
	}
	deadline, bounded := ctx.Deadline()
	return !bounded || !s.rt.Clock.Now().Add(contracts.Seconds(s.cfg.UpstreamTimeoutSeconds)).After(deadline)
}

func (s *SecretsService) recordOrphanResolution(ctx context.Context, lease contracts.Lease) error {
	id, err := s.rt.IDs.NewID()
	if err != nil {
		return err
	}
	return s.repo.UpsertOrphanResolution(ctx, contracts.OrphanLeaseResolution{
		ID: id, TenantID: lease.TenantID, LeaseID: lease.ID, LeasePublicID: lease.PublicID,
		Username: lease.Username, Target: lease.Target, ConnectionPath: lease.ConnectionPath,
		RoleName: lease.RoleName, LastErrorCode: lease.LastErrorCode, Attempts: lease.Attempts,
		Status: contracts.OrphanResolutionOpen, CreatedAt: s.rt.Clock.Now(),
	})
}

func (s *SecretsService) settle(ctx context.Context, key contracts.LeaseKey, failure error) (contracts.Lease, error) {
	var lease contracts.Lease
	err := s.repo.RunTenant(ctx, key.TenantID, func(ctx context.Context) error {
		current, err := s.repo.LockLease(ctx, key.TenantID, key.PublicID)
		if err != nil || current.State != contracts.LeaseRevoking {
			lease = current
			return err
		}
		next, event := s.outcome(ctx, current, failure)
		lease = next
		if err = s.repo.UpdateLease(ctx, next); err != nil || event == "" {
			return err
		}
		if next.State == contracts.LeaseOrphaned {
			if err = s.recordOrphanResolution(ctx, next); err != nil {
				return err
			}
		} else if next.State == contracts.LeaseRevoked {
			if err = s.repo.ResolveOrphanResolution(ctx, next.TenantID, next.ID, contracts.FeatureName, s.rt.Clock.Now()); err != nil {
				return err
			}
		}
		return s.audit(ctx, leaseRecord(event, next, contracts.FeatureName))
	})
	return lease, err
}

func (s *SecretsService) finishRevocation(ctx context.Context, lease contracts.Lease) (contracts.Lease, error) {
	failure := instrument.Span(ctx, contracts.SpanDropUpstream, func(ctx context.Context) error {
		err := s.dropUpstream(ctx, lease)
		return instrument.Originate(contracts.ErrorType(err), err)
	})
	settled, err := s.settle(ctx, contracts.LeaseKey{TenantID: lease.TenantID, PublicID: lease.PublicID}, failure)
	if failure != nil && err == nil {
		recovered(ctx, failure, "revocation_retry")
	}
	if err == nil && settled.State == contracts.LeaseOrphaned {
		observability.RecordOrphanedLease()
		instrument.Log(ctx, observability.LogLevelError, "lease orphaned: ephemeral account needs operator removal",
			observability.Field{Key: "lease", Value: settled.PublicID}, observability.Field{Key: "code", Value: settled.LastErrorCode})
	}
	return settled, err
}

func (s *SecretsService) requestRevocation(ctx context.Context, ref contracts.LeaseRef) (contracts.Lease, error) {
	var lease contracts.Lease
	err := s.repo.RunTenant(ctx, ref.TenantID, func(ctx context.Context) error {
		current, err := s.lockExpected(ctx, ref)
		if err != nil {
			return err
		}
		if current.State == contracts.LeaseIssuing {
			return contracts.ErrLeaseNotActive
		}
		lease, err = s.queueRevocation(ctx, current, contracts.ReasonRequested, ref.Actor)
		return err
	})
	return lease, err
}

func (s *SecretsService) RevokeLease(ctx context.Context, ref contracts.LeaseRef) (contracts.Lease, error) {
	var out contracts.Lease
	err := s.observe(ctx, contracts.OpRevokeLease, func(ctx context.Context) error {
		ref, err := contracts.NormalizeLeaseRef(ref)
		if err != nil {
			return err
		}
		queued, err := s.requestRevocation(ctx, ref)
		if err != nil {
			return err
		}
		out, err = s.finishRevocation(context.WithoutCancel(ctx), queued)
		return err
	})
	return out, err
}

func (s *SecretsService) queueLeasesOf(ctx context.Context, ref contracts.SecretRef) ([]contracts.Lease, error) {
	live, err := s.repo.LiveLeasesByConnection(ctx, ref.TenantID, ref.Path)
	if err != nil {
		return nil, err
	}
	var queued []contracts.Lease
	for _, lease := range live {
		if lease.State == contracts.LeaseRevoking {
			continue
		}
		next, err := s.queueRevocation(ctx, lease, contracts.ReasonSecretRevoked, ref.Actor)
		if err != nil {
			return nil, err
		}
		queued = append(queued, next)
	}
	return queued, nil
}

func (s *SecretsService) revokeNow(ctx context.Context, queued []contracts.Lease) {
	now := s.rt.Clock.Now()
	for _, lease := range queued[:min(len(queued), s.cfg.SweepBatchSize)] {
		if lease.DueAt == nil || lease.DueAt.After(now) {
			continue
		}
		if _, err := s.finishRevocation(ctx, lease); err != nil {
			recovered(ctx, err, "deferred_to_sweeper")
			instrument.Log(ctx, observability.LogLevelWarn, "lease revocation deferred to sweeper",
				observability.Field{Key: "lease", Value: lease.PublicID})
		}
	}
}

func (s *SecretsService) claimDue(ctx context.Context, key contracts.LeaseKey) (lease contracts.Lease, claimed bool, err error) {
	err = s.repo.RunTenant(ctx, key.TenantID, func(ctx context.Context) (e error) {
		if lease, e = s.repo.LockLease(ctx, key.TenantID, key.PublicID); e != nil {
			return e
		}
		if lease.DueAt == nil || lease.DueAt.After(s.rt.Clock.Now()) {
			return nil
		}
		claimed = true
		if lease.State == contracts.LeaseRevoking {
			return nil
		}
		reason := contracts.ReasonExpired
		if lease.State == contracts.LeaseIssuing {
			reason = contracts.ReasonIssueAbandoned
		}
		lease, e = s.queueRevocation(ctx, lease, reason, contracts.FeatureName)
		return e
	})
	return lease, claimed, err
}

func (s *SecretsService) sweepOne(ctx context.Context, key contracts.LeaseKey) error {
	return s.observe(ctx, contracts.OpSweepLease, func(ctx context.Context) error {
		lease, claimed, err := s.claimDue(ctx, key)
		if err != nil || !claimed {
			return err
		}
		_, err = s.finishRevocation(context.WithoutCancel(ctx), lease)
		return err
	})
}

func (s *SecretsService) SweepLeases(ctx context.Context, limit int) (int, error) {
	swept := 0
	err := s.observe(ctx, contracts.OpSweepLeases, func(ctx context.Context) error {
		var due []contracts.LeaseKey
		err := s.repo.RunRelay(ctx, func(ctx context.Context) (e error) {
			due, e = s.repo.DueLeases(ctx, s.rt.Clock.Now(), limit)
			return e
		})
		for _, key := range due {
			if !s.mayStartUnit(ctx) {
				break
			}
			if oneErr := s.sweepOne(ctx, key); oneErr != nil {
				err = errors.Join(err, oneErr)
				continue
			}
			swept++
		}
		return err
	})
	return swept, err
}

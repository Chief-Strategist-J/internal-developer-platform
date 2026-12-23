/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SECRETS MANAGEMENT LEASE ISSUE AND RENEW (V.3 role 06, DM-102, P0-01, Case 03)

 1. Role:
    - CreateDatabaseRole, IssueLease, RenewLease, ListLeases.
 2. Invariants:
    - The lease row commits as issuing before the account is created, so a crash leaves a row the sweeper drops.
    - A failed or abandoned issue needs no compensation here: its row falls due after the issue window.
    - The password is returned only after the lease is active and audited; it is never persisted.
    - Lease insert locks the connection secret, serializing with the kill switch. Zero inline comments below this header.
*/
package service

import (
	"context"
	"errors"

	"internal-developer-platform/src/features/secrets-management/internal/contracts"
	"internal-developer-platform/src/features/secrets-management/internal/domain/rules"
	"internal-developer-platform/src/features/secrets-management/internal/infrastructure/ports"
)

const (
	rolePublicPrefix  = "dbr_"
	leasePublicPrefix = "lease_"
)

func (s *SecretsService) newIDs(n int) ([]string, error) {
	out := make([]string, n)
	var failed error
	for i := range out {
		id, err := s.rt.IDs.NewID()
		out[i], failed = id, errors.Join(failed, err)
	}
	return out, failed
}

func (s *SecretsService) auditRole(ctx context.Context, role contracts.DatabaseRole, actor string) error {
	return s.audit(ctx, auditRecord{
		eventType: contracts.EventDatabaseRoleCreated, tenantID: role.TenantID,
		aggregateType: contracts.AggregateDatabaseRole, aggregateID: role.ID,
		payload: contracts.AuditPayload{Actor: actor, Path: role.ConnectionPath, Role: role.Name, Outcome: contracts.OutcomeSuccess},
	})
}

func (s *SecretsService) CreateDatabaseRole(ctx context.Context, cmd contracts.RoleCommand) (contracts.DatabaseRole, error) {
	var role contracts.DatabaseRole
	err := s.observe(ctx, contracts.OpCreateDatabaseRole, func(ctx context.Context) error {
		cmd, err := contracts.NormalizeRole(cmd, s.cfg)
		if err != nil {
			return err
		}
		ids, err := s.newIDs(2)
		if err != nil {
			return err
		}
		role = contracts.DatabaseRole{
			ID: ids[0], PublicID: rolePublicPrefix + ids[1], TenantID: cmd.TenantID, Name: cmd.Name, Engine: contracts.EnginePostgres,
			ConnectionPath: cmd.ConnectionPath, GrantRoles: cmd.GrantRoles, DefaultTTLSeconds: cmd.DefaultTTLSeconds,
			MaxTTLSeconds: cmd.MaxTTLSeconds, CreatedAt: s.rt.Clock.Now(),
		}
		return s.repo.RunTenant(ctx, cmd.TenantID, func(ctx context.Context) error {
			if _, err := s.liveSecret(ctx, cmd.TenantID, cmd.ConnectionPath); err != nil {
				return err
			}
			if err := s.repo.InsertDatabaseRole(ctx, role); err != nil {
				return err
			}
			return s.auditRole(ctx, role, cmd.Actor)
		})
	})
	return role, err
}

func (s *SecretsService) liveSecret(ctx context.Context, tenantID, path string) (contracts.Secret, error) {
	secret, err := s.repo.LockSecret(ctx, tenantID, path)
	if err != nil {
		return secret, err
	}
	return secret, decide(ctx, "secret_change", func() error { return rules.DecideChange(secret) })
}

func (s *SecretsService) connection(ctx context.Context, tenantID, path string, mustBeActive bool) (contracts.SecretValue, error) {
	var secret contracts.Secret
	var version contracts.SecretVersion
	err := s.repo.RunTenant(ctx, tenantID, func(ctx context.Context) (e error) {
		if secret, e = s.repo.GetSecret(ctx, tenantID, path); e != nil {
			return e
		}
		if mustBeActive {
			if e = decide(ctx, "secret_change", func() error { return rules.DecideChange(secret) }); e != nil {
				return e
			}
		}
		version, e = s.currentVersion(ctx, secret)
		return e
	})
	if err != nil {
		return contracts.SecretValue{}, err
	}
	return s.keys.Open(ctx, version.Envelope, ports.Binding{TenantID: tenantID, Path: path, Version: version.Version})
}

func (s *SecretsService) allowedTarget(ctx context.Context, dsn contracts.SecretValue) (contracts.DatabaseTarget, error) {
	target, err := s.databases.Target(dsn)
	if err != nil {
		return target, err
	}
	return target, decide(ctx, "target_host", func() error { return rules.CheckTargetHost(target.Host, s.cfg.AllowedDatabaseHosts) })
}

func (s *SecretsService) newLease(cmd contracts.IssueCommand, role contracts.DatabaseRole, ttl int) (contracts.Lease, contracts.SecretValue, error) {
	ids, err := s.newIDs(5)
	if err != nil {
		return contracts.Lease{}, contracts.SecretValue{}, err
	}
	now := s.rt.Clock.Now()
	due := now.Add(contracts.Seconds(s.cfg.IssueTimeoutSeconds))
	return contracts.Lease{
		ID: ids[0], PublicID: leasePublicPrefix + ids[1], TenantID: cmd.TenantID, RoleName: role.Name,
		ConnectionPath: role.ConnectionPath, Username: contracts.UsernamePrefix + ids[2], State: contracts.LeaseIssuing,
		RequestKey: cmd.RequestKey, IssuedBy: cmd.Actor, Version: 1, TTLSeconds: ttl, IssuedAt: now,
		ExpiresAt: now.Add(contracts.Seconds(ttl)), MaxExpiresAt: now.Add(contracts.Seconds(role.MaxTTLSeconds)), DueAt: &due,
	}, contracts.NewSecretValue([]byte(ids[3] + ids[4])), nil
}

func leaseRecord(eventType string, lease contracts.Lease, actor string) auditRecord {
	return auditRecord{
		eventType: eventType, tenantID: lease.TenantID, aggregateType: contracts.AggregateLease, aggregateID: lease.ID,
		payload: contracts.AuditPayload{
			Actor: actor, Path: lease.ConnectionPath, Version: lease.Version, Role: lease.RoleName,
			Username: lease.Username, Outcome: contracts.OutcomeSuccess, Reason: lease.Reason,
		},
	}
}

func (s *SecretsService) reserve(ctx context.Context, lease contracts.Lease) error {
	return s.repo.RunTenant(ctx, lease.TenantID, func(ctx context.Context) error {
		if _, err := s.liveSecret(ctx, lease.TenantID, lease.ConnectionPath); err != nil {
			return err
		}
		return s.repo.InsertLease(ctx, lease)
	})
}

func (s *SecretsService) reserveLease(ctx context.Context, cmd contracts.IssueCommand, role contracts.DatabaseRole, ttl int, target contracts.DatabaseTarget) (contracts.Lease, contracts.SecretValue, error) {
	lease, password, err := s.newLease(cmd, role, ttl)
	if err != nil {
		return lease, password, err
	}
	lease.Target = target.String()
	if err = s.reserve(ctx, lease); errors.Is(err, contracts.ErrDuplicate) {
		err = s.duplicateKind(ctx, cmd, ttl)
	}
	return lease, password, err
}

func (s *SecretsService) duplicateKind(ctx context.Context, cmd contracts.IssueCommand, ttl int) error {
	return s.repo.RunTenant(ctx, cmd.TenantID, func(ctx context.Context) error {
		first, err := s.repo.LeaseByRequest(ctx, cmd.TenantID, cmd.Actor, cmd.RequestKey)
		if err != nil {
			return err
		}
		if first.RoleName != cmd.Role || first.TTLSeconds != ttl {
			return contracts.ErrKeyReused
		}
		return contracts.ErrDuplicate
	})
}

func (s *SecretsService) activate(ctx context.Context, issuing contracts.Lease) (contracts.Lease, error) {
	var lease contracts.Lease
	err := s.repo.RunTenant(ctx, issuing.TenantID, func(ctx context.Context) (e error) {
		if lease, e = s.repo.LockLease(ctx, issuing.TenantID, issuing.PublicID); e != nil {
			return e
		}
		if lease.State, e = transitionLease(ctx, lease.State, contracts.LeaseActive); e != nil {
			return e
		}
		expires := lease.ExpiresAt
		lease.DueAt, lease.Version = &expires, lease.Version+1
		if e = s.repo.UpdateLease(ctx, lease); e != nil {
			return e
		}
		return s.audit(ctx, leaseRecord(contracts.EventLeaseIssued, lease, lease.IssuedBy))
	})
	return lease, err
}

func (s *SecretsService) prepareIssue(ctx context.Context, cmd contracts.IssueCommand) (role contracts.DatabaseRole, ttl int, err error) {
	err = s.repo.RunTenant(ctx, cmd.TenantID, func(ctx context.Context) (e error) {
		role, e = s.repo.DatabaseRoleByName(ctx, cmd.TenantID, cmd.Role)
		return e
	})
	if err != nil {
		return role, 0, err
	}
	err = decide(ctx, "lease_ttl", func() (e error) {
		ttl, e = rules.DecideTTL(cmd.TTLSeconds, role, s.cfg.MinLeaseTTLSeconds)
		return e
	})
	return role, ttl, err
}

func (s *SecretsService) issue(ctx context.Context, cmd contracts.IssueCommand) (contracts.IssuedLease, error) {
	var out contracts.IssuedLease
	role, ttl, err := s.prepareIssue(ctx, cmd)
	if err != nil {
		return out, err
	}
	dsn, err := s.connection(ctx, cmd.TenantID, role.ConnectionPath, true)
	if err != nil {
		return out, err
	}
	defer dsn.Zeroize()
	target, err := s.allowedTarget(ctx, dsn)
	if err != nil {
		return out, err
	}
	lease, password, err := s.reserveLease(ctx, cmd, role, ttl, target)
	if err != nil {
		return out, err
	}
	defer password.Zeroize()
	account := ports.DatabaseAccount{Username: lease.Username, Password: password, ValidUntil: lease.ExpiresAt, GrantRoles: role.GrantRoles}
	if err = s.databases.Create(ctx, dsn, account); err != nil {
		return out, err
	}
	if lease, err = s.activate(ctx, lease); err != nil {
		return out, err
	}
	out = contracts.IssuedLease{Lease: lease, Target: target}
	return out, s.sealRetrieval(ctx, &out, password)
}

func (s *SecretsService) IssueLease(ctx context.Context, cmd contracts.IssueCommand) (contracts.IssuedLease, error) {
	var out contracts.IssuedLease
	err := s.observe(ctx, contracts.OpIssueLease, func(ctx context.Context) error {
		cmd, err := contracts.NormalizeIssue(cmd)
		if err != nil {
			return err
		}
		out, err = s.issue(ctx, cmd)
		return err
	})
	return out, err
}

func (s *SecretsService) lockExpected(ctx context.Context, ref contracts.LeaseRef) (contracts.Lease, error) {
	lease, err := s.repo.LockLease(ctx, ref.TenantID, ref.PublicID)
	if err != nil {
		return lease, err
	}
	if lease.Version != ref.ExpectedVersion {
		return lease, contracts.ErrVersionConflict
	}
	return lease, nil
}

func (s *SecretsService) plannedRenewal(ctx context.Context, ref contracts.LeaseRef) (lease contracts.Lease, next contracts.Instant, err error) {
	err = s.repo.RunTenant(ctx, ref.TenantID, func(ctx context.Context) (e error) {
		if lease, e = s.lockExpected(ctx, ref); e != nil {
			return e
		}
		return decide(ctx, "lease_renewal", func() (err error) {
			next, err = rules.RenewedExpiry(lease, s.rt.Clock.Now(), ref.TTLSeconds)
			return err
		})
	})
	return lease, next, err
}

func (s *SecretsService) extendUpstream(ctx context.Context, lease contracts.Lease, until contracts.Instant) error {
	dsn, err := s.connection(ctx, lease.TenantID, lease.ConnectionPath, true)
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
	return s.databases.Extend(ctx, dsn, lease.Username, until)
}

func (s *SecretsService) commitRenewal(ctx context.Context, ref contracts.LeaseRef, next contracts.Instant) (contracts.Lease, error) {
	var lease contracts.Lease
	err := s.repo.RunTenant(ctx, ref.TenantID, func(ctx context.Context) (e error) {
		if lease, e = s.lockExpected(ctx, ref); e != nil {
			return e
		}
		if lease.State != contracts.LeaseActive {
			return contracts.ErrLeaseNotActive
		}
		lease.ExpiresAt, lease.DueAt, lease.Version = next, &next, lease.Version+1
		if e = s.repo.UpdateLease(ctx, lease); e != nil {
			return e
		}
		return s.audit(ctx, leaseRecord(contracts.EventLeaseRenewed, lease, ref.Actor))
	})
	return lease, err
}

func (s *SecretsService) RenewLease(ctx context.Context, ref contracts.LeaseRef) (contracts.Lease, error) {
	var out contracts.Lease
	err := s.observe(ctx, contracts.OpRenewLease, func(ctx context.Context) error {
		ref, err := contracts.NormalizeLeaseRef(ref)
		if err != nil {
			return err
		}
		lease, next, err := s.plannedRenewal(ctx, ref)
		if err != nil {
			return err
		}
		if err = s.extendUpstream(ctx, lease, next); err != nil {
			return err
		}
		out, err = s.commitRenewal(ctx, ref, next)
		return err
	})
	return out, err
}

func (s *SecretsService) ListLeases(ctx context.Context, q contracts.LeaseQuery) ([]contracts.Lease, error) {
	var out []contracts.Lease
	err := s.observe(ctx, contracts.OpListLeases, func(ctx context.Context) error {
		q, err := contracts.NormalizeLeaseQuery(q, s.cfg)
		if err != nil {
			return err
		}
		return s.repo.RunTenant(ctx, q.TenantID, func(ctx context.Context) (e error) {
			out, e = s.repo.ListLeases(ctx, q)
			return e
		})
	})
	return out, err
}

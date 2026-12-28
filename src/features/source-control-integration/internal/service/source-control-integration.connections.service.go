/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL CONNECTIONS SERVICE (V.3 role 06, SM-01)

 1. Role:
    - Register, update, verify, suspend, resume and revoke tenant connections; credentials are secrets-management public-id references only.
 2. Invariants:
    - A connection is stored only after the provider verified the credential; a credential rejection degrades an existing connection once, without a retry loop.
    - Re-verification is an explicit operator action (verify / resume); no background loop re-verifies a degraded connection.
    - Zero inline comments below this header.
*/
package service

import (
	"context"
	"errors"
	"fmt"
	"internal-developer-platform/src/infra/observability/instrument"

	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
	"internal-developer-platform/src/features/source-control-integration/internal/domain/machines"
	"internal-developer-platform/src/features/source-control-integration/internal/domain/rules"
)

func (s *SourceControlService) policy(spec contracts.ProviderSpec, tenantID string) rules.URLPolicy {
	return rules.URLPolicy{AllowedHosts: rules.AllowedHostsFor(spec, s.cfg.HostsFor(tenantID)), AllowInsecureLoopback: s.cfg.AllowInsecureLoopback}
}

func (s *SourceControlService) prepare(ctx context.Context, cmd *contracts.RegisterConnection) (contracts.ProviderSpec, error) {
	if err := s.decide(ctx, contracts.SpanSchema, func() error { return cmd.Normalize(s.cfg) }); err != nil {
		return contracts.ProviderSpec{}, err
	}
	spec, err := s.spec(cmd.Provider)
	if err != nil {
		return spec, err
	}
	if cmd.AuthScheme == "" || !spec.HasAuthScheme(cmd.AuthScheme) {
		return spec, contracts.ErrUnsupportedAuth
	}
	if cmd.BaseURL == "" {
		cmd.BaseURL = spec.DefaultBaseURL
	}
	if !rules.CredentialRefsComplete(spec, cmd.AuthScheme, cmd.CredentialRefs) {
		return spec, instrument.Originate(contracts.ErrorType(contracts.ErrInvalid), fmt.Errorf("%w: credentialRefs must contain exactly %v", contracts.ErrInvalid, rules.RequiredCredentialKeys(spec, cmd.AuthScheme)))
	}
	if err = s.decide(ctx, contracts.SpanRulesPrefix+"base_url", func() error {
		_, err := rules.ValidateBaseURL(cmd.BaseURL, s.policy(spec, cmd.TenantID))
		return err
	}); err != nil {
		return spec, err
	}
	return spec, instrument.Span(ctx, contracts.SpanPortPrefix+"network_guard.check", func(ctx context.Context) error {
		err := s.guard.Check(ctx, cmd.BaseURL, rules.AllowedHostsFor(spec, s.cfg.HostsFor(cmd.TenantID)))
		return instrument.Originate(contracts.ErrorType(err), err)
	})
}

func (s *SourceControlService) verifyProvider(ctx context.Context, conn contracts.Connection) (contracts.Identity, error) {
	if err := s.outbound(); err != nil {
		return contracts.Identity{}, err
	}
	target, err := s.target(ctx, conn)
	if err != nil {
		return contracts.Identity{}, err
	}
	adapter, err := s.provider(conn.Provider)
	if err != nil {
		return contracts.Identity{}, err
	}
	ctx, cancel := s.bounded(ctx, s.cfg.VerifyTimeoutSeconds)
	defer cancel()
	return adapter.Verify(ctx, target)
}

func (s *SourceControlService) checkConnectionLimit(ctx context.Context, tenantID string) error {
	return s.repo.RunTenant(ctx, tenantID, func(ctx context.Context) error {
		count, err := s.repo.CountConnections(ctx, tenantID)
		if err != nil {
			return err
		}
		return rules.WithinLimit(count, s.cfg.MaxConnectionsPerTenant)
	})
}

func (s *SourceControlService) buildConnection(cmd contracts.RegisterConnection, identity contracts.Identity, spec contracts.ProviderSpec) (contracts.Connection, error) {
	id, public, err := s.newID(contracts.IDPrefixConnection)
	if err != nil {
		return contracts.Connection{}, err
	}
	now := s.rt.Clock.Now()
	return contracts.Connection{
		ID: id, PublicID: public, TenantID: cmd.TenantID, Provider: cmd.Provider, Name: cmd.Name, BaseURL: cmd.BaseURL,
		AuthScheme: cmd.AuthScheme, CredentialRefs: cmd.CredentialRefs, CABundleRef: cmd.CABundleRef,
		Scopes: rules.CapabilitiesFromScopes(spec, identity.Scopes), State: contracts.ConnectionActive, Origin: cmd.Origin,
		Version: 1, VerifiedAt: &now, CreatedAt: now, UpdatedAt: now,
	}, nil
}

func (s *SourceControlService) RegisterConnection(ctx context.Context, cmd contracts.RegisterConnection) (contracts.Connection, error) {
	var out contracts.Connection
	err := s.observe(ctx, contracts.OpRegisterConnection, func(ctx context.Context) error {
		spec, err := s.prepare(ctx, &cmd)
		if err != nil {
			return err
		}
		if err = s.checkConnectionLimit(ctx, cmd.TenantID); err != nil {
			return err
		}
		probe := contracts.Connection{TenantID: cmd.TenantID, Provider: cmd.Provider, BaseURL: cmd.BaseURL, AuthScheme: cmd.AuthScheme, CredentialRefs: cmd.CredentialRefs, CABundleRef: cmd.CABundleRef}
		identity, err := s.verifyProvider(ctx, probe)
		if err != nil {
			return err
		}
		if out, err = s.buildConnection(cmd, identity, spec); err != nil {
			return err
		}
		return s.storeConnection(ctx, out, cmd.Actor)
	})
	return out, err
}

func (s *SourceControlService) storeConnection(ctx context.Context, conn contracts.Connection, actor string) error {
	return s.repo.RunTenant(ctx, conn.TenantID, func(ctx context.Context) error {
		if err := s.repo.InsertConnection(ctx, conn); err != nil {
			return err
		}
		return s.audit(ctx, connectionRecord(contracts.EventConnectionAdded, conn, actor, "", conn.State))
	})
}

func connectionRecord(event string, conn contracts.Connection, actor, from, to string) auditRecord {
	return auditRecord{
		eventType: event, tenantID: conn.TenantID, aggregateType: contracts.AggregateConnection, aggregateID: conn.PublicID,
		payload: contracts.AuditPayload{Actor: actor, Provider: conn.Provider, Resource: conn.PublicID, FromState: from, ToState: to, Reason: conn.StateReason},
	}
}

func (s *SourceControlService) GetConnection(ctx context.Context, ref contracts.Ref) (contracts.Connection, error) {
	var out contracts.Connection
	err := s.observe(ctx, contracts.OpRead, func(ctx context.Context) (e error) {
		out, e = s.loadConnection(ctx, ref.TenantID, ref.PublicID)
		return e
	})
	return out, err
}

func (s *SourceControlService) ListConnections(ctx context.Context, q contracts.ListQuery) ([]contracts.Connection, error) {
	var out []contracts.Connection
	err := s.observe(ctx, contracts.OpRead, func(ctx context.Context) error {
		return s.repo.RunTenant(ctx, q.TenantID, func(ctx context.Context) (e error) {
			out, e = s.repo.ListConnections(ctx, q)
			return e
		})
	})
	return out, err
}

func (s *SourceControlService) transition(ctx context.Context, ref contracts.Ref, to, event, reason string) (contracts.Connection, error) {
	var out contracts.Connection
	err := s.repo.RunTenant(ctx, ref.TenantID, func(ctx context.Context) error {
		conn, err := s.repo.LockConnection(ctx, ref.TenantID, ref.PublicID)
		if err != nil {
			return err
		}
		if err = checkVersion(conn.Version, ref.ExpectedVersion); err != nil {
			return err
		}
		from := conn.State
		if conn.State, err = s.machineStep(ctx, contracts.SpanMachinePrefix+"connection", from, to, machines.TransitionConnection); err != nil {
			return err
		}
		conn.StateReason, conn.Version, conn.UpdatedAt = reason, conn.Version+1, s.rt.Clock.Now()
		out = conn
		if err = s.repo.UpdateConnection(ctx, conn); err != nil {
			return err
		}
		return s.audit(ctx, connectionRecord(event, conn, ref.Actor, from, to))
	})
	return out, err
}

func (s *SourceControlService) SuspendConnection(ctx context.Context, ref contracts.Ref) (out contracts.Connection, err error) {
	err = s.observe(ctx, contracts.OpSuspendConnection, func(ctx context.Context) (e error) {
		out, e = s.transition(ctx, ref, contracts.ConnectionSuspended, contracts.EventConnectionState, "suspended by operator")
		return e
	})
	return out, err
}

func (s *SourceControlService) RevokeConnection(ctx context.Context, ref contracts.Ref) (out contracts.Connection, err error) {
	err = s.observe(ctx, contracts.OpRevokeConnection, func(ctx context.Context) (e error) {
		if out, e = s.transition(ctx, ref, contracts.ConnectionRevoked, contracts.EventConnectionState, "revoked by operator"); e != nil {
			return e
		}
		return s.cancelOpenRuns(ctx, out)
	})
	return out, err
}

func (s *SourceControlService) ResumeConnection(ctx context.Context, ref contracts.Ref) (out contracts.Connection, err error) {
	err = s.observe(ctx, contracts.OpResumeConnection, func(ctx context.Context) error {
		conn, e := s.loadConnection(ctx, ref.TenantID, ref.PublicID)
		if e != nil {
			return e
		}
		if conn.State != contracts.ConnectionSuspended {
			return contracts.ErrIllegalTransition
		}
		if _, e = s.verifyProvider(ctx, conn); e != nil {
			return s.noteFailure(ctx, conn, e)
		}
		out, e = s.transition(ctx, ref, contracts.ConnectionActive, contracts.EventConnectionState, "")
		return e
	})
	return out, err
}

func (s *SourceControlService) VerifyConnection(ctx context.Context, ref contracts.Ref) (out contracts.Connection, err error) {
	err = s.observe(ctx, contracts.OpVerifyConnection, func(ctx context.Context) error {
		conn, e := s.loadConnection(ctx, ref.TenantID, ref.PublicID)
		if e != nil {
			return e
		}
		if conn.State != contracts.ConnectionActive && conn.State != contracts.ConnectionDegraded {
			return contracts.ErrConnectionInactive
		}
		identity, e := s.verifyProvider(ctx, conn)
		if e != nil {
			return s.noteFailure(ctx, conn, e)
		}
		out, e = s.recordVerified(ctx, ref, identity)
		return e
	})
	return out, err
}

func (s *SourceControlService) recordVerified(ctx context.Context, ref contracts.Ref, identity contracts.Identity) (contracts.Connection, error) {
	var out contracts.Connection
	err := s.repo.RunTenant(ctx, ref.TenantID, func(ctx context.Context) error {
		conn, err := s.repo.LockConnection(ctx, ref.TenantID, ref.PublicID)
		if err != nil {
			return err
		}
		spec, ok := s.cfg.Provider(conn.Provider)
		if !ok {
			return contracts.ErrUnsupportedProvider
		}
		from, now := conn.State, s.rt.Clock.Now()
		if conn.State == contracts.ConnectionDegraded {
			next, tErr := s.machineStep(ctx, contracts.SpanMachinePrefix+"connection", from, contracts.ConnectionActive, machines.TransitionConnection)
			if tErr != nil {
				return tErr
			}
			conn.State = next
		}
		conn.Scopes, conn.VerifiedAt, conn.StateReason, conn.UpdatedAt, conn.Version = rules.CapabilitiesFromScopes(spec, identity.Scopes), &now, "", now, conn.Version+1
		out = conn
		if err = s.repo.UpdateConnection(ctx, conn); err != nil {
			return err
		}
		return s.audit(ctx, connectionRecord(contracts.EventConnectionState, conn, ref.Actor, from, conn.State))
	})
	return out, err
}

func (s *SourceControlService) noteFailure(ctx context.Context, conn contracts.Connection, cause error) error {
	if !errors.Is(cause, contracts.ErrCredentialRejected) && !errors.Is(cause, contracts.ErrSecretUnresolved) {
		return cause
	}
	degradeErr := s.repo.RunTenant(ctx, conn.TenantID, func(ctx context.Context) error {
		current, err := s.repo.LockConnection(ctx, conn.TenantID, conn.PublicID)
		if err != nil || current.State != contracts.ConnectionActive {
			return err
		}
		current.State, current.StateReason, current.UpdatedAt, current.Version = contracts.ConnectionDegraded, contracts.ErrorCode(cause), s.rt.Clock.Now(), current.Version+1
		if err = s.repo.UpdateConnection(ctx, current); err != nil {
			return err
		}
		return s.audit(ctx, connectionRecord(contracts.EventConnectionState, current, contracts.FeatureName, contracts.ConnectionActive, contracts.ConnectionDegraded))
	})
	return errors.Join(cause, degradeErr)
}

func (s *SourceControlService) UpdateConnection(ctx context.Context, cmd contracts.UpdateConnection) (out contracts.Connection, err error) {
	err = s.observe(ctx, contracts.OpUpdateConnection, func(ctx context.Context) error {
		conn, e := s.loadConnection(ctx, cmd.TenantID, cmd.PublicID)
		if e != nil {
			return e
		}
		if conn, e = s.applyUpdate(ctx, conn, cmd); e != nil {
			return e
		}
		out, e = s.storeUpdate(ctx, conn, cmd)
		return e
	})
	return out, err
}

func (s *SourceControlService) applyUpdate(ctx context.Context, conn contracts.Connection, cmd contracts.UpdateConnection) (contracts.Connection, error) {
	if cmd.Name != nil {
		conn.Name = *cmd.Name
	}
	if cmd.CredentialRefs == nil {
		return conn, nil
	}
	refs, err := contracts.NormalizeRefs(cmd.CredentialRefs)
	spec, ok := s.cfg.Provider(conn.Provider)
	if !ok {
		return conn, contracts.ErrUnsupportedProvider
	}
	if err != nil || !rules.CredentialRefsComplete(spec, conn.AuthScheme, refs) {
		return conn, instrument.Originate(contracts.ErrorType(contracts.ErrInvalid), fmt.Errorf("%w: credentialRefs must contain exactly %v", contracts.ErrInvalid, rules.RequiredCredentialKeys(spec, conn.AuthScheme)))
	}
	conn.CredentialRefs = refs
	_, err = s.credentials(ctx, conn)
	return conn, err
}

func (s *SourceControlService) storeUpdate(ctx context.Context, conn contracts.Connection, cmd contracts.UpdateConnection) (contracts.Connection, error) {
	var out contracts.Connection
	err := s.repo.RunTenant(ctx, cmd.TenantID, func(ctx context.Context) error {
		current, err := s.repo.LockConnection(ctx, cmd.TenantID, cmd.PublicID)
		if err != nil {
			return err
		}
		if err = checkVersion(current.Version, cmd.ExpectedVersion); err != nil {
			return err
		}
		current.Name, current.CredentialRefs, current.UpdatedAt, current.Version = conn.Name, conn.CredentialRefs, s.rt.Clock.Now(), current.Version+1
		out = current
		if err = s.repo.UpdateConnection(ctx, current); err != nil {
			return err
		}
		return s.audit(ctx, connectionRecord(contracts.EventConnectionChanged, current, cmd.Actor, current.State, current.State))
	})
	return out, err
}

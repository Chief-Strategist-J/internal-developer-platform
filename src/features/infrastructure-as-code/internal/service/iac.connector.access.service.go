/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CONNECTOR ACCESS SERVICE (V.3 role 06)

 1. Role:
    - Approval of cloud connections, administrator-managed allowed hosts, token target checks and token revocation.
 2. Invariants:
    - Every decision is a rule in domain/rules; approvals and host changes append an outbox event naming the actor.
*/
package service

import (
	"context"

	"internal-developer-platform/src/features/infrastructure-as-code/internal/contracts"
	"internal-developer-platform/src/features/infrastructure-as-code/internal/domain/rules"
	"internal-developer-platform/src/features/infrastructure-as-code/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability/instrument"
	sharederrors "internal-developer-platform/src/shared/errors"
)

func (s *InfrastructureAsCodeService) access(who contracts.Principal, admin bool) (ports.ConnectorAccessPort, error) {
	if err := requirePrincipal(who); err != nil {
		return nil, err
	}
	if admin {
		if err := rules.RequirePlatformAdmin(who.Roles); err != nil {
			return nil, err
		}
	}
	if s.deps.Access == nil {
		return nil, sharederrors.NewDownstreamUnavailableError("connector access store is not available")
	}
	return s.deps.Access, nil
}

func (s *InfrastructureAsCodeService) ListPendingApprovals(ctx context.Context, who contracts.Principal, lastID string, limit int) ([]contracts.CloudConnection, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"list_pending_approvals", func(ctx context.Context) ([]contracts.CloudConnection, error) {
		store, err := s.access(who, true)
		if err != nil {
			return nil, err
		}
		return store.ListPendingApprovals(ctx, lastID, min(limit, contracts.ConnectorApprovals))
	})
}

func (s *InfrastructureAsCodeService) ApproveConnection(ctx context.Context, who contracts.Principal, connID, ifMatch string, req contracts.ApproveConnectionRequest) (contracts.CloudConnection, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"approve_connection", func(ctx context.Context) (contracts.CloudConnection, error) {
		return s.approveConnection(ctx, who, connID, ifMatch, req.TenantID)
	})
}

func (s *InfrastructureAsCodeService) approveConnection(ctx context.Context, who contracts.Principal, connID, ifMatch, tenantID string) (contracts.CloudConnection, error) {
	if _, err := s.access(who, true); err != nil {
		return contracts.CloudConnection{}, err
	}
	want, err := rules.ParseProgramIfMatch(ifMatch)
	if err != nil {
		return contracts.CloudConnection{}, err
	}
	if tenantID == "" {
		return contracts.CloudConnection{}, sharederrors.NewValidationError("tenantId is required")
	}
	repo, err := s.progRepo()
	if err != nil {
		return contracts.CloudConnection{}, err
	}
	cur, err := repo.GetConnection(ctx, tenantID, connID)
	if err != nil {
		return contracts.CloudConnection{}, err
	}
	if err := ruled(ctx, "cloud_connection_approval", func() error { return rules.ValidateApproval(cur, who.ID) }); err != nil {
		return contracts.CloudConnection{}, err
	}
	return s.saveConnectionApproval(ctx, repo, cur, who.ID, want)
}

func (s *InfrastructureAsCodeService) saveConnectionApproval(ctx context.Context, repo ports.ProgramRepositoryPort, cur contracts.CloudConnection, approver string, want int64) (contracts.CloudConnection, error) {
	now := s.deps.Now().UTC()
	cur.ApprovedBy, cur.ApprovedAt, cur.UpdatedAt = approver, &now, now
	evt := s.accessEvent(cur.ConnectionID, "iac.cloud_connection.approved", map[string]any{"connectionId": cur.ConnectionID, "approvedBy": approver, "createdBy": cur.CreatedBy, "provider": cur.Provider})
	return repo.UpdateConnection(ctx, cur, want, evt)
}

func (s *InfrastructureAsCodeService) accessEvent(aggregate, eventType string, payload map[string]any) ports.ProgramOutboxEvent {
	return ports.ProgramOutboxEvent{ID: s.deps.NewID("evt_"), AggregateID: aggregate, EventType: eventType, Payload: payload, At: s.deps.Now().UTC()}
}

func (s *InfrastructureAsCodeService) ListAllowedHosts(ctx context.Context, who contracts.Principal) ([]contracts.AllowedHost, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"list_allowed_hosts", func(ctx context.Context) ([]contracts.AllowedHost, error) {
		store, err := s.access(who, false)
		if err != nil {
			return nil, err
		}
		return store.ListAllowedHosts(ctx, who.TenantID)
	})
}

func (s *InfrastructureAsCodeService) AddAllowedHost(ctx context.Context, who contracts.Principal, req contracts.AllowedHostRequest) (contracts.AllowedHost, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"add_allowed_host", func(ctx context.Context) (contracts.AllowedHost, error) {
		store, err := s.access(who, true)
		if err != nil {
			return contracts.AllowedHost{}, err
		}
		host, err := rules.NormalizeHost(req.Host)
		if err != nil {
			return contracts.AllowedHost{}, err
		}
		entry := contracts.AllowedHost{Host: host, CreatedBy: who.ID, CreatedAt: s.deps.Now().UTC()}
		evt := s.accessEvent(host, "iac.connector_host.allowed", map[string]any{"host": host, "actor": who.ID})
		return entry, store.AddAllowedHost(ctx, who.TenantID, entry, evt)
	})
}

func (s *InfrastructureAsCodeService) DeleteAllowedHost(ctx context.Context, who contracts.Principal, raw string) error {
	return instrument.Span(ctx, contracts.SpanServicePrefix+"delete_allowed_host", func(ctx context.Context) error {
		store, err := s.access(who, true)
		if err != nil {
			return err
		}
		host, err := rules.NormalizeHost(raw)
		if err != nil {
			return err
		}
		evt := s.accessEvent(host, "iac.connector_host.removed", map[string]any{"host": host, "actor": who.ID})
		return store.DeleteAllowedHost(ctx, who.TenantID, host, evt)
	})
}

func (s *InfrastructureAsCodeService) CloudSession(ctx context.Context, tenantID, connID string) (contracts.CloudSession, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"cloud_session", func(ctx context.Context) (contracts.CloudSession, error) {
		repo, err := s.progRepo()
		if err != nil {
			return contracts.CloudSession{}, err
		}
		conn, err := repo.GetConnection(ctx, tenantID, connID)
		if err != nil {
			return contracts.CloudSession{}, err
		}
		if err := rules.ValidateSession(conn); err != nil {
			return contracts.CloudSession{}, err
		}
		if s.deps.ConnVerifier == nil {
			return contracts.CloudSession{}, sharederrors.NewDownstreamUnavailableError("cloud connectors are not configured")
		}
		return s.deps.ConnVerifier.Session(ctx, conn)
	})
}

func (s *InfrastructureAsCodeService) checkTokenTarget(ctx context.Context, c contracts.CloudConnection) error {
	if rules.IsCloudProvider(c.Provider) {
		return nil
	}
	if s.deps.Access == nil {
		return sharederrors.NewDownstreamUnavailableError("connector access store is not available")
	}
	origin, err := rules.Origin(c.BaseURL)
	if err != nil {
		return err
	}
	hosts, err := s.deps.Access.ListAllowedHosts(ctx, c.TenantID)
	if err != nil {
		return err
	}
	if err := rules.CheckHostAllowed(origin, hosts); err != nil {
		return err
	}
	bound, err := s.deps.Access.BindTokenOrigin(ctx, c.TenantID, c.CredentialReference, origin)
	if err != nil {
		return err
	}
	return rules.CheckTokenBinding(origin, bound)
}

func (s *InfrastructureAsCodeService) revokeToken(ctx context.Context, c contracts.CloudConnection) error {
	if rules.IsCloudProvider(c.Provider) || s.deps.Secrets == nil || s.deps.Access == nil {
		return nil
	}
	shared, err := s.deps.Access.TokenInUse(ctx, c.TenantID, c.CredentialReference, c.ConnectionID)
	if err != nil || shared {
		return err
	}
	return s.deps.Secrets.RevokeToken(ctx, c.TenantID, c.CredentialReference)
}

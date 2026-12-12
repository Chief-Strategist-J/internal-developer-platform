/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL WEBHOOKS SERVICE (V.3 role 06, H-60, H-61, H-75)

 1. Role:
    - Inbound chain: deadline, size cap, connection mapping, per-connection rate limit, signature (current or previous secret inside the overlap), replay dedupe, inbox persistence with the CI status effect, audit.
 2. Invariants:
    - Any failure before the signature is verified answers the same unauthorized error; nothing is stored and nothing says which check failed.
    - The tenant comes from the stored connection record, never from the payload.
    - Unknown events are stored and acknowledged; delivery ids are unique per (tenant, connection).
    - Zero inline comments below this header.
*/
package service

import (
	"context"
	"errors"

	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
	"internal-developer-platform/src/features/source-control-integration/internal/domain/rules"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
)

const secondsPerMinute = 60

type inboundContext struct {
	conn contracts.Connection
	repo contracts.Repository
	spec contracts.ProviderSpec
}

func (s *SourceControlService) inboundSpec(d contracts.WebhookDelivery, conn contracts.Connection) (contracts.ProviderSpec, error) {
	if d.Provider == contracts.ProviderGeneric {
		ci, ok := s.cfg.CI(contracts.ProviderGeneric)
		return contracts.ProviderSpec{Type: "generic", WebhookScheme: ci.WebhookScheme, WebhookSignatureHeader: ci.WebhookSignatureHeader,
			WebhookDeliveryHeader: ci.WebhookDeliveryHeader, WebhookEventHeader: ci.WebhookEventHeader}, boolErr(ok)
	}
	spec, err := s.spec(conn.Provider)
	if err == nil && d.Provider != conn.Provider {
		return spec, contracts.ErrWebhookUnauthorized
	}
	return spec, err
}

func boolErr(ok bool) error {
	if ok {
		return nil
	}
	return contracts.ErrWebhookUnauthorized
}

func (s *SourceControlService) mapConnection(ctx context.Context, d contracts.WebhookDelivery) (contracts.Connection, error) {
	var tenant string
	err := s.repo.RunRelay(ctx, func(ctx context.Context) (e error) {
		tenant, e = s.repo.ResolveConnectionTenant(ctx, d.ConnectionID)
		return e
	})
	if err != nil {
		return contracts.Connection{}, contracts.ErrWebhookUnauthorized
	}
	conn, err := s.loadConnection(ctx, tenant, d.ConnectionID)
	if err != nil || conn.State == contracts.ConnectionRevoked {
		return conn, contracts.ErrWebhookUnauthorized
	}
	return conn, nil
}

func (s *SourceControlService) selectRepository(ctx context.Context, conn contracts.Connection, event contracts.WebhookEvent) (repo contracts.Repository, err error) {
	err = s.repo.RunTenant(ctx, conn.TenantID, func(ctx context.Context) error {
		rows, e := s.repo.ListRepositories(ctx, contracts.ListQuery{TenantID: conn.TenantID, ParentID: conn.PublicID, Limit: s.cfg.MaxRepositoriesPerConnection})
		for _, row := range rows {
			if rules.RepoMatches(event.Repository, row) {
				repo = row
				return e
			}
		}
		return errors.Join(e, contracts.ErrWebhookUnauthorized)
	})
	return repo, err
}

func (s *SourceControlService) signatureValid(ctx context.Context, c inboundContext, d contracts.WebhookDelivery) bool {
	now := s.rt.Clock.Now()
	sig := rules.Signature{
		Scheme: c.spec.WebhookScheme, Header: c.spec.WebhookSignatureHeader, BasicUser: c.spec.WebhookBasicUser,
		Headers: d.Headers, Body: d.Body, Now: now, Window: contracts.Seconds(s.cfg.WebhookReplayWindowSeconds),
	}
	for _, ref := range rules.WebhookSecretRefs(c.repo, now, contracts.Seconds(s.cfg.WebhookSecretOverlapSeconds)) {
		secret, err := s.secrets.Resolve(ctx, c.conn.TenantID, ref)
		if err == nil && rules.VerifySignature(sig, secret.Reveal()) {
			return true
		}
	}
	return false
}

func (s *SourceControlService) rejectWebhook(ctx context.Context, d contracts.WebhookDelivery) error {
	instrument.Log(ctx, observability.LogLevelWarn, "source control webhook rejected",
		observability.Field{Key: "provider", Value: d.Provider}, observability.Field{Key: "connection", Value: d.ConnectionID})
	return contracts.ErrWebhookUnauthorized
}

func (s *SourceControlService) IngestWebhook(ctx context.Context, d contracts.WebhookDelivery) (contracts.WebhookResult, error) {
	var out contracts.WebhookResult
	err := s.observe(ctx, contracts.OpIngestWebhook, func(ctx context.Context) error {
		ctx, cancel := s.bounded(ctx, s.cfg.WebhookDeadlineSeconds)
		defer cancel()
		if len(d.Body) > s.cfg.WebhookMaxBodyBytes {
			return contracts.ErrWebhookTooLarge
		}
		c, event, err := s.authenticateInbound(ctx, d)
		if err != nil {
			return err
		}
		out, err = s.persistInbound(ctx, c, event)
		return err
	})
	return out, err
}

func (s *SourceControlService) authenticateInbound(ctx context.Context, d contracts.WebhookDelivery) (inboundContext, contracts.WebhookEvent, error) {
	var c inboundContext
	conn, err := s.mapConnection(ctx, d)
	if err != nil {
		return c, contracts.WebhookEvent{}, s.rejectWebhook(ctx, d)
	}
	spec, err := s.inboundSpec(d, conn)
	if err != nil {
		return c, contracts.WebhookEvent{}, s.rejectWebhook(ctx, d)
	}
	if err = s.throttleInbound(ctx, conn); err != nil {
		return c, contracts.WebhookEvent{}, err
	}
	event, err := rules.ParseWebhookEvent(spec, d.Headers, d.Body)
	if err != nil {
		return c, event, s.rejectWebhook(ctx, d)
	}
	repo, err := s.selectRepository(ctx, conn, event)
	c = inboundContext{conn: conn, repo: repo, spec: spec}
	if err != nil || !s.signatureValid(ctx, c, d) {
		return c, event, s.rejectWebhook(ctx, d)
	}
	return c, event, nil
}

func (s *SourceControlService) throttleInbound(ctx context.Context, conn contracts.Connection) error {
	var count int
	since := s.rt.Clock.Now().Add(-contracts.Seconds(secondsPerMinute))
	err := s.repo.RunTenant(ctx, conn.TenantID, func(ctx context.Context) (e error) {
		count, e = s.repo.CountInboxSince(ctx, conn.TenantID, conn.PublicID, since)
		return e
	})
	if err == nil && count >= s.cfg.WebhookRatePerMinute {
		return contracts.ErrWebhookThrottled
	}
	return err
}

func (s *SourceControlService) persistInbound(ctx context.Context, c inboundContext, event contracts.WebhookEvent) (contracts.WebhookResult, error) {
	result := contracts.WebhookResult{Status: contracts.WebhookAccepted, DeliveryID: event.DeliveryID}
	known := event.RunID != "" || event.SHA != ""
	if !known {
		result.Status = contracts.WebhookUnknown
	}
	err := s.repo.RunTenant(ctx, c.conn.TenantID, func(ctx context.Context) error {
		return s.storeInbound(ctx, c, event, result.Status)
	})
	if errors.Is(err, contracts.ErrDuplicate) {
		return contracts.WebhookResult{Status: contracts.WebhookDuplicate, DeliveryID: event.DeliveryID}, nil
	}
	if err == nil && event.SHA != "" && s.notifier != nil {
		_ = s.notifier.Notify(ctx, c.conn.TenantID, event)
	}
	return result, err
}

func (s *SourceControlService) storeInbound(ctx context.Context, c inboundContext, event contracts.WebhookEvent, outcome string) error {
	id, err := s.rt.IDs.NewID()
	if err != nil {
		return err
	}
	entry := contracts.InboxEntry{ID: id, TenantID: c.conn.TenantID, ConnectionID: c.conn.PublicID, RepositoryID: c.repo.PublicID,
		DeliveryID: event.DeliveryID, EventType: event.EventType, Outcome: outcome, ReceivedAt: s.rt.Clock.Now()}
	if err = s.repo.InsertInbox(ctx, entry); err != nil {
		return err
	}
	if err = s.applyInboundRun(ctx, c, event); err != nil {
		return err
	}
	return s.audit(ctx, auditRecord{eventType: contracts.EventWebhookReceived, tenantID: c.conn.TenantID, aggregateType: contracts.AggregateRepository, aggregateID: c.repo.PublicID,
		payload: contracts.AuditPayload{Actor: contracts.FeatureName, Provider: c.conn.Provider, DeliveryID: event.DeliveryID, EventType: event.EventType, Repository: c.repo.FullName(), Reason: outcome}})
}

func (s *SourceControlService) applyInboundRun(ctx context.Context, c inboundContext, event contracts.WebhookEvent) error {
	state, ok := rules.NormalizeRunState(event.RunState)
	if event.RunID == "" || !ok {
		return nil
	}
	ext, err := s.repo.FindExternalOwner(ctx, c.conn.TenantID, contracts.ExternalRun, c.repo.PublicID+"/"+event.RunID)
	if errors.Is(err, contracts.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	return s.applyRunStateInUnit(ctx, contracts.RunKey{TenantID: c.conn.TenantID, PublicID: ext.OwnerID}, state)
}

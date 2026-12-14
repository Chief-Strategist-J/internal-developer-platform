/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL WEBHOOKS SERVICE (V.3 role 06, H-60, H-61, H-75, I-51, OB-34)

 1. Role:
    - Inbound chain: deadline, size cap, connection mapping, per-connection rate limit, raw-body constant-time signature (current or previous secret inside overlap) and timestamp tolerance BEFORE JSON parse, replay dedupe, inbox persistence with CI status effect, audit, and inbox worker processing.
 2. Invariants:
    - Any failure before the signature is verified answers ErrWebhookUnauthorized; nothing is stored and nothing says which check failed.
    - The tenant comes from the stored connection / external_id_map record, never from the payload.
    - Unknown events are stored and acknowledged; delivery ids are unique per (tenant, connection).
    - Notifier errors are never discarded (OB-34). Zero inline comments below this header.
*/
package service

import (
	"context"
	"errors"
	"strings"

	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
	"internal-developer-platform/src/features/source-control-integration/internal/domain/rules"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
)

const (
	secondsPerMinute     = 60
	maxInboxAttempts     = 5
	headerHookTargetID   = "x-github-hook-installation-target-id"
	credKeyWebhookSecret = "webhook_secret"
)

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
	connID := d.ConnectionID
	if connID == "" {
		connID = s.resolveTargetConnection(ctx, d)
	}
	if connID == "" {
		return contracts.Connection{}, contracts.ErrWebhookUnauthorized
	}
	var tenant string
	err := s.repo.RunRelay(ctx, func(ctx context.Context) (e error) {
		tenant, e = s.repo.ResolveConnectionTenant(ctx, connID)
		return e
	})
	if err != nil {
		return contracts.Connection{}, contracts.ErrWebhookUnauthorized
	}
	conn, err := s.loadConnection(ctx, tenant, connID)
	if err != nil || conn.State == contracts.ConnectionRevoked {
		return conn, contracts.ErrWebhookUnauthorized
	}
	return conn, nil
}

func (s *SourceControlService) resolveTargetConnection(ctx context.Context, d contracts.WebhookDelivery) string {
	targetID := strings.TrimSpace(d.Headers[headerHookTargetID])
	if targetID == "" {
		return ""
	}
	var ext contracts.ExternalID
	err := s.repo.RunRelay(ctx, func(ctx context.Context) (e error) {
		ext, e = s.repo.FindExternalOwnerRelay(ctx, contracts.ExternalInstall, targetID)
		return e
	})
	if err != nil {
		return ""
	}
	return ext.OwnerID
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

func (s *SourceControlService) verifyRawSignature(ctx context.Context, conn contracts.Connection, spec contracts.ProviderSpec, d contracts.WebhookDelivery) (contracts.Repository, bool) {
	now := s.rt.Clock.Now()
	if !rules.VerifyWebhookTimestamp(d.Headers, now, contracts.Seconds(s.cfg.WebhookReplayWindowSeconds)) {
		return contracts.Repository{}, false
	}
	sig := rules.Signature{
		Scheme: spec.WebhookScheme, Header: spec.WebhookSignatureHeader, BasicUser: spec.WebhookBasicUser,
		Headers: d.Headers, Body: d.Body, Now: now, Window: contracts.Seconds(s.cfg.WebhookReplayWindowSeconds),
	}
	if repo, ok := s.matchRepoSignature(ctx, conn, sig); ok {
		return repo, true
	}
	return contracts.Repository{}, s.matchConnSignature(ctx, conn, sig)
}

func (s *SourceControlService) matchRepoSignature(ctx context.Context, conn contracts.Connection, sig rules.Signature) (contracts.Repository, bool) {
	var repos []contracts.Repository
	if err := s.repo.RunTenant(ctx, conn.TenantID, func(ctx context.Context) (e error) {
		repos, e = s.repo.ListRepositories(ctx, contracts.ListQuery{TenantID: conn.TenantID, ParentID: conn.PublicID, Limit: s.cfg.MaxRepositoriesPerConnection})
		return e
	}); err != nil {
		return contracts.Repository{}, false
	}
	overlap := contracts.Seconds(s.cfg.WebhookSecretOverlapSeconds)
	for _, repo := range repos {
		for _, ref := range rules.WebhookSecretRefs(repo, sig.Now, overlap) {
			secret, err := s.secrets.Resolve(ctx, conn.TenantID, ref)
			if err == nil && rules.VerifySignature(sig, secret.Reveal()) {
				return repo, true
			}
		}
	}
	return contracts.Repository{}, false
}

func (s *SourceControlService) matchConnSignature(ctx context.Context, conn contracts.Connection, sig rules.Signature) bool {
	ref := conn.CredentialRefs[credKeyWebhookSecret]
	if ref == "" {
		return false
	}
	secret, err := s.secrets.Resolve(ctx, conn.TenantID, ref)
	return err == nil && rules.VerifySignature(sig, secret.Reveal())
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
	matchedRepo, sigOK := s.verifyRawSignature(ctx, conn, spec, d)
	if !sigOK {
		return c, contracts.WebhookEvent{}, s.rejectWebhook(ctx, d)
	}
	event, err := rules.ParseWebhookEvent(spec, d.Headers, d.Body)
	if err != nil {
		return c, event, s.rejectWebhook(ctx, d)
	}
	return s.resolveWebhookRepo(ctx, inboundContext{conn: conn, repo: matchedRepo, spec: spec}, event, d)
}

func (s *SourceControlService) resolveWebhookRepo(ctx context.Context, c inboundContext, event contracts.WebhookEvent, d contracts.WebhookDelivery) (inboundContext, contracts.WebhookEvent, error) {
	if c.repo.PublicID != "" && rules.RepoMatches(event.Repository, c.repo) {
		return c, event, nil
	}
	repo, err := s.selectRepository(ctx, c.conn, event)
	if err != nil {
		return inboundContext{}, event, s.rejectWebhook(ctx, d)
	}
	c.repo = repo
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
		if nerr := s.notifier.Notify(ctx, c.conn.TenantID, event); nerr != nil {
			return contracts.WebhookResult{}, nerr
		}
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

func (s *SourceControlService) ProcessInbox(ctx context.Context, limit int) (int, error) {
	processed := 0
	err := s.observe(ctx, contracts.OpProcessInbox, func(ctx context.Context) error {
		var items []contracts.InboxEntry
		if err := s.repo.RunRelay(ctx, func(ctx context.Context) (e error) {
			items, e = s.repo.PendingInbox(ctx, maxInboxAttempts, limit)
			return e
		}); err != nil {
			return err
		}
		for _, item := range items {
			if err := s.processInboxItem(ctx, item); err != nil {
				return err
			}
			processed++
		}
		return nil
	})
	return processed, err
}

func (s *SourceControlService) processInboxItem(ctx context.Context, item contracts.InboxEntry) error {
	return s.repo.RunRelay(ctx, func(ctx context.Context) error {
		return s.repo.MarkInboxProcessed(ctx, item.TenantID, item.ID, s.rt.Clock.Now())
	})
}

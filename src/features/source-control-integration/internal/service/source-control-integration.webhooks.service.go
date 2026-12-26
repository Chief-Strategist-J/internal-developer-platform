/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL WEBHOOKS SERVICE (V.3 role 06, H-60, H-61, H-75, I-51, I-53, OB-34)

 1. Role:
    - Inbound chain: deadline, size cap, raw-body constant-time signature and timestamp tolerance BEFORE JSON parse, per-connection DB rate limit, replay dedupe, inbox persistence, 9-event async worker dispatch with I-53 fetch-before-process, DLQ transition at 5 attempts, and operator DLQ list/replay.
 2. Invariants:
    - Failures before signature verification answer ErrWebhookUnauthorized; tenant comes from stored connection/external_id_map, never payload.
    - Stale push/create/delete events never overwrite newer branch heads (I-53); exhausted deliveries move to DLQ with audit + OTel metric. Zero inline comments below this header.
*/
package service

import (
	"context"
	"errors"
	"strings"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
	"internal-developer-platform/src/features/source-control-integration/internal/domain/machines"
	"internal-developer-platform/src/features/source-control-integration/internal/domain/rules"
	"internal-developer-platform/src/features/source-control-integration/internal/infrastructure/ports"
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

type explorerPortRegistry interface {
	Explorer(kind string) (ports.GitExplorer, bool)
}

func (s *SourceControlService) explorerPort(kind string) (ports.GitExplorer, bool) {
	if reg, ok := s.providers.(explorerPortRegistry); ok {
		if ex, found := reg.Explorer(kind); found {
			return ex, true
		}
	}
	p, ok := s.providers.Provider(kind)
	if !ok {
		return nil, false
	}
	ex, matches := p.(ports.GitExplorer)
	return ex, matches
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
	if !s.check(ctx, contracts.SpanRulesPrefix+"webhook_timestamp", func() bool {
		return rules.VerifyWebhookTimestamp(d.Headers, now, contracts.Seconds(s.cfg.WebhookReplayWindowSeconds))
	}) {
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
			secret, err := s.resolveSecret(ctx, conn.TenantID, ref)
			if err == nil && s.check(ctx, contracts.SpanRulesPrefix+"webhook_signature", func() bool { return rules.VerifySignature(sig, secret.Reveal()) }) {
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
	secret, err := s.resolveSecret(ctx, conn.TenantID, ref)
	return err == nil && s.check(ctx, contracts.SpanRulesPrefix+"webhook_signature", func() bool { return rules.VerifySignature(sig, secret.Reveal()) })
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
	if !s.check(ctx, contracts.SpanRulesPrefix+"webhook_timestamp", func() bool {
		return rules.VerifyWebhookTimestamp(d.Headers, s.rt.Clock.Now(), contracts.Seconds(s.cfg.WebhookReplayWindowSeconds))
	}) {
		return c, contracts.WebhookEvent{}, s.rejectWebhook(ctx, d)
	}
	conn, err := s.mapConnection(ctx, d)
	if err != nil {
		return c, contracts.WebhookEvent{}, s.rejectWebhook(ctx, d)
	}
	spec, err := s.inboundSpec(d, conn)
	if err != nil {
		return c, contracts.WebhookEvent{}, s.rejectWebhook(ctx, d)
	}
	matchedRepo, sigOK := s.verifyRawSignature(ctx, conn, spec, d)
	if !sigOK {
		return c, contracts.WebhookEvent{}, s.rejectWebhook(ctx, d)
	}
	if err = s.throttleInbound(ctx, conn); err != nil {
		return c, contracts.WebhookEvent{}, err
	}
	event, err := rules.ParseWebhookEvent(spec, d.Headers, d.Body)
	if err != nil {
		return c, event, s.rejectWebhook(ctx, d)
	}
	return s.resolveWebhookRepo(ctx, inboundContext{conn: conn, repo: matchedRepo, spec: spec}, event, d)
}

func (s *SourceControlService) resolveWebhookRepo(ctx context.Context, c inboundContext, event contracts.WebhookEvent, d contracts.WebhookDelivery) (inboundContext, contracts.WebhookEvent, error) {
	if isInstallEvent(event.EventType) && event.Repository == "" && (event.InstallationID != "" || c.conn.PublicID != "") {
		return c, event, nil
	}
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

func isInstallEvent(eventType string) bool {
	return eventType == "installation" || eventType == "installation_repositories"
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
	known := rules.IsKnownWebhookEvent(event.EventType) || event.RunID != "" || event.SHA != ""
	if !known {
		result.Status = contracts.WebhookUnknown
	}
	err := s.repo.RunTenant(ctx, c.conn.TenantID, func(ctx context.Context) error {
		return s.storeInbound(ctx, c, event, result.Status)
	})
	if errors.Is(err, contracts.ErrDuplicate) {
		return contracts.WebhookResult{Status: contracts.WebhookDuplicate, DeliveryID: event.DeliveryID}, nil
	}
	return result, err
}

func (s *SourceControlService) storeInbound(ctx context.Context, c inboundContext, event contracts.WebhookEvent, outcome string) error {
	id, err := s.rt.IDs.NewID()
	if err != nil {
		return err
	}
	carrier := map[string]string{}
	instrument.InjectMap(ctx, carrier)
	entry := contracts.InboxEntry{
		ID: id, TenantID: c.conn.TenantID, ConnectionID: c.conn.PublicID, RepositoryID: c.repo.PublicID,
		DeliveryID: event.DeliveryID, EventType: event.EventType, Outcome: outcome, Event: event,
		Traceparent: carrier[contracts.TraceparentHeader], ReceivedAt: s.rt.Clock.Now(),
	}
	if err = s.repo.InsertInbox(ctx, entry); err != nil {
		return err
	}
	aggID := c.repo.PublicID
	if aggID == "" {
		aggID = c.conn.PublicID
	}
	return s.audit(ctx, auditRecord{eventType: contracts.EventWebhookReceived, tenantID: c.conn.TenantID, aggregateType: contracts.AggregateRepository, aggregateID: aggID,
		payload: contracts.AuditPayload{Actor: contracts.FeatureName, Provider: c.conn.Provider, DeliveryID: event.DeliveryID, EventType: event.EventType, Repository: c.repo.FullName(), Reason: outcome}})
}

func (s *SourceControlService) applyInboundRun(ctx context.Context, tenantID, repoPublicID string, event contracts.WebhookEvent) error {
	state, ok := rules.NormalizeRunState(event.RunState)
	if event.RunID == "" || !ok {
		return nil
	}
	ext, err := s.repo.FindExternalOwner(ctx, tenantID, contracts.ExternalRun, repoPublicID+"/"+event.RunID)
	if errors.Is(err, contracts.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	return s.applyRunStateInUnit(ctx, contracts.RunKey{TenantID: tenantID, PublicID: ext.OwnerID}, state)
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
	origin := map[string]string{contracts.TraceparentHeader: item.Traceparent}
	return instrument.LinkedRootSpan(ctx, contracts.SpanWebhookInboxItem, origin, func(ctx context.Context) error {
		stale := s.isStaleBranchDelivery(ctx, item)
		shouldNotify, err := s.applyInboxTenantSideEffects(ctx, item, stale)
		if err != nil {
			return s.failInboxItem(ctx, item, err)
		}
		if shouldNotify && !stale && item.Event.SHA != "" && s.notifier != nil {
			if err := instrument.Span(ctx, contracts.SpanPortPrefix+"change_notifier.notify", func(ctx context.Context) error {
				err := s.notifier.Notify(ctx, item.TenantID, item.Event)
				return instrument.Originate(contracts.ErrorType(err), err)
			}); err != nil {
				return s.failInboxItem(ctx, item, err)
			}
		}
		return s.repo.RunRelay(ctx, func(ctx context.Context) error {
			return s.repo.MarkInboxProcessed(ctx, item.TenantID, item.ID, s.rt.Clock.Now())
		})
	}, attribute.String("app.operation.id", item.ID))
}

func (s *SourceControlService) isStaleBranchDelivery(ctx context.Context, item contracts.InboxEntry) bool {
	ev := item.Event
	if !needsFreshnessCheck(ev) || item.RepositoryID == "" || s.outbound() != nil {
		return false
	}
	conn, repo, ok := s.loadInboxConnRepo(ctx, item)
	if !ok || !conn.Usable() || len(conn.CredentialRefs) == 0 {
		return false
	}
	ex, ok := s.explorerPort(conn.Provider)
	if !ok {
		return false
	}
	target, err := s.target(ctx, conn)
	if err != nil {
		return false
	}
	branch := strings.TrimPrefix(ev.Ref, "refs/heads/")
	detail, err := ex.GetBranch(ctx, target, repo.Owner, repo.Name, branch)
	return err == nil && detail.CommitSHA != "" && ev.SHA != "" && !strings.EqualFold(detail.CommitSHA, ev.SHA)
}

func needsFreshnessCheck(ev contracts.WebhookEvent) bool {
	if ev.DeletedBranch {
		return false
	}
	return ev.EventType == "push" || (ev.EventType == "create" && ev.RefType == "branch")
}

func (s *SourceControlService) loadInboxConnRepo(ctx context.Context, item contracts.InboxEntry) (contracts.Connection, contracts.Repository, bool) {
	var conn contracts.Connection
	var repo contracts.Repository
	err := s.repo.RunTenant(ctx, item.TenantID, func(ctx context.Context) (e error) {
		if conn, e = s.repo.GetConnection(ctx, item.TenantID, item.ConnectionID); e != nil {
			return e
		}
		repo, e = s.repo.GetRepository(ctx, item.TenantID, item.RepositoryID)
		return e
	})
	return conn, repo, err == nil
}

func (s *SourceControlService) failInboxItem(ctx context.Context, item contracts.InboxEntry, cause error) error {
	summary := rules.SanitizeErrorSummary(cause)
	markErr := s.repo.RunRelay(ctx, func(ctx context.Context) error {
		return s.repo.MarkInboxFailed(ctx, item.TenantID, item.ID, summary)
	})
	if item.Attempts+1 >= maxInboxAttempts {
		dlqErr := s.moveInboxToDeadLetter(ctx, item, summary)
		return errors.Join(cause, markErr, dlqErr)
	}
	return errors.Join(cause, markErr)
}

func (s *SourceControlService) moveInboxToDeadLetter(ctx context.Context, item contracts.InboxEntry, summary string) error {
	now := s.rt.Clock.Now()
	observability.RecordWebhookDeadLetter(ctx, item.EventType)
	return s.repo.RunTenant(ctx, item.TenantID, func(ctx context.Context) error {
		if err := s.repo.MarkInboxDeadLetter(ctx, item.TenantID, item.ID, summary, now); err != nil {
			return err
		}
		return s.audit(ctx, auditRecord{
			eventType: contracts.EventWebhookDeadLettered, tenantID: item.TenantID,
			aggregateType: contracts.AggregateWebhook, aggregateID: item.ID,
			payload: contracts.AuditPayload{
				Actor: contracts.FeatureName, DeliveryID: item.DeliveryID, EventType: item.EventType,
				Outcome: contracts.OutcomeFailure, Reason: summary,
			},
		})
	})
}

func (s *SourceControlService) applyInboxTenantSideEffects(ctx context.Context, item contracts.InboxEntry, stale bool) (bool, error) {
	shouldNotify := false
	err := s.repo.RunTenant(ctx, item.TenantID, func(ctx context.Context) error {
		conn, err := s.repo.GetConnection(ctx, item.TenantID, item.ConnectionID)
		if err != nil || conn.State == contracts.ConnectionRevoked {
			return err
		}
		if isInstallEvent(item.EventType) && item.RepositoryID == "" {
			return s.applyInstallEvent(ctx, conn, item.Event)
		}
		repo, err := s.repo.GetRepository(ctx, item.TenantID, item.RepositoryID)
		if err != nil || repo.State == contracts.RepositoryRemoved {
			return err
		}
		shouldNotify = !stale
		return s.dispatchWebhookEvent(ctx, conn, repo, item.Event, stale)
	})
	return shouldNotify, err
}

func (s *SourceControlService) dispatchWebhookEvent(ctx context.Context, conn contracts.Connection, repo contracts.Repository, ev contracts.WebhookEvent, stale bool) error {
	switch ev.EventType {
	case "push":
		return s.applyPushEvent(ctx, conn, repo, ev, stale)
	case "create":
		return s.auditRepoWebhook(ctx, conn, repo, contracts.EventRefCreated, ev)
	case "delete":
		return s.auditRepoWebhook(ctx, conn, repo, contracts.EventRefDeleted, ev)
	case "pull_request":
		return s.auditRepoWebhook(ctx, conn, repo, contracts.EventPullRequestObserved, ev)
	case "installation", "installation_repositories":
		return s.applyInstallEvent(ctx, conn, ev)
	default:
		return s.applyInboundRun(ctx, conn.TenantID, repo.PublicID, ev)
	}
}

func (s *SourceControlService) applyPushEvent(ctx context.Context, conn contracts.Connection, repo contracts.Repository, ev contracts.WebhookEvent, stale bool) error {
	if stale {
		return nil
	}
	return s.auditRepoWebhook(ctx, conn, repo, contracts.EventPushObserved, ev)
}

func (s *SourceControlService) auditRepoWebhook(ctx context.Context, conn contracts.Connection, repo contracts.Repository, eventType string, ev contracts.WebhookEvent) error {
	return s.audit(ctx, auditRecord{
		eventType: eventType, tenantID: conn.TenantID, aggregateType: contracts.AggregateRepository, aggregateID: repo.PublicID,
		payload: contracts.AuditPayload{
			Actor: contracts.FeatureName, Provider: conn.Provider, Resource: repo.PublicID,
			Repository: repo.FullName(), CommitSHA: ev.SHA, DeliveryID: ev.DeliveryID, EventType: ev.EventType, Reason: ev.Ref,
		},
	})
}

func (s *SourceControlService) applyInstallEvent(ctx context.Context, conn contracts.Connection, ev contracts.WebhookEvent) error {
	if ev.EventType == "installation" {
		if err := s.applyConnectionInstallAction(ctx, conn, ev.Action); err != nil {
			return err
		}
	}
	if ev.EventType == "installation_repositories" {
		if err := s.applyInstallRepos(ctx, conn, ev); err != nil {
			return err
		}
	}
	return s.audit(ctx, auditRecord{
		eventType: contracts.EventInstallationChanged, tenantID: conn.TenantID, aggregateType: contracts.AggregateConnection, aggregateID: conn.PublicID,
		payload: contracts.AuditPayload{
			Actor: contracts.FeatureName, Provider: conn.Provider, Resource: conn.PublicID,
			Repository: installRepoSummary(ev), DeliveryID: ev.DeliveryID, EventType: ev.EventType, Reason: ev.Action,
		},
	})
}

func (s *SourceControlService) applyConnectionInstallAction(ctx context.Context, conn contracts.Connection, action string) error {
	targetState := ""
	switch action {
	case "suspend":
		targetState = contracts.ConnectionSuspended
	case "deleted":
		targetState = contracts.ConnectionRevoked
	case "unsuspend":
		if conn.State == contracts.ConnectionSuspended {
			targetState = contracts.ConnectionActive
		}
	}
	if targetState == "" {
		return nil
	}
	return s.transitionConnInUnit(ctx, conn, targetState, "webhook:"+action)
}

func (s *SourceControlService) applyInstallRepos(ctx context.Context, conn contracts.Connection, ev contracts.WebhookEvent) error {
	for _, fullName := range ev.RepositoriesRemoved {
		if err := s.markRepoInstallState(ctx, conn, fullName, contracts.RepositoryDegraded, "webhook:installation_repositories:removed"); err != nil {
			return err
		}
	}
	for _, fullName := range ev.RepositoriesAdded {
		if err := s.markRepoInstallState(ctx, conn, fullName, contracts.RepositoryActive, "webhook:installation_repositories:added"); err != nil {
			return err
		}
	}
	return nil
}

func (s *SourceControlService) markRepoInstallState(ctx context.Context, conn contracts.Connection, fullName, targetState, reason string) error {
	repo, err := s.repo.FindRepository(ctx, conn.TenantID, conn.PublicID, fullName)
	if err != nil || repo.State == targetState || repo.State == contracts.RepositoryRemoved {
		return nil
	}
	locked, err := s.repo.LockRepository(ctx, conn.TenantID, repo.PublicID)
	if err != nil || locked.State == targetState || locked.State == contracts.RepositoryRemoved {
		return err
	}
	next, err := s.machineStep(ctx, contracts.SpanMachinePrefix+"repository", locked.State, targetState, machines.TransitionRepository)
	if err != nil {
		return nil
	}
	from := locked.State
	locked.State, locked.StateReason, locked.Version, locked.UpdatedAt = next, reason, locked.Version+1, s.rt.Clock.Now()
	if err = s.repo.UpdateRepository(ctx, locked); err != nil {
		return err
	}
	return s.audit(ctx, auditRecord{
		eventType: contracts.EventRepositoryChanged, tenantID: conn.TenantID, aggregateType: contracts.AggregateRepository, aggregateID: locked.PublicID,
		payload: contracts.AuditPayload{Actor: contracts.FeatureName, Provider: conn.Provider, Resource: locked.PublicID, Repository: fullName, FromState: from, ToState: next, Reason: reason},
	})
}

func installRepoSummary(ev contracts.WebhookEvent) string {
	all := make([]string, 0, len(ev.RepositoriesAdded)+len(ev.RepositoriesRemoved))
	all = append(all, ev.RepositoriesAdded...)
	all = append(all, ev.RepositoriesRemoved...)
	return strings.Join(all, ",")
}

func (s *SourceControlService) transitionConnInUnit(ctx context.Context, conn contracts.Connection, targetState, reason string) error {
	locked, err := s.repo.LockConnection(ctx, conn.TenantID, conn.PublicID)
	if err != nil || locked.State == targetState || machines.ConnectionTerminal(locked.State) {
		return err
	}
	next, err := s.machineStep(ctx, contracts.SpanMachinePrefix+"connection", locked.State, targetState, machines.TransitionConnection)
	if err != nil {
		return err
	}
	from := locked.State
	locked.State, locked.StateReason, locked.Version, locked.UpdatedAt = next, reason, locked.Version+1, s.rt.Clock.Now()
	if err = s.repo.UpdateConnection(ctx, locked); err != nil {
		return err
	}
	return s.audit(ctx, auditRecord{
		eventType: contracts.EventConnectionState, tenantID: locked.TenantID, aggregateType: contracts.AggregateConnection, aggregateID: locked.PublicID,
		payload: contracts.AuditPayload{Actor: contracts.FeatureName, Provider: locked.Provider, FromState: from, ToState: next, Reason: reason},
	})
}

func (s *SourceControlService) ListDeadLetters(ctx context.Context, q contracts.ListQuery) ([]contracts.DeadLetterItem, error) {
	var out []contracts.DeadLetterItem
	err := s.observe(ctx, contracts.OpListWebhookDLQ, func(ctx context.Context) error {
		return s.repo.RunTenant(ctx, q.TenantID, func(ctx context.Context) error {
			rows, e := s.repo.ListDeadLetters(ctx, q)
			if e != nil {
				return e
			}
			out = make([]contracts.DeadLetterItem, 0, len(rows))
			for _, row := range rows {
				out = append(out, contracts.DeadLetterItem{
					ID: row.ID, ConnectionID: row.ConnectionID, RepositoryID: row.RepositoryID,
					DeliveryID: row.DeliveryID, EventType: row.EventType, Outcome: row.Outcome,
					Attempts: row.Attempts, LastError: row.LastError, ReceivedAt: row.ReceivedAt, DeadLetteredAt: row.DeadLetteredAt,
				})
			}
			return nil
		})
	})
	return out, err
}

func (s *SourceControlService) ReplayDeadLetter(ctx context.Context, cmd contracts.ReplayWebhookCommand) (contracts.DeadLetterItem, error) {
	var out contracts.DeadLetterItem
	err := s.observe(ctx, contracts.OpReplayWebhookDLQ, func(ctx context.Context) error {
		if cmd.TenantID == "" || cmd.InboxID == "" {
			return contracts.ErrInvalid
		}
		return s.repo.RunTenant(ctx, cmd.TenantID, func(ctx context.Context) error {
			entry, e := s.repo.GetInboxEntry(ctx, cmd.TenantID, cmd.InboxID)
			if e != nil {
				return e
			}
			if entry.DeadLetteredAt == nil {
				return contracts.ErrNotFound
			}
			if e = s.repo.ReplayDeadLetter(ctx, cmd.TenantID, cmd.InboxID); e != nil {
				return e
			}
			out = contracts.DeadLetterItem{
				ID: entry.ID, ConnectionID: entry.ConnectionID, RepositoryID: entry.RepositoryID,
				DeliveryID: entry.DeliveryID, EventType: entry.EventType, Outcome: entry.Outcome, ReceivedAt: entry.ReceivedAt,
			}
			return s.audit(ctx, auditRecord{
				eventType: contracts.EventWebhookReplayed, tenantID: cmd.TenantID, aggregateType: contracts.AggregateWebhook, aggregateID: entry.ID,
				payload: contracts.AuditPayload{Actor: cmd.Actor, DeliveryID: entry.DeliveryID, EventType: entry.EventType},
			})
		})
	})
	return out, err
}

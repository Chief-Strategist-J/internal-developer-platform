/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INCIDENT MANAGEMENT SERVICE (V.3 role 06, I-51, I-52, P0-02)

 1. Role:
    - Webhook authentication and durable receipt, operator acknowledge/resolve/list.
 2. Invariants:
    - The credential is checked in constant time before the body is parsed; the tenant comes from the credential.
    - Ids and clock are injected; no env or goroutines. Zero inline comments below this header.
*/
package service

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"regexp"
	"strings"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/incident-management/internal/contracts"
	"internal-developer-platform/src/features/incident-management/internal/domain/machines"
	"internal-developer-platform/src/features/incident-management/internal/domain/rules"
	"internal-developer-platform/src/features/incident-management/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

type Deps struct {
	Repo    ports.Repository
	Pager   ports.Pager
	Runtime contracts.Runtime
	Config  contracts.Config

	Schedule ports.ScheduleReader
}

type IncidentService struct {
	repo      ports.Repository
	pager     ports.Pager
	rt        contracts.Runtime
	cfg       contracts.Config
	tokens    []contracts.WebhookToken
	targets   map[string]contracts.Target
	appLookup ports.IncidentAppLookupPort
	members   contracts.MemberLookup
	secrets   contracts.OncallSecrets
	audit     contracts.AuditRecorder
	schedule  ports.ScheduleReader
}

func (s *IncidentService) SetAppLookup(l ports.IncidentAppLookupPort) {
	s.appLookup = l
}

func NewIncidentService(d Deps) *IncidentService {
	cfg := d.Config.WithDefaults()
	return &IncidentService{
		schedule: d.Schedule,
		repo:     d.Repo, pager: d.Pager, rt: d.Runtime, cfg: cfg,
		tokens:  contracts.ParseWebhookTokens(cfg.WebhookTokens, cfg.MinTokenLength),
		targets: contracts.ParsePagerTargets(cfg.PagerTargets),
	}
}

func (s *IncidentService) observe(ctx context.Context, op string, fn func(context.Context) error) error {
	return contracts.ToPortError(instrument.HelperSpan(ctx, contracts.SpanServicePrefix+op, func(ctx context.Context) error {
		err := fn(ctx)
		return instrument.Originate(contracts.ErrorType(err), err)
	}))
}

func role(name, op string) instrument.RoleSpanSpec {
	return instrument.RoleSpanSpec{Feature: contracts.FeatureName, Role: name, Op: op, MinDepth: instrument.D2}
}

func typed(err error) error { return instrument.Originate(contracts.ErrorType(err), err) }

func (s *IncidentService) decodeWebhook(ctx context.Context, body []byte) (hook contracts.Webhook, err error) {
	err = instrument.WrapRole(ctx, role("schema", "decode_webhook"), func(context.Context) error {
		hook, err = contracts.DecodeWebhook(body, s.cfg)
		return typed(err)
	})
	return hook, err
}

func (s *IncidentService) normalizeCommand(ctx context.Context, cmd contracts.Command) (out contracts.Command, err error) {
	err = instrument.WrapRole(ctx, role("schema", "normalize_command"), func(context.Context) error {
		out, err = contracts.NormalizeCommand(cmd)
		return typed(err)
	})
	return out, err
}

func (s *IncidentService) normalizeList(ctx context.Context, q contracts.ListQuery) (out contracts.ListQuery, err error) {
	err = instrument.WrapRole(ctx, role("schema", "normalize_list"), func(context.Context) error {
		out, err = contracts.NormalizeList(q, s.cfg)
		return typed(err)
	})
	return out, err
}

func (s *IncidentService) nextState(ctx context.Context, from, command string) (to string, err error) {
	err = instrument.WrapRole(ctx, role("machine", "transition"), func(ctx context.Context) error {
		to, err = machines.Transition(from, command)
		instrument.AddEvent(ctx, "machine.transition", attribute.String("from", from), attribute.String("to", to))
		return typed(err)
	})
	return to, err
}

func (s *IncidentService) Authenticate(credential string) (string, error) {
	digest := sha256.Sum256([]byte(credential))
	tenant := ""
	for _, token := range s.tokens {
		if subtle.ConstantTimeCompare(digest[:], token.Digest[:]) == 1 {
			tenant = token.TenantID
		}
	}
	if tenant == "" {
		return "", contracts.ErrUnauthenticated
	}
	return tenant, nil
}

func (s *IncidentService) AuthenticateWebhook(ctx context.Context, in contracts.WebhookAuthInput) (tenant string, err error) {
	err = s.observe(ctx, "authenticate_webhook", func(ctx context.Context) error {
		if !contracts.VerifyWebhookTimestamp(in.Timestamp, s.rt.Clock.Now(), s.cfg.WebhookReplayWindow) {
			return contracts.ErrUnauthenticated
		}
		return instrument.WrapRole(ctx, role("rules", "verify_webhook_hmac"), func(context.Context) error {
			tenant, err = s.matchWebhookTenant(in)
			return typed(err)
		})
	})
	return tenant, err
}

func (s *IncidentService) matchWebhookTenant(in contracts.WebhookAuthInput) (string, error) {
	digest := sha256.Sum256([]byte(in.Credential))
	matched := ""
	for _, token := range s.tokens {
		credOK := in.Credential != "" && subtle.ConstantTimeCompare(digest[:], token.Digest[:]) == 1
		hmacOK := rules.VerifyWebhookHMAC(in.Body, in.Signature, token.Secret)
		if credOK && hmacOK {
			matched = token.TenantID
		}
	}
	if matched == "" {
		return "", contracts.ErrUnauthenticated
	}
	return matched, nil
}

func (s *IncidentService) emitOutbox(ctx context.Context, tenantID, aggType, aggID, eventType string) error {
	id, err := s.rt.IDs.NewID()
	if err != nil {
		return instrument.FromExternal(err)
	}
	return s.repo.AppendOutbox(ctx, contracts.OutboxEvent{
		ID: id, TenantID: tenantID, AggregateType: aggType, AggregateID: aggID,
		EventType: eventType, Payload: map[string]string{"aggregate_id": aggID}, OccurredAt: s.rt.Clock.Now(),
	})
}

func (s *IncidentService) Receive(ctx context.Context, tenantID string, body []byte) error {
	return s.observe(ctx, "receive", func(ctx context.Context) error {
		if _, err := s.decodeWebhook(ctx, body); err != nil {
			return err
		}
		now := s.rt.Clock.Now()
		delivery := contracts.Delivery{TenantID: tenantID, ID: contracts.Hash(string(body)), Body: body, ReceivedAt: now}
		return s.repo.RunTenant(ctx, tenantID, func(ctx context.Context) error {
			if err := s.repo.SaveDelivery(ctx, delivery, now.Add(-s.cfg.DedupWindow)); err != nil {
				return err
			}
			return s.emitOutbox(ctx, tenantID, "webhook_inbox", delivery.ID, "incident-management.webhook.received.v1")
		})
	})
}

func (s *IncidentService) record(ctx context.Context, inc contracts.Incident, kind string, detail map[string]string) error {
	id, err := s.rt.IDs.NewID()
	if err != nil {
		return instrument.FromExternal(err)
	}
	return s.repo.AppendTimeline(ctx, contracts.TimelineEntry{
		ID: id, TenantID: inc.TenantID, IncidentID: inc.ID, Kind: kind, Detail: detail, OccurredAt: s.rt.Clock.Now(),
	})
}

func (s *IncidentService) command(ctx context.Context, cmd contracts.Command, name string, apply func(*contracts.Incident)) (contracts.Incident, error) {
	var out contracts.Incident
	err := s.observe(ctx, name, func(ctx context.Context) error {
		cmd, err := s.normalizeCommand(ctx, cmd)
		if err != nil {
			return err
		}
		return s.repo.RunTenant(ctx, cmd.TenantID, func(ctx context.Context) error {
			out, err = s.transition(ctx, cmd, name, apply)
			return err
		})
	})
	return out, err
}

func (s *IncidentService) transition(ctx context.Context, cmd contracts.Command, name string, apply func(*contracts.Incident)) (contracts.Incident, error) {
	inc, err := s.repo.LockIncident(ctx, cmd.TenantID, cmd.IncidentID)
	if err != nil {
		return inc, err
	}
	if inc.Version != cmd.ExpectedVersion {
		return inc, contracts.ErrVersionConflict
	}
	if inc.State, err = s.nextState(ctx, inc.State, name); err != nil {
		return inc, err
	}
	inc.Version++
	inc.NextEscalationAt = nil
	apply(&inc)
	if err = s.repo.UpdateIncident(ctx, inc); err != nil {
		return inc, err
	}
	kind := map[string]string{contracts.CommandAcknowledge: contracts.EntryAcknowledged, contracts.CommandResolve: contracts.EntryResolved}[name]
	if err = s.record(ctx, inc, kind, map[string]string{"actor": cmd.Actor}); err != nil {
		return inc, err
	}
	return inc, s.emitOutbox(ctx, inc.TenantID, "incident", inc.ID, "incident-management.incident."+kind+".v1")
}

func (s *IncidentService) Acknowledge(ctx context.Context, cmd contracts.Command) (contracts.Incident, error) {
	now := s.rt.Clock.Now()
	return s.command(ctx, cmd, contracts.CommandAcknowledge, func(inc *contracts.Incident) {
		inc.AcknowledgedAt, inc.AcknowledgedBy = &now, cmd.Actor
	})
}

func (s *IncidentService) Resolve(ctx context.Context, cmd contracts.Command) (contracts.Incident, error) {
	now := s.rt.Clock.Now()
	return s.command(ctx, cmd, contracts.CommandResolve, func(inc *contracts.Incident) {
		inc.ResolvedAt, inc.ResolvedBy = &now, cmd.Actor
		if rules.RequiresPostMortem(inc.Severity) {
			review, actions := now.Add(s.cfg.PostMortemReview), now.Add(s.cfg.PostMortemActions)
			inc.PostMortemReviewDueAt, inc.PostMortemActionsDueAt = &review, &actions
		}
	})
}

func (s *IncidentService) List(ctx context.Context, q contracts.ListQuery) ([]contracts.Incident, error) {
	var out []contracts.Incident
	err := s.observe(ctx, "list", func(ctx context.Context) error {
		q, err := s.normalizeList(ctx, q)
		if err != nil {
			return err
		}
		return s.repo.RunTenant(ctx, q.TenantID, func(ctx context.Context) error {
			out, err = s.repo.ListIncidents(ctx, q)
			return err
		})
	})
	return out, err
}

var incidentAppIDRe = regexp.MustCompile(`^app_[0-9a-f]{26}$`)

func (s *IncidentService) ListByApp(ctx context.Context, q contracts.AppIncidentQuery) ([]contracts.Incident, error) {
	var out []contracts.Incident
	err := s.observe(ctx, "list_by_app", func(ctx context.Context) error {
		if err := validateAppIncQuery(&q); err != nil {
			return err
		}
		if err := s.resolveAppName(ctx, &q); err != nil {
			return err
		}
		return s.runListByAppTx(ctx, q, &out)
	})
	return out, err
}

func (s *IncidentService) resolveAppName(ctx context.Context, q *contracts.AppIncidentQuery) error {
	if s.appLookup == nil {
		return nil
	}
	return instrument.WrapRole(ctx, role("port", "get_app_name"), func(ctx context.Context) error {
		name, ok, err := s.appLookup.GetAppName(ctx, q.TenantID, q.AppID)
		if err != nil {
			return instrument.FromExternal(err)
		}
		if !ok {
			return typed(sharedErrors.NewNotFoundError("application not found"))
		}
		q.AppName = name
		return nil
	})
}

func validateAppIncQuery(q *contracts.AppIncidentQuery) error {
	if !incidentAppIDRe.MatchString(strings.TrimSpace(q.AppID)) {
		return sharedErrors.NewValidationError("appId must match ^app_[0-9a-f]{26}$").AtQuery("appId")
	}
	q.Status = strings.ToUpper(strings.TrimSpace(q.Status))
	if q.Status != "" && q.Status != "OPEN" && q.Status != "ACKNOWLEDGED" && q.Status != "RESOLVED" {
		return sharedErrors.NewValidationError("status must be OPEN, ACKNOWLEDGED, or RESOLVED").AtQuery("status")
	}
	return nil
}

func (s *IncidentService) runListByAppTx(ctx context.Context, q contracts.AppIncidentQuery, out *[]contracts.Incident) error {
	store, ok := s.repo.(ports.AppIncidentStore)
	if !ok {
		return instrument.NewError("internal", "incident store cannot list by application")
	}
	return s.repo.RunTenant(ctx, q.TenantID, func(ctx context.Context) error {
		found, err := store.ListIncidentsByService(ctx, q)
		*out = found
		return err
	})
}

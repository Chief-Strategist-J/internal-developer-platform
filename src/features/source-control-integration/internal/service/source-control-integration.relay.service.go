/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL RELAY, CATALOGUE AND LEGACY IMPORT SERVICE (V.3 role 06, DM-102)

 1. Role:
    - Outbox relay to the audit trail, provider catalogue and repository URL detection, one-time import of the legacy static git settings.
 2. Invariants:
    - Relay delivery is at-least-once; a publish failure leaves that aggregate unpublished and the rest of the batch proceeds (I-153).
    - The legacy import runs only when no connection exists for the tenant; afterwards the registry is the source of truth.
    - Zero inline comments below this header.
*/
package service

import (
	"context"
	"errors"

	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
	"internal-developer-platform/src/features/source-control-integration/internal/domain/rules"
	"internal-developer-platform/src/infra/observability/instrument"
)

func (s *SourceControlService) relayOne(ctx context.Context, ev contracts.OutboxEvent) (published bool, err error) {
	origin := map[string]string{contracts.TraceparentHeader: ev.Headers.Traceparent}
	err = instrument.LinkedRootSpan(ctx, contracts.SpanRelayEvent, origin, func(ctx context.Context) error {
		if err := instrument.ProducerSpan(instrument.ExtractMap(ctx, origin), contracts.SpanPublishPrefix+ev.Type, func(ctx context.Context) error {
			instrument.InjectMap(ctx, origin)
			ev.Headers.Traceparent = origin[contracts.TraceparentHeader]
			err := s.publisher.Publish(ctx, ev)
			return instrument.Originate(contracts.ErrorType(err), err)
		}); err != nil {
			return err
		}
		published = true
		return s.repo.MarkPublished(ctx, ev.TenantID, ev.ID)
	})
	return published, err
}

func (s *SourceControlService) relayClaimed(ctx context.Context, pending []contracts.OutboxEvent) (relayed int, failed []error, err error) {
	blocked := map[[3]string]bool{}
	for _, ev := range pending {
		aggregate := [3]string{ev.TenantID, ev.AggregateType, ev.AggregateID}
		if blocked[aggregate] {
			continue
		}
		published, err := s.relayOne(ctx, ev)
		if err == nil {
			relayed++
			continue
		}
		if published {
			return relayed, failed, err
		}
		blocked[aggregate] = true
		failed = append(failed, err)
	}
	return relayed, failed, nil
}

func (s *SourceControlService) RelayPending(ctx context.Context, limit int) (int, error) {
	relayed := 0
	var failed []error
	err := s.observe(ctx, contracts.OpRelayPending, func(ctx context.Context) error {
		if s.publisher == nil {
			return nil
		}
		if err := s.repo.RunRelay(ctx, func(ctx context.Context) error {
			pending, err := s.repo.ClaimPending(ctx, limit)
			if err != nil {
				return err
			}
			if relayed, failed, err = s.relayClaimed(ctx, pending); err != nil {
				return err
			}
			if err = s.repo.PruneInbox(ctx, s.rt.Clock.Now().Add(-contracts.Days(s.cfg.InboxRetentionDays))); err != nil {
				return err
			}
			return s.repo.PrunePublished(ctx, contracts.Days(s.cfg.OutboxRetentionDays))
		}); err != nil {
			relayed = 0
			return err
		}
		return errors.Join(failed...)
	})
	return relayed, err
}

func (s *SourceControlService) Providers() []contracts.ProviderSpec {
	out := make([]contracts.ProviderSpec, 0, len(s.cfg.Providers))
	for _, kind := range s.cfg.ProviderTypes() {
		if spec, ok := s.cfg.Provider(kind); ok {
			out = append(out, spec)
		}
	}
	return out
}

func (s *SourceControlService) CISystems() []contracts.CISpec {
	out := make([]contracts.CISpec, 0, len(s.cfg.CISystems))
	for _, id := range s.cfg.CISystemIDs() {
		if spec, ok := s.cfg.CI(id); ok {
			out = append(out, spec)
		}
	}
	return out
}

func (s *SourceControlService) Detect(tenantID, rawURL string) (contracts.DetectedRepository, error) {
	return rules.DetectRepository(rawURL, s.cfg, s.cfg.HostsFor(tenantID))
}

func (s *SourceControlService) ImportLegacy(ctx context.Context) error {
	legacy := s.cfg.Legacy
	if legacy.TenantID == "" || legacy.CredentialRef == "" {
		return nil
	}
	return s.observe(ctx, contracts.OpImportLegacy, func(ctx context.Context) error {
		existing, err := s.ListConnections(ctx, contracts.ListQuery{TenantID: legacy.TenantID, Limit: 1})
		if err != nil || len(existing) > 0 {
			return err
		}
		_, err = s.RegisterConnection(ctx, contracts.RegisterConnection{
			TenantID: legacy.TenantID, Actor: contracts.FeatureName, Provider: legacy.Provider, Name: "platform", BaseURL: legacy.BaseURL,
			AuthScheme: contracts.AuthToken, CredentialRefs: map[string]string{contracts.CredentialKeyToken: legacy.CredentialRef}, Origin: contracts.OriginLegacy,
		})
		return err
	})
}

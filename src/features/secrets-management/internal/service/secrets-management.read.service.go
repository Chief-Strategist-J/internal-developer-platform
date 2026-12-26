/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SECRETS MANAGEMENT READ AND RELAY OPERATIONS (V.3 role 06, P0-01, D-03)

 1. Role:
    - ReadSecret for a bound workload subject, ListSecrets metadata, RelayPending outbox publication.
 2. Invariants:
    - Allowed and denied reads are both audited; the value is zeroized if the access event cannot commit.
    - Relay delivery is at-least-once; a publish failure leaves that aggregate unpublished and the rest of the batch proceeds (I-153). Zero inline comments below this header.
*/
package service

import (
	"context"
	"errors"

	"internal-developer-platform/src/features/secrets-management/internal/contracts"
	"internal-developer-platform/src/features/secrets-management/internal/domain/rules"
	"internal-developer-platform/src/features/secrets-management/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability/instrument"
)

func (s *SecretsService) authorizeRead(ctx context.Context, cmd contracts.AccessCommand) (contracts.Secret, error) {
	secret, err := s.repo.LockSecret(ctx, cmd.TenantID, cmd.Path)
	if err != nil {
		return secret, err
	}
	bound, err := s.repo.HasBinding(ctx, contracts.Binding{TenantID: cmd.TenantID, SecretID: secret.ID, Subject: cmd.Subject})
	if err != nil {
		return secret, err
	}
	return secret, decide(ctx, "secret_read", func() error { return rules.DecideRead(secret, bound) })
}

func (s *SecretsService) auditRead(ctx context.Context, secret contracts.Secret, cmd contracts.AccessCommand, denied error) error {
	record := secretRecord(contracts.EventSecretAccessed, secret, cmd.Actor)
	record.payload.SubjectKind, record.payload.SubjectRef = cmd.Subject.Kind, cmd.Subject.Ref
	var reason *contracts.DomainError
	if errors.As(denied, &reason) {
		record.eventType = contracts.EventAccessDenied
		record.payload.Outcome, record.payload.Reason = contracts.OutcomeDenied, reason.Code
	}
	return s.audit(ctx, record)
}

func isDenial(err error) bool {
	return errors.Is(err, contracts.ErrRevoked) || errors.Is(err, contracts.ErrNotBound)
}

func (s *SecretsService) loadForRead(ctx context.Context, cmd contracts.AccessCommand) (secret contracts.Secret, active contracts.SecretVersion, err error) {
	var denied error
	err = s.repo.RunTenant(ctx, cmd.TenantID, func(ctx context.Context) (e error) {
		secret, e = s.authorizeRead(ctx, cmd)
		if isDenial(e) {
			denied = e
			return s.auditRead(ctx, secret, cmd, e)
		}
		if e != nil {
			return e
		}
		active, e = s.currentVersion(ctx, secret)
		return e
	})
	if err == nil {
		err = denied
	}
	return secret, active, err
}

func (s *SecretsService) currentVersion(ctx context.Context, secret contracts.Secret) (contracts.SecretVersion, error) {
	versions, err := s.repo.ListVersions(ctx, secret.TenantID, secret.ID)
	if err != nil {
		return contracts.SecretVersion{}, err
	}
	for _, v := range versions {
		if v.Version == secret.CurrentVersion {
			return v, nil
		}
	}
	return contracts.SecretVersion{}, contracts.ErrNotFound
}

func (s *SecretsService) commitAccess(ctx context.Context, cmd contracts.AccessCommand, version int) error {
	var denied error
	err := s.repo.RunTenant(ctx, cmd.TenantID, func(ctx context.Context) error {
		secret, e := s.authorizeRead(ctx, cmd)
		if isDenial(e) {
			denied = e
		} else if e != nil {
			return e
		}
		secret.CurrentVersion = version
		return s.auditRead(ctx, secret, cmd, denied)
	})
	if err == nil {
		err = denied
	}
	return err
}

func (s *SecretsService) ReadSecret(ctx context.Context, cmd contracts.AccessCommand) (contracts.SecretValue, error) {
	var value contracts.SecretValue
	err := s.observe(ctx, contracts.OpReadSecret, func(ctx context.Context) error {
		cmd, err := contracts.NormalizeAccess(cmd, s.cfg)
		if err != nil {
			return err
		}
		secret, version, err := s.loadForRead(ctx, cmd)
		if err != nil {
			return err
		}
		binding := ports.Binding{TenantID: secret.TenantID, Path: secret.Path, Version: version.Version}
		opened, err := s.keys.Open(ctx, version.Envelope, binding)
		if err != nil {
			return err
		}
		if err = s.commitAccess(ctx, cmd, version.Version); err != nil {
			opened.Zeroize()
			return err
		}
		value = opened
		return nil
	})
	return value, err
}

func (s *SecretsService) ListSecrets(ctx context.Context, q contracts.ListQuery) ([]contracts.Secret, error) {
	var out []contracts.Secret
	err := s.observe(ctx, contracts.OpListSecrets, func(ctx context.Context) error {
		q, err := contracts.NormalizeList(q, s.cfg)
		if err != nil {
			return err
		}
		return s.repo.RunTenant(ctx, q.TenantID, func(ctx context.Context) (e error) {
			out, e = s.repo.ListSecrets(ctx, q)
			return e
		})
	})
	return out, err
}

func (s *SecretsService) relayOne(ctx context.Context, ev contracts.OutboxEvent) (published bool, err error) {
	origin := map[string]string{contracts.TraceparentHeader: ev.Headers.Traceparent}
	err = instrument.LinkedRootSpan(ctx, contracts.SpanRelayEvent, origin, func(ctx context.Context) error {
		if err := s.publishTraced(ctx, ev, origin); err != nil {
			return err
		}
		published = true
		return s.repo.MarkPublished(ctx, ev.TenantID, ev.ID)
	})
	return published, err
}

func (s *SecretsService) publishTraced(ctx context.Context, ev contracts.OutboxEvent, origin map[string]string) error {
	return instrument.ProducerSpan(instrument.ExtractMap(ctx, origin), contracts.SpanPublishPrefix+ev.Type, func(ctx context.Context) error {
		carrier := map[string]string{}
		instrument.InjectMap(ctx, carrier)
		ev.Headers.Traceparent = carrier[contracts.TraceparentHeader]
		err := s.publisher.Publish(ctx, ev)
		return instrument.Originate(contracts.ErrorType(err), err)
	})
}

func (s *SecretsService) RelayPending(ctx context.Context, limit int) (int, error) {
	relayed := 0
	var failed []error
	err := s.observe(ctx, contracts.OpRelayPending, func(ctx context.Context) error {
		if s.publisher == nil {
			return nil
		}
		if err := s.repo.RunRelay(ctx, func(ctx context.Context) (err error) {
			relayed, failed, err = s.relayClaimed(ctx, limit)
			return err
		}); err != nil {
			relayed = 0
			return err
		}
		return errors.Join(failed...)
	})
	return relayed, err
}

func (s *SecretsService) relayClaimed(ctx context.Context, limit int) (relayed int, failed []error, err error) {
	pending, err := s.repo.ClaimPending(ctx, limit)
	if err != nil {
		return 0, nil, err
	}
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
	return relayed, failed, s.repo.PrunePublished(ctx, contracts.Days(s.cfg.OutboxRetentionDays))
}

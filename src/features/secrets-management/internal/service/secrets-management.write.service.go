/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SECRETS MANAGEMENT WRITE OPERATIONS (V.3 role 06, DM-102, P0-02)

 1. Role:
    - RegisterTenantKey, CreateSecret, PutVersion, BindSubject and the RevokeSecret kill switch.
 2. Invariants:
    - A new version deprecates the previous active one in the same unit of work; a concurrent change aborts with a version conflict.
    - Revocation is terminal for the secret and all its versions. Zero inline comments below this header.
*/
package service

import (
	"context"
	"errors"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/secrets-management/internal/contracts"
	"internal-developer-platform/src/features/secrets-management/internal/domain/machines"
	"internal-developer-platform/src/features/secrets-management/internal/domain/rules"
	"internal-developer-platform/src/features/secrets-management/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability/instrument"
)

func (s *SecretsService) RegisterTenantKey(ctx context.Context, cmd contracts.KeyCommand) error {
	return s.observe(ctx, contracts.OpRegisterKey, func(ctx context.Context) error {
		cmd, err := contracts.NormalizeKey(cmd)
		if err != nil {
			return err
		}
		id, err := s.rt.IDs.NewID()
		if err != nil {
			return err
		}
		key := contracts.TenantKey{ID: id, TenantID: cmd.TenantID, KeyURI: cmd.KeyURI, State: contracts.StateActive, CreatedAt: s.rt.Clock.Now()}
		return s.repo.RunTenant(ctx, cmd.TenantID, func(ctx context.Context) error {
			if err := s.repo.InsertTenantKey(ctx, key); err != nil {
				return err
			}
			return s.audit(ctx, auditRecord{
				eventType: contracts.EventTenantKeyAdded, tenantID: key.TenantID,
				aggregateType: contracts.AggregateTenantKey, aggregateID: key.ID,
				payload: contracts.AuditPayload{Actor: cmd.Actor, Outcome: contracts.OutcomeSuccess},
			})
		})
	})
}

const publicIDPrefix = "sec_"

func (s *SecretsService) resolveRef(ctx context.Context, ref contracts.SecretRef) (contracts.SecretRef, error) {
	if ref.PublicID == "" {
		return ref, nil
	}
	err := s.repo.RunTenant(ctx, ref.TenantID, func(ctx context.Context) error {
		secret, err := s.repo.SecretByPublicID(ctx, ref.TenantID, ref.PublicID)
		ref.Path = secret.Path
		return err
	})
	return ref, err
}

func checkVersion(secret contracts.Secret, expected int) error {
	if expected != 0 && secret.CurrentVersion != expected {
		return contracts.ErrVersionConflict
	}
	return nil
}

func (s *SecretsService) tenantKey(ctx context.Context, tenantID string) (contracts.TenantKey, error) {
	key, err := s.repo.ActiveTenantKey(ctx, tenantID)
	if errors.Is(err, contracts.ErrNotFound) {
		return key, contracts.ErrNoTenantKey
	}
	if err != nil {
		return key, err
	}
	return key, decide(ctx, "tenant_key", func() error { return rules.CheckTenantKey(tenantID, key) })
}

func (s *SecretsService) seal(ctx context.Context, key contracts.TenantKey, cmd contracts.WriteCommand, secret contracts.Secret) (contracts.SecretVersion, error) {
	id, err := s.rt.IDs.NewID()
	if err != nil {
		return contracts.SecretVersion{}, err
	}
	binding := ports.Binding{TenantID: secret.TenantID, Path: secret.Path, Version: secret.CurrentVersion}
	envelope, err := s.keys.Seal(ctx, key.KeyURI, cmd.Value, binding)
	return contracts.SecretVersion{
		ID: id, TenantID: secret.TenantID, SecretID: secret.ID, Version: secret.CurrentVersion,
		State: machines.VersionActive, Envelope: envelope, CreatedAt: s.rt.Clock.Now(),
	}, err
}

func (s *SecretsService) newSecret(ref contracts.SecretRef) (contracts.Secret, error) {
	id, idErr := s.rt.IDs.NewID()
	publicID, publicErr := s.rt.IDs.NewID()
	now := s.rt.Clock.Now()
	return contracts.Secret{
		ID: id, TenantID: ref.TenantID, PublicID: publicIDPrefix + publicID, Path: ref.Path, Type: contracts.SecretTypeStatic,
		State: contracts.StateActive, CurrentVersion: 1, CreatedAt: now, UpdatedAt: now,
	}, errors.Join(idErr, publicErr)
}

func (s *SecretsService) CreateSecret(ctx context.Context, cmd contracts.WriteCommand) (contracts.Secret, error) {
	var secret contracts.Secret
	err := s.observe(ctx, contracts.OpCreateSecret, func(ctx context.Context) error {
		cmd, err := contracts.NormalizeWrite(cmd, s.cfg)
		if err != nil {
			return err
		}
		if secret, err = s.newSecret(cmd.SecretRef); err != nil {
			return err
		}
		var key contracts.TenantKey
		err = s.repo.RunTenant(ctx, cmd.TenantID, func(ctx context.Context) (e error) {
			key, e = s.tenantKey(ctx, cmd.TenantID)
			return e
		})
		if err != nil {
			return err
		}
		version, err := s.seal(ctx, key, cmd, secret)
		if err != nil {
			return err
		}
		return s.persistNew(ctx, secret, version, cmd.Actor)
	})
	return secret, err
}

func (s *SecretsService) persistNew(ctx context.Context, secret contracts.Secret, version contracts.SecretVersion, actor string) error {
	return s.repo.RunTenant(ctx, secret.TenantID, func(ctx context.Context) error {
		if err := s.repo.InsertSecret(ctx, secret); err != nil {
			return err
		}
		if err := s.repo.InsertVersion(ctx, version); err != nil {
			return err
		}
		return s.audit(ctx, secretRecord(contracts.EventSecretCreated, secret, actor))
	})
}

func (s *SecretsService) nextVersion(ctx context.Context, ref contracts.SecretRef) (secret contracts.Secret, key contracts.TenantKey, err error) {
	err = s.repo.RunTenant(ctx, ref.TenantID, func(ctx context.Context) (e error) {
		if secret, e = s.repo.GetSecret(ctx, ref.TenantID, ref.Path); e != nil {
			return e
		}
		if e = checkVersion(secret, ref.ExpectedVersion); e != nil {
			return e
		}
		if e = decide(ctx, "secret_change", func() error { return rules.DecideChange(secret) }); e != nil {
			return e
		}
		key, e = s.tenantKey(ctx, ref.TenantID)
		return e
	})
	secret.CurrentVersion++
	return secret, key, err
}

func (s *SecretsService) PutVersion(ctx context.Context, cmd contracts.WriteCommand) (contracts.Secret, error) {
	var secret contracts.Secret
	err := s.observe(ctx, contracts.OpPutVersion, func(ctx context.Context) error {
		ref, err := s.resolveRef(ctx, cmd.SecretRef)
		if err != nil {
			return err
		}
		cmd.SecretRef = ref
		if cmd, err = contracts.NormalizeWrite(cmd, s.cfg); err != nil {
			return err
		}
		var key contracts.TenantKey
		if secret, key, err = s.nextVersion(ctx, cmd.SecretRef); err != nil {
			return err
		}
		version, err := s.seal(ctx, key, cmd, secret)
		if err != nil {
			return err
		}
		secret.UpdatedAt = version.CreatedAt
		return s.persistVersion(ctx, secret, version, cmd.Actor)
	})
	return secret, err
}

func (s *SecretsService) persistVersion(ctx context.Context, secret contracts.Secret, version contracts.SecretVersion, actor string) error {
	return s.repo.RunTenant(ctx, secret.TenantID, func(ctx context.Context) error {
		current, err := s.repo.LockSecret(ctx, secret.TenantID, secret.Path)
		if err != nil {
			return err
		}
		if err = decide(ctx, "secret_change", func() error { return rules.DecideChange(current) }); err != nil {
			return err
		}
		if current.CurrentVersion+1 != version.Version {
			return contracts.ErrVersionConflict
		}
		if err = s.moveVersions(ctx, current, machines.VersionDeprecated); err != nil {
			return err
		}
		if err = s.repo.InsertVersion(ctx, version); err != nil {
			return err
		}
		if err = s.repo.UpdateSecret(ctx, secret); err != nil {
			return err
		}
		return s.audit(ctx, secretRecord(contracts.EventVersionAdded, secret, actor))
	})
}

func (s *SecretsService) moveVersions(ctx context.Context, secret contracts.Secret, to string) error {
	versions, err := s.repo.ListVersions(ctx, secret.TenantID, secret.ID)
	if err != nil {
		return err
	}
	moved, err := s.planVersions(ctx, versions, to)
	if err != nil {
		return err
	}
	for _, v := range moved {
		if err = s.repo.UpdateVersionState(ctx, v); err != nil {
			return err
		}
	}
	return nil
}

func (s *SecretsService) planVersions(ctx context.Context, versions []contracts.SecretVersion, to string) (moved []contracts.SecretVersion, err error) {
	err = instrument.HelperSpan(ctx, contracts.SpanMachinePrefix+"version_transition", func(ctx context.Context) error {
		skipped := 0
		for _, v := range versions {
			next, illegal := machines.Transition(v.State, to)
			if illegal != nil {
				skipped++
				continue
			}
			instrument.AddEvent(ctx, "state.transition", attribute.String("from", v.State), attribute.String("to", next), attribute.Int("version", v.Version))
			v.State = next
			if next == machines.VersionRevoked {
				now := s.rt.Clock.Now()
				v.RevokedAt = &now
			}
			moved = append(moved, v)
		}
		instrument.SetAttrs(ctx, attribute.Int("state.transition.skipped", skipped))
		return nil
	})
	return moved, err
}

func (s *SecretsService) BindSubject(ctx context.Context, cmd contracts.AccessCommand) error {
	return s.observe(ctx, contracts.OpBindSubject, func(ctx context.Context) error {
		cmd, err := contracts.NormalizeAccess(cmd, s.cfg)
		if err != nil {
			return err
		}
		id, err := s.rt.IDs.NewID()
		if err != nil {
			return err
		}
		return s.repo.RunTenant(ctx, cmd.TenantID, func(ctx context.Context) error {
			secret, err := s.repo.LockSecret(ctx, cmd.TenantID, cmd.Path)
			if err != nil {
				return err
			}
			if err = decide(ctx, "secret_change", func() error { return rules.DecideChange(secret) }); err != nil {
				return err
			}
			binding := contracts.Binding{ID: id, TenantID: cmd.TenantID, SecretID: secret.ID, Subject: cmd.Subject, CreatedAt: s.rt.Clock.Now()}
			if err = s.repo.InsertBinding(ctx, binding); err != nil {
				return err
			}
			record := secretRecord(contracts.EventSubjectBound, secret, cmd.Actor)
			record.payload.SubjectKind, record.payload.SubjectRef = cmd.Subject.Kind, cmd.Subject.Ref
			return s.audit(ctx, record)
		})
	})
}

func (s *SecretsService) RevokeSecret(ctx context.Context, ref contracts.SecretRef) error {
	return s.observe(ctx, contracts.OpRevokeSecret, func(ctx context.Context) error {
		ref, err := s.resolveRef(ctx, ref)
		if err != nil {
			return err
		}
		if ref, err = contracts.NormalizeRef(ref, s.cfg); err != nil {
			return err
		}
		var queued []contracts.Lease
		err = s.repo.RunTenant(ctx, ref.TenantID, func(ctx context.Context) (e error) {
			if e = s.revokeLocked(ctx, ref); e != nil {
				return e
			}
			queued, e = s.queueLeasesOf(ctx, ref)
			return e
		})
		if err == nil {
			s.revokeNow(context.WithoutCancel(ctx), queued)
		}
		return err
	})
}

func (s *SecretsService) revokeLocked(ctx context.Context, ref contracts.SecretRef) error {
	secret, err := s.repo.LockSecret(ctx, ref.TenantID, ref.Path)
	if err != nil {
		return err
	}
	if err = checkVersion(secret, ref.ExpectedVersion); err != nil {
		return err
	}
	if err = decide(ctx, "secret_change", func() error { return rules.DecideChange(secret) }); err != nil {
		return err
	}
	if err = s.moveVersions(ctx, secret, machines.VersionRevoked); err != nil {
		return err
	}
	now := s.rt.Clock.Now()
	secret.State, secret.UpdatedAt, secret.RevokedAt = contracts.StateRevoked, now, &now
	if err = s.repo.UpdateSecret(ctx, secret); err != nil {
		return err
	}
	return s.audit(ctx, secretRecord(contracts.EventSecretRevoked, secret, ref.Actor))
}

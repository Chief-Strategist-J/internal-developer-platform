/*
ALGORITHM & ARCHITECTURE BLUEPRINT: MONITORING CONNECTIONS SERVICE (V.3 role 06)

  - Saves, lists and removes a tenant's connections and implements ports.ConnectionResolver.
  - A new token is written under a new reference; the row swaps to it, then the old reference is revoked.
  - A failed row write revokes the reference just created. Tokens are never logged.
  - Writes are conditional on If-Match; the audit record is written first and a write that cannot be audited is refused.
  - Zero inline comments below this header.
*/
package service

import (
	"context"
	"encoding/hex"

	"github.com/google/uuid"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	"internal-developer-platform/src/features/centralized-observability/internal/domain/rules"
	"internal-developer-platform/src/features/centralized-observability/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

type ConnectionService struct {
	repo    ports.ConnectionRepository
	secrets ports.ConnectionSecretStore
	audit   ports.ConnectionAuditor
	client  ports.GuardedClient
}

var _ ports.ConnectionResolver = (*ConnectionService)(nil)

func NewConnectionService(repo ports.ConnectionRepository, secrets ports.ConnectionSecretStore, audit ports.ConnectionAuditor, client ports.GuardedClient) *ConnectionService {
	return &ConnectionService{repo: repo, secrets: secrets, audit: audit, client: client}
}

func (s *ConnectionService) Client() ports.GuardedClient { return s.client }

func (s *ConnectionService) Resolve(ctx context.Context, tenantID, source string) (contracts.SourceEndpoint, error) {
	rec, found, err := s.repo.Find(ctx, tenantID, source)
	if err != nil {
		return contracts.SourceEndpoint{}, err
	}
	if !found {
		return contracts.SourceEndpoint{}, sharedErrors.NewRuleViolationError(contracts.RuleSourceNotConfigured, contracts.MsgSourceNotConfigured+": "+string(source))
	}
	out := contracts.SourceEndpoint{Source: source, BaseURL: rec.BaseURL}
	if rec.SecretRef != "" {
		if out.Token, err = s.secrets.Reveal(ctx, tenantID, rec.SecretRef); err != nil {
			return contracts.SourceEndpoint{}, sharedErrors.NewDownstreamUnavailableError(contracts.MsgConnectionSecrets)
		}
	}
	return out, nil
}

func (s *ConnectionService) List(ctx context.Context, tenantID string) ([]contracts.ConnectionView, error) {
	records, err := s.repo.List(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	out := make([]contracts.ConnectionView, 0, len(records))
	for _, rec := range records {
		out = append(out, rec.View())
	}
	return out, nil
}

func (s *ConnectionService) Save(ctx context.Context, w contracts.ConnectionWrite, req contracts.SaveConnectionRequest) (contracts.ConnectionView, error) {
	base, prev, found, err := s.prepareSave(ctx, w, req)
	if err != nil {
		return contracts.ConnectionView{}, err
	}
	next := prev
	next.TenantID, next.Source, next.BaseURL = w.TenantID, w.Source, base
	if req.Token != nil {
		if next.SecretRef, err = s.storeToken(ctx, w.TenantID, w.Source, *req.Token); err != nil {
			return contracts.ConnectionView{}, err
		}
	}
	if err = s.write(ctx, next, found); err != nil {
		if next.SecretRef != prev.SecretRef {
			s.revoke(ctx, w.TenantID, next.SecretRef)
		}
		return contracts.ConnectionView{}, err
	}
	if next.SecretRef != prev.SecretRef {
		s.revoke(ctx, w.TenantID, prev.SecretRef)
	}
	saved, _, err := s.repo.Find(ctx, w.TenantID, w.Source)
	return saved.View(), err
}

func (s *ConnectionService) Delete(ctx context.Context, w contracts.ConnectionWrite) error {
	if w.IfMatch == "" {
		return sharedErrors.NewPreconditionRequiredError(contracts.MsgIfMatchRequired)
	}
	prev, found, err := s.repo.Find(ctx, w.TenantID, w.Source)
	if err != nil {
		return err
	}
	if !found {
		return sharedErrors.NewNotFoundError(contracts.MsgConnectionNotFound)
	}
	if err = rules.CheckIfMatch(found, prev.Version, w.IfMatch); err != nil {
		return err
	}
	if err = s.record(ctx, w, contracts.VerbConnectionDelete); err != nil {
		return err
	}
	ref, err := s.repo.Delete(ctx, w.TenantID, w.Source, prev.Version)
	if err != nil {
		return err
	}
	s.revoke(ctx, w.TenantID, ref)
	return nil
}

func (s *ConnectionService) record(ctx context.Context, w contracts.ConnectionWrite, verb string) error {
	if err := s.audit.Record(ctx, w.TenantID, w.ActorID, verb, contracts.ConnectionTarget, w.Source); err != nil {
		return sharedErrors.NewDownstreamUnavailableError(contracts.MsgConnectionAudit)
	}
	return nil
}

func (s *ConnectionService) write(ctx context.Context, rec contracts.ConnectionRecord, exists bool) error {
	if exists {
		return s.repo.Update(ctx, rec)
	}
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	public := uuid.New()
	rec.ID, rec.PublicID = id.String(), contracts.ConnectionPublicIDPrefix+hex.EncodeToString(public[:])
	return s.repo.Insert(ctx, rec)
}

func (s *ConnectionService) storeToken(ctx context.Context, tenantID, source, token string) (string, error) {
	if token == "" {
		return "", nil
	}
	ref, err := s.secrets.Store(ctx, tenantID, source+"/"+uuid.NewString(), token)
	if err != nil {
		return "", sharedErrors.NewDownstreamUnavailableError(contracts.MsgConnectionSecrets)
	}
	return ref, nil
}

func (s *ConnectionService) revoke(ctx context.Context, tenantID, ref string) {
	if ref == "" {
		return
	}
	if err := s.secrets.Revoke(context.WithoutCancel(ctx), tenantID, ref); err != nil {
		instrument.Log(ctx, observability.LogLevelError, "monitoring connection token was not revoked", observability.Field{Key: "secret_ref", Value: ref})
	}
}

func (s *ConnectionService) prepareSave(ctx context.Context, w contracts.ConnectionWrite, req contracts.SaveConnectionRequest) (base string, prev contracts.ConnectionRecord, found bool, err error) {
	if base, err = rules.NormalizeConnection(w.Source, req); err != nil {
		return
	}
	if prev, found, err = s.repo.Find(ctx, w.TenantID, w.Source); err != nil {
		return
	}
	if err = rules.CheckIfMatch(found, prev.Version, w.IfMatch); err != nil {
		return
	}
	if err = rules.CheckKeptToken(prev, base, req.Token); err != nil {
		return
	}
	err = s.record(ctx, w, contracts.VerbConnectionSave)
	return
}

package service

import (
	"context"
	"strings"

	"github.com/google/uuid"

	"internal-developer-platform/src/features/gitops-reconciliation/internal/contracts"
	"internal-developer-platform/src/features/gitops-reconciliation/internal/domain/rules"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

type WebhookSecretRepository interface {
	Find(ctx context.Context, tenantID string) (contracts.WebhookSecretRecord, error)
	List(ctx context.Context) ([]contracts.WebhookSecretRecord, error)
	Write(ctx context.Context, tenantID, ref string, version int64) (bool, error)
}

type WebhookSecretService struct {
	repo    WebhookSecretRepository
	secrets contracts.WebhookSecretStore
	audit   contracts.WebhookSecretAudit
}

func NewWebhookSecretService(repo WebhookSecretRepository, secrets contracts.WebhookSecretStore, audit contracts.WebhookSecretAudit) *WebhookSecretService {
	return &WebhookSecretService{repo: repo, secrets: secrets, audit: audit}
}

func (s *WebhookSecretService) Get(ctx context.Context, tenantID string) (contracts.WebhookSecretView, error) {
	rec, err := s.repo.Find(ctx, tenantID)
	return rec.View(), err
}

func (s *WebhookSecretService) Save(ctx context.Context, w contracts.WebhookSecretWrite, secret string) (contracts.WebhookSecretView, error) {
	if secret == "" || strings.TrimSpace(secret) != secret {
		return contracts.WebhookSecretView{}, sharedErrors.NewValidationError(contracts.MsgWebhookSecretRequired).At("secret")
	}
	prev, err := s.repo.Find(ctx, w.TenantID)
	if err != nil {
		return contracts.WebhookSecretView{}, err
	}
	if err = checkWebhookIfMatch(prev, w.IfMatch); err != nil {
		return contracts.WebhookSecretView{}, err
	}
	if err = s.record(ctx, w, contracts.VerbWebhookSecretSave); err != nil {
		return contracts.WebhookSecretView{}, err
	}
	ref, err := s.secrets.Store(ctx, w.TenantID, uuid.NewString(), secret)
	if err != nil {
		return contracts.WebhookSecretView{}, sharedErrors.NewDownstreamUnavailableError(contracts.MsgWebhookSecretStore)
	}
	version := prev.Version
	if prev.SecretRef == "" {
		version = 0
	}
	if err = s.write(ctx, w.TenantID, ref, version); err != nil {
		s.revoke(ctx, w.TenantID, ref)
		return contracts.WebhookSecretView{}, err
	}
	s.revoke(ctx, w.TenantID, prev.SecretRef)
	return s.Get(ctx, w.TenantID)
}

func (s *WebhookSecretService) Delete(ctx context.Context, w contracts.WebhookSecretWrite) error {
	prev, err := s.repo.Find(ctx, w.TenantID)
	if err != nil {
		return err
	}
	if prev.SecretRef == "" {
		return sharedErrors.NewNotFoundError(contracts.MsgWebhookSecretMissing)
	}
	if err = checkWebhookIfMatch(prev, w.IfMatch); err != nil {
		return err
	}
	if err = s.record(ctx, w, contracts.VerbWebhookSecretDelete); err != nil {
		return err
	}
	if err = s.write(ctx, w.TenantID, "", prev.Version); err != nil {
		return err
	}
	s.revoke(ctx, w.TenantID, prev.SecretRef)
	return nil
}

// MatchTenant names the one tenant whose saved secret signs body.
// Every secret is compared, so timing does not show which tenant matched; two matches name nobody.
// shortcut: one secret read per tenant per delivery; move to a tenant-addressed webhook URL when that costs too much.
func (s *WebhookSecretService) MatchTenant(ctx context.Context, body []byte, signature string) (string, error) {
	if signature == "" {
		return "", nil
	}
	records, err := s.repo.List(ctx)
	if err != nil {
		return "", err
	}
	tenant, matches, unread := "", 0, false
	for _, rec := range records {
		secret, err := s.secrets.Reveal(ctx, rec.TenantID, rec.SecretRef)
		if err != nil {
			unread = true
			instrument.Log(ctx, observability.LogLevelError, "webhook secret could not be read", observability.String("tenant.id", rec.TenantID))
			continue
		}
		if rules.VerifyWebhookHMAC(body, signature, secret) {
			tenant, matches = rec.TenantID, matches+1
		}
	}
	switch {
	case matches == 1:
		return tenant, nil
	case matches == 0 && unread:
		return "", sharedErrors.NewDownstreamUnavailableError(contracts.MsgWebhookSecretStore)
	}
	return "", nil
}

func checkWebhookIfMatch(prev contracts.WebhookSecretRecord, ifMatch string) error {
	saved := prev.SecretRef != ""
	switch {
	case saved && ifMatch == "":
		return sharedErrors.NewPreconditionRequiredError(contracts.MsgWebhookSecretIfMatch)
	case ifMatch != "" && (!saved || ifMatch != contracts.WebhookSecretETag(prev.Version)):
		return sharedErrors.NewPreconditionFailedError(contracts.MsgWebhookSecretStale)
	}
	return nil
}

func (s *WebhookSecretService) write(ctx context.Context, tenantID, ref string, version int64) error {
	ok, err := s.repo.Write(ctx, tenantID, ref, version)
	if err == nil && !ok {
		return sharedErrors.NewPreconditionFailedError(contracts.MsgWebhookSecretStale)
	}
	return err
}

func (s *WebhookSecretService) record(ctx context.Context, w contracts.WebhookSecretWrite, verb string) error {
	if err := s.audit.Record(ctx, w.TenantID, w.ActorID, verb, contracts.WebhookSecretTarget, w.TenantID); err != nil {
		return sharedErrors.NewDownstreamUnavailableError(contracts.MsgWebhookSecretAudit)
	}
	return nil
}

func (s *WebhookSecretService) revoke(ctx context.Context, tenantID, ref string) {
	if ref == "" {
		return
	}
	if err := s.secrets.Revoke(context.WithoutCancel(ctx), tenantID, ref); err != nil {
		instrument.Log(ctx, observability.LogLevelError, "webhook secret was not revoked", observability.String("secret_ref", ref))
	}
}

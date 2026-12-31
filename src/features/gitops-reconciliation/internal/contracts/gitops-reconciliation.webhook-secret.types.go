package contracts

import (
	"context"
	"strconv"
	"time"
)

const (
	WebhookSecretTarget      = "gitops_webhook_secret"
	VerbWebhookSecretSave    = "webhook_secret_saved"
	VerbWebhookSecretDelete  = "webhook_secret_removed"
	MsgWebhookSecretRequired = "secret is required and must not start or end with spaces"
	MsgWebhookSecretIfMatch  = "If-Match is required to change a saved webhook secret"
	MsgWebhookSecretStale    = "the webhook secret changed; reload it"
	MsgWebhookSecretMissing  = "no webhook secret is saved"
	MsgWebhookSecretStore    = "secret storage is unavailable"
	MsgWebhookSecretAudit    = "audit trail is unavailable"
)

// WebhookSecretStore keeps the secret itself, encrypted at rest.
type WebhookSecretStore interface {
	Store(ctx context.Context, tenantID, name, value string) (ref string, err error)
	Reveal(ctx context.Context, tenantID, ref string) (string, error)
	Revoke(ctx context.Context, tenantID, ref string) error
}

type WebhookSecretAudit interface {
	Record(ctx context.Context, tenantID, actorID, verb, targetType, targetID string) error
}

type WebhookSecretRecord struct {
	TenantID  string
	SecretRef string
	Version   int64
	UpdatedAt time.Time
}

type WebhookSecretView struct {
	Configured bool       `json:"configured"`
	UpdatedAt  *time.Time `json:"updatedAt,omitempty"`
	Version    int64      `json:"version"`
}

type WebhookSecretWrite struct {
	TenantID string
	ActorID  string
	IfMatch  string
}

type SaveWebhookSecretRequest struct {
	Secret string `json:"secret"`
}

func (r WebhookSecretRecord) View() WebhookSecretView {
	if r.SecretRef == "" {
		return WebhookSecretView{}
	}
	return WebhookSecretView{Configured: true, UpdatedAt: &r.UpdatedAt, Version: r.Version}
}

func WebhookSecretETag(version int64) string { return `"` + strconv.FormatInt(version, 10) + `"` }

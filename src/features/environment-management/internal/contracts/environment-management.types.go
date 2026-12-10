/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ENVIRONMENT MANAGEMENT CONTRACTS (V.3 role 04)

 1. Role:
    - Strongly-typed DTOs for API-driven GCP project onboarding (CREATE_NEW and ATTACH_EXISTING).
 2. Invariants:
    - Zero inline comments below this header.
*/
package contracts

import "time"

type OnboardingMode string

const (
	OnboardingModeCreateNew      OnboardingMode = "CREATE_NEW"
	OnboardingModeAttachExisting OnboardingMode = "ATTACH_EXISTING"
)

type OnboardingStatus string

const (
	OnboardingStatusPending      OnboardingStatus = "PENDING"
	OnboardingStatusProvisioning OnboardingStatus = "PROVISIONING"
	OnboardingStatusActive       OnboardingStatus = "ACTIVE"
	OnboardingStatusFailed       OnboardingStatus = "FAILED"
)

var DefaultRequiredGCPAPIs = []string{
	"bigquery.googleapis.com",
	"billingbudgets.googleapis.com",
	"cloudbilling.googleapis.com",
	"pubsub.googleapis.com",
	"container.googleapis.com",
	"iam.googleapis.com",
	"iamcredentials.googleapis.com",
}

type InitializeProjectCommand struct {
	TenantID         string         `json:"tenantId"`
	GCPProjectID     string         `json:"gcpProjectId"`
	ParentResource   string         `json:"parentResource,omitempty"`
	BillingAccountID string         `json:"billingAccountId,omitempty"`
	Mode             OnboardingMode `json:"mode"`
	RequiredAPIs     []string       `json:"requiredApis,omitempty"`
}

type TenantProjectRecord struct {
	ID               string           `json:"id"`
	PublicID         string           `json:"publicId"`
	TenantID         string           `json:"tenantId"`
	GCPProjectID     string           `json:"gcpProjectId"`
	ParentResource   string           `json:"parentResource,omitempty"`
	BillingAccountID string           `json:"billingAccountId,omitempty"`
	Mode             OnboardingMode   `json:"mode"`
	Status           OnboardingStatus `json:"status"`
	EnabledAPIs      []string         `json:"enabledApis"`
	ErrorMessage     string           `json:"errorMessage,omitempty"`
	CreatedAt        time.Time        `json:"createdAt"`
	UpdatedAt        time.Time        `json:"updatedAt"`
}

const (
	SpanHandlerRequest   = "environment-management.handler.request"
	SpanRepositoryTx     = "environment-management.repository.tx"
	SpanDBTx             = "db.transaction environment_management"
	SpanOutboxAppend     = "environment-management.outbox.append"
	SpanOutboxRelayRun   = "environment-management.lifecycle.outbox_relay.run"
	SpanOutboxPublish    = "publish environment-management.outbox"
	EventOutboxAppended  = "outbox.appended"
	AttrDBSystem         = "db.system"
	AttrDBSystemValue    = "postgresql"
	AttrDBNamespace      = "db.namespace"
	AttrDBOperation      = "db.operation.name"
	AttrDBOperationTx    = "TRANSACTION"
	AttrTenantScope      = "app.tenant.scope"
	TenantScopePlatform  = "platform"
	TenantScopeTenant    = "tenant"
	AttrEventType        = "event.type"
	AttrEventID          = "event.id"
	AttrRelayBatch       = "outbox.batch.size"
	AttrRelayRelayed     = "outbox.relayed"
	OutboxHeaderTraceKey = "traceparent"
	OutboxHeaderStateKey = "tracestate"
)

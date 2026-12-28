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
	SpanServicePrefix    = "environment-management.service."
	SpanCatalogTx        = "db.transaction environment_management.catalog"
	SpanEdgeSettingsTx   = "db.transaction environment_management.edge_settings"
	SpanMeshPolicySync   = "k8s.sync network_policy"
	SpanMeshArgoSync     = "argocd.sync_application"
	SpanRepositoryTx     = "environment-management.repository.tx"
	SpanDBTx             = "db.transaction environment_management"
	SpanOutboxAppend     = "environment-management.outbox.append"
	EventOutboxAppended  = "outbox.appended"
	AttrDBSystem         = "db.system"
	AttrDBSystemValue    = "postgresql"
	AttrDBNamespace      = "db.namespace"
	AttrDBOperation      = "db.operation.name"
	AttrDBOperationTx    = "TRANSACTION"
	AttrTenantScope      = "app.tenant.scope"
	TenantScopePlatform  = "platform"
	TenantScopeTenant    = "tenant"
	SpanPortPrefix       = "environment-management.port."
	SpanRulesPrefix      = "environment-management.rules."
	SpanMachinePrefix    = "environment-management.machine."
	SpanSchemaPrefix     = "environment-management.schema."
	SpanReaperRun        = "environment-management.lifecycle.preview-reaper.run"
	EventRuleDecision    = "rule.decision"
	EventStateTransition = "state.transition"
	EventErrorRecovered  = "error.recovered"
	AttrRuleTable        = "rule.table"
	AttrDecision         = "decision"
	DecisionAllow        = "allow"
	DecisionDeny         = "deny"
	AttrStateFrom        = "state.from"
	AttrStateTo          = "state.to"
	AttrOriginSpanID     = "app.error.origin_span_id"
	AttrRecoveryKind     = "recovery.kind"
	AttrAttemptNumber    = "attempt.number"
	AttrEventType        = "event.type"
	AttrEventID          = "event.id"
	OutboxHeaderTraceKey = "traceparent"
	OutboxHeaderStateKey = "tracestate"
)

/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ENVIRONMENT REGISTRY CONTRACTS (V.3 role 04)

 1. Role:
    - Strongly-typed DTOs and domain models for EnvironmentClass, EnvironmentType, Environment,
      EphemeralPreview, CrossEnvFlow, Promotion, and AccessRequest.
 2. Invariants:
    - Zero untyped containers (interface{}/any); zero inline comments below this header.
*/
package contracts

import "time"

type EnvironmentMode string

const (
	EnvironmentModeCreate EnvironmentMode = "create"
	EnvironmentModeAdopt  EnvironmentMode = "adopt"
)

type EnvironmentState string

const (
	EnvironmentStateRequested       EnvironmentState = "REQUESTED"
	EnvironmentStatePendingApproval EnvironmentState = "PENDING_APPROVAL"
	EnvironmentStateAdopting        EnvironmentState = "ADOPTING"
	EnvironmentStateProvisioning    EnvironmentState = "PROVISIONING"
	EnvironmentStateReady           EnvironmentState = "READY"
	EnvironmentStateRetiring        EnvironmentState = "RETIRING"
	EnvironmentStateRetired         EnvironmentState = "RETIRED"
)

type FlowKind string

const (
	FlowKindPromotion     FlowKind = "promotion"
	FlowKindSharedService FlowKind = "shared-service"
	FlowKindReplication   FlowKind = "replication"
	FlowKindReadOnlyData  FlowKind = "read-only-data"
)

type FlowState string

const (
	FlowStatePendingApproval FlowState = "PENDING_APPROVAL"
	FlowStateActive          FlowState = "ACTIVE"
	FlowStateRevoked         FlowState = "REVOKED"
	FlowStateExpired         FlowState = "EXPIRED"
)

type PromotionState string

const (
	PromotionStatePendingApproval PromotionState = "PENDING_APPROVAL"
	PromotionStateApproved        PromotionState = "APPROVED"
	PromotionStateRollingOut      PromotionState = "ROLLING_OUT"
	PromotionStateCompleted       PromotionState = "COMPLETED"
	PromotionStateRejected        PromotionState = "REJECTED"
)

type AccessGrantState string

const (
	AccessGrantStateActive  AccessGrantState = "ACTIVE"
	AccessGrantStateExpired AccessGrantState = "EXPIRED"
	AccessGrantStateRevoked AccessGrantState = "REVOKED"
)

type EnvironmentClass struct {
	ID                     string            `json:"id"`
	Name                   string            `json:"name"`
	FolderID               string            `json:"folder_id"`
	AllowedRegions         []string          `json:"allowed_regions"`
	PerimeterID            string            `json:"perimeter_id"`
	SharedVPCHostByRegion  map[string]string `json:"shared_vpc_host_by_region"`
	ApproverRoles          []string          `json:"approver_roles"`
	FreezeCalendarRef      string            `json:"freeze_calendar_ref"`
	TTLMaxSeconds          *int64            `json:"ttl_max_seconds,omitempty"`
	DataPolicy             string            `json:"data_policy"`
	GuardrailBundleVersion string            `json:"guardrail_bundle_version"`
	Version                int               `json:"version"`
	EffectiveFrom          time.Time         `json:"effective_from"`
	CreatedAt              time.Time         `json:"created_at"`
	UpdatedAt              time.Time         `json:"updated_at"`
}

type EnvironmentType struct {
	ID            string    `json:"id"`
	Name          string    `json:"name"`
	ClassRef      string    `json:"class_ref"`
	PromotionFrom []string  `json:"promotion_from"`
	Gates         []string  `json:"gates"`
	Version       int       `json:"version"`
	EffectiveFrom time.Time `json:"effective_from"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

type Environment struct {
	EnvUID        string            `json:"env_uid"`
	TenantRef     string            `json:"tenant_ref"`
	AppRef        string            `json:"app_ref"`
	TypeRef       string            `json:"type_ref"`
	ClassRef      string            `json:"class_ref"`
	Mode          EnvironmentMode   `json:"mode"`
	Regions       []string          `json:"regions"`
	ProjectIDs    map[string]string `json:"project_ids"`
	Identities    map[string]string `json:"identities"`
	State         EnvironmentState  `json:"state"`
	ReapAt        *time.Time        `json:"reap_at,omitempty"`
	AuditFindings []string          `json:"audit_findings,omitempty"`
	Version       int               `json:"version"`
	CreatedAt     time.Time         `json:"created_at"`
	UpdatedAt     time.Time         `json:"updated_at"`
}

type EnvironmentPlan struct {
	TenantRef  string            `json:"tenant_ref"`
	AppRef     string            `json:"app_ref"`
	TypeRef    string            `json:"type_ref"`
	ClassRef   string            `json:"class_ref"`
	Regions    []string          `json:"regions"`
	ProjectIDs map[string]string `json:"project_ids"`
	Identities map[string]string `json:"identities"`
	CostBand   string            `json:"cost_band"`
}

type EphemeralPreview struct {
	ID         string           `json:"id"`
	TenantRef  string           `json:"tenant_ref"`
	AppRef     string           `json:"app_ref"`
	PRRef      string           `json:"pr_ref"`
	EnvUID     string           `json:"env_uid"`
	TTLSeconds int64            `json:"ttl_seconds"`
	ReapAt     time.Time        `json:"reap_at"`
	State      EnvironmentState `json:"state"`
	CreatedAt  time.Time        `json:"created_at"`
	UpdatedAt  time.Time        `json:"updated_at"`
}

type CrossEnvFlow struct {
	ID         string     `json:"id"`
	SourceEnv  string     `json:"source_env"`
	TargetEnv  string     `json:"target_env"`
	Kind       FlowKind   `json:"kind"`
	Services   []string   `json:"services"`
	Methods    []string   `json:"methods"`
	Identities []string   `json:"identities"`
	Direction  string     `json:"direction"`
	State      FlowState  `json:"state"`
	Approver   string     `json:"approver,omitempty"`
	ApprovedAt *time.Time `json:"approved_at,omitempty"`
	ExpiresAt  time.Time  `json:"expires_at"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
}

type Promotion struct {
	ID            string            `json:"id"`
	TargetEnv     string            `json:"target_env"`
	SourceEnv     string            `json:"source_env"`
	Digest        string            `json:"digest"`
	PlanHash      string            `json:"plan_hash"`
	Requester     string            `json:"requester"`
	Approver      string            `json:"approver,omitempty"`
	State         PromotionState    `json:"state"`
	GatesStatus   map[string]string `json:"gates_status"`
	RolloutStatus string            `json:"rollout_status"`
	CreatedAt     time.Time         `json:"created_at"`
	UpdatedAt     time.Time         `json:"updated_at"`
}

type AccessRequest struct {
	ID              string           `json:"id"`
	EnvUID          string           `json:"env_uid"`
	Requester       string           `json:"requester"`
	Role            string           `json:"role"`
	Justification   string           `json:"justification"`
	DurationSeconds int64            `json:"duration_seconds"`
	State           AccessGrantState `json:"state"`
	ExpiresAt       time.Time        `json:"expires_at"`
	CreatedAt       time.Time        `json:"created_at"`
	UpdatedAt       time.Time        `json:"updated_at"`
}

type CreateEnvironmentRequest struct {
	TenantRef          string            `json:"tenant_ref"`
	AppRef             string            `json:"app_ref"`
	TypeRef            string            `json:"type_ref"`
	Mode               EnvironmentMode   `json:"mode"`
	Regions            []string          `json:"regions"`
	ExistingProjectIDs map[string]string `json:"existing_project_ids,omitempty"`
}

type UpdateEnvironmentRequest struct {
	AddRegions []string `json:"add_regions,omitempty"`
}

type CreatePreviewRequest struct {
	TenantRef  string `json:"tenant_ref"`
	AppRef     string `json:"app_ref"`
	PRRef      string `json:"pr_ref"`
	TypeRef    string `json:"type_ref"`
	TTLSeconds int64  `json:"ttl_seconds"`
}

type ExtendPreviewRequest struct {
	AdditionalSeconds int64 `json:"additional_seconds"`
}

type CreateFlowRequest struct {
	SourceEnv  string   `json:"source_env"`
	TargetEnv  string   `json:"target_env"`
	Kind       FlowKind `json:"kind"`
	Services   []string `json:"services"`
	Methods    []string `json:"methods"`
	Identities []string `json:"identities"`
	Direction  string   `json:"direction"`
	TTLSeconds int64    `json:"ttl_seconds"`
}

type ApproveFlowRequest struct {
	Approver string `json:"approver"`
}

type CreatePromotionRequest struct {
	SourceEnv string `json:"source_env"`
	Digest    string `json:"digest"`
	PlanHash  string `json:"plan_hash"`
	Requester string `json:"requester"`
}

type ApprovePromotionRequest struct {
	Approver string `json:"approver"`
	PlanHash string `json:"plan_hash"`
}

type CreateAccessRequest struct {
	Requester       string `json:"requester"`
	Role            string `json:"role"`
	Justification   string `json:"justification"`
	DurationSeconds int64  `json:"duration_seconds"`
}

type EnvironmentAuditResponse struct {
	EnvUID   string           `json:"env_uid"`
	State    EnvironmentState `json:"state"`
	Findings []string         `json:"findings"`
}

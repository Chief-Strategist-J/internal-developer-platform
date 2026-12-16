/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ENVIRONMENT REGISTRY CONTRACTS (V.3 role 04)

 1. Role:
    - Strongly-typed DTOs and domain models for EnvironmentClass, EnvironmentType, Environment,
    EphemeralPreview, CrossEnvFlow, Promotion, AccessRequest, OperationLedger, OutboxEvent,
    AdoptionAudit, PostureReport, ConfigRender, and RuntimeSettings.
 2. Invariants:
    - Zero untyped containers (interface{}/any); zero inline comments below this header.
*/
package contracts

import (
	"fmt"
	"regexp"
	"strings"
)

import "time"

type EnvironmentMode string

const (
	EnvironmentModeCreate EnvironmentMode = "create"
	EnvironmentModeAdopt  EnvironmentMode = "adopt"
)

type EnvironmentState string

const (
	EnvironmentStateRequested        EnvironmentState = "REQUESTED"
	EnvironmentStatePendingApproval  EnvironmentState = "PENDING_APPROVAL"
	EnvironmentStateAdopting         EnvironmentState = "ADOPTING"
	EnvironmentStateAdoptionBlocked  EnvironmentState = "ADOPTION_BLOCKED"
	EnvironmentStateProvisioning     EnvironmentState = "PROVISIONING"
	EnvironmentStateReady            EnvironmentState = "READY"
	EnvironmentStateFailedNeedsHuman EnvironmentState = "FAILED_NEEDS_HUMAN"
	EnvironmentStateTearingDown      EnvironmentState = "TEARING_DOWN"
	EnvironmentStateRetiring         EnvironmentState = "RETIRING"
	EnvironmentStateRetired          EnvironmentState = "RETIRED"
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
	FlowStateDryRunSoak      FlowState = "DRY_RUN_SOAK"
	FlowStateActive          FlowState = "ACTIVE"
	FlowStateExpiringWarned  FlowState = "EXPIRING_WARNED"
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
	AccessGrantStatePendingApproval AccessGrantState = "PENDING_APPROVAL"
	AccessGrantStateActive          AccessGrantState = "ACTIVE"
	AccessGrantStateExpired         AccessGrantState = "EXPIRED"
	AccessGrantStateRevoked         AccessGrantState = "REVOKED"
)

type FreezeWindow struct {
	StartAt time.Time `json:"start_at"`
	EndAt   time.Time `json:"end_at"`
	Reason  string    `json:"reason,omitempty"`
}

type EnvironmentClass struct {
	ID                     string            `json:"id"`
	Name                   string            `json:"name"`
	FolderID               string            `json:"folder_id"`
	AllowedRegions         []string          `json:"allowed_regions"`
	PerimeterID            string            `json:"perimeter_id"`
	SharedVPCHostByRegion  map[string]string `json:"shared_vpc_host_by_region"`
	ApproverRoles          []string          `json:"approver_roles"`
	FreezeCalendarRef      string            `json:"freeze_calendar_ref"`
	FreezeWindows          []FreezeWindow    `json:"freeze_windows,omitempty"`
	TTLMaxSeconds          *int64            `json:"ttl_max_seconds,omitempty"`
	DataPolicy             string            `json:"data_policy"`
	GuardrailBundleVersion string            `json:"guardrail_bundle_version"`
	MaxQuotaPerTenant      int               `json:"max_quota_per_tenant,omitempty"`
	TFStateBucket          string            `json:"tf_state_bucket,omitempty"`
	TFStateKMSKeyByRegion  map[string]string `json:"tf_state_kms_key_by_region,omitempty"`
	Version                int               `json:"version"`
	EffectiveFrom          time.Time         `json:"effective_from"`
	CreatedAt              time.Time         `json:"created_at"`
	UpdatedAt              time.Time         `json:"updated_at"`
}

type EnvironmentType struct {
	ID             string    `json:"id"`
	Name           string    `json:"name"`
	ClassRef       string    `json:"class_ref"`
	PromotionFrom  []string  `json:"promotion_from"`
	Gates          []string  `json:"gates"`
	RequiredAPIs   []string  `json:"required_apis,omitempty"`
	AllowEmergency bool      `json:"allow_emergency,omitempty"`
	Version        int       `json:"version"`
	EffectiveFrom  time.Time `json:"effective_from"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type Environment struct {
	EnvUID            string            `json:"env_uid"`
	TenantRef         string            `json:"tenant_ref"`
	AppRef            string            `json:"app_ref"`
	TypeRef           string            `json:"type_ref"`
	ClassRef          string            `json:"class_ref"`
	Mode              EnvironmentMode   `json:"mode"`
	Regions           []string          `json:"regions"`
	ProjectIDs        map[string]string `json:"project_ids"`
	ProjectNumbers    map[string]string `json:"project_numbers,omitempty"`
	SubnetCIDRs       map[string]string `json:"subnet_cidrs,omitempty"`
	KMSKeys           map[string]string `json:"kms_keys,omitempty"`
	Identities        map[string]string `json:"identities"`
	DataClasses       []string          `json:"data_classes,omitempty"`
	BillingAccount    string            `json:"billing_account,omitempty"`
	State             EnvironmentState  `json:"state"`
	PostureStatus     string            `json:"posture_status,omitempty"`
	RetentionDecision string            `json:"retention_decision,omitempty"`
	TerraformStack    string            `json:"terraform_stack,omitempty"`
	ReapAt            *time.Time        `json:"reap_at,omitempty"`
	AuditFindings     []string          `json:"audit_findings,omitempty"`
	Version           int               `json:"version"`
	CreatedAt         time.Time         `json:"created_at"`
	UpdatedAt         time.Time         `json:"updated_at"`
}

type EnvironmentPlan struct {
	TenantRef   string            `json:"tenant_ref"`
	AppRef      string            `json:"app_ref"`
	TypeRef     string            `json:"type_ref"`
	ClassRef    string            `json:"class_ref"`
	Regions     []string          `json:"regions"`
	ProjectIDs  map[string]string `json:"project_ids"`
	SubnetCIDRs map[string]string `json:"subnet_cidrs,omitempty"`
	Identities  map[string]string `json:"identities"`
	CostBand    string            `json:"cost_band"`
}

type EphemeralPreview struct {
	ID         string           `json:"id"`
	TenantRef  string           `json:"tenant_ref"`
	AppRef     string           `json:"app_ref"`
	PRRef      string           `json:"pr_ref"`
	EnvUID     string           `json:"env_uid"`
	Namespace  string           `json:"namespace,omitempty"`
	DNSRecord  string           `json:"dns_record,omitempty"`
	TTLSeconds int64            `json:"ttl_seconds"`
	ReapAt     time.Time        `json:"reap_at"`
	State      EnvironmentState `json:"state"`
	CreatedAt  time.Time        `json:"created_at"`
	UpdatedAt  time.Time        `json:"updated_at"`
}

type CrossEnvFlow struct {
	ID               string     `json:"id"`
	TenantRef        string     `json:"tenant_ref,omitempty"`
	SourceEnv        string     `json:"source_env"`
	TargetEnv        string     `json:"target_env"`
	Kind             FlowKind   `json:"kind"`
	Services         []string   `json:"services"`
	Methods          []string   `json:"methods"`
	Identities       []string   `json:"identities"`
	Direction        string     `json:"direction"`
	State            FlowState  `json:"state"`
	RenderedControls []string   `json:"rendered_controls,omitempty"`
	Approver         string     `json:"approver,omitempty"`
	ApprovedAt       *time.Time `json:"approved_at,omitempty"`
	DryRunStartedAt  *time.Time `json:"dry_run_started_at,omitempty"`
	SoakUntil        *time.Time `json:"soak_until,omitempty"`
	ExpiresAt        time.Time  `json:"expires_at"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
}

type Promotion struct {
	ID                  string            `json:"id"`
	TargetEnv           string            `json:"target_env"`
	SourceEnv           string            `json:"source_env"`
	TenantRef           string            `json:"tenant_ref,omitempty"`
	AppRef              string            `json:"app_ref,omitempty"`
	Digest              string            `json:"digest"`
	PlanHash            string            `json:"plan_hash"`
	Requester           string            `json:"requester"`
	Approver            string            `json:"approver,omitempty"`
	Emergency           bool              `json:"emergency,omitempty"`
	IncidentLink        string            `json:"incident_link,omitempty"`
	BreakGlassApprovers []string          `json:"break_glass_approvers,omitempty"`
	State               PromotionState    `json:"state"`
	GatesStatus         map[string]string `json:"gates_status"`
	RolloutStatus       string            `json:"rollout_status"`
	PRURL               string            `json:"pr_url,omitempty"`
	CreatedAt           time.Time         `json:"created_at"`
	UpdatedAt           time.Time         `json:"updated_at"`
}

type AccessRequest struct {
	ID              string           `json:"id"`
	EnvUID          string           `json:"env_uid"`
	TenantRef       string           `json:"tenant_ref,omitempty"`
	Requester       string           `json:"requester"`
	Approver        string           `json:"approver,omitempty"`
	ApprovedAt      *time.Time       `json:"approved_at,omitempty"`
	Role            string           `json:"role"`
	Justification   string           `json:"justification"`
	TicketRef       string           `json:"ticket_ref,omitempty"`
	DurationSeconds int64            `json:"duration_seconds"`
	State           AccessGrantState `json:"state"`
	ExpiresAt       time.Time        `json:"expires_at"`
	CreatedAt       time.Time        `json:"created_at"`
	UpdatedAt       time.Time        `json:"updated_at"`
}

type ApproveAccessRequest struct {
	Approver string `json:"approver"`
}

type CreateEnvironmentRequest struct {
	TenantRef          string              `json:"tenant_ref"`
	AppRef             string              `json:"app_ref"`
	TypeRef            string              `json:"type_ref"`
	Mode               EnvironmentMode     `json:"mode"`
	Regions            []string            `json:"regions"`
	Requester          string              `json:"requester,omitempty"`
	RequesterRoles     []string            `json:"requester_roles,omitempty"`
	DataClasses        []string            `json:"data_classes,omitempty"`
	ExistingProjectIDs map[string]string   `json:"existing_project_ids,omitempty"`
	AdoptionAudit      *AdoptionAuditInput `json:"adoption_audit,omitempty"`
}

type UpdateEnvironmentRequest struct {
	AddRegions  []string `json:"add_regions,omitempty"`
	DataClasses []string `json:"data_classes,omitempty"`
}

type RetireEnvironmentRequest struct {
	RetentionDecision string `json:"retention_decision"`
	Reason            string `json:"reason,omitempty"`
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
	SourceEnv           string   `json:"source_env"`
	Digest              string   `json:"digest"`
	PlanHash            string   `json:"plan_hash"`
	Requester           string   `json:"requester"`
	SoakSeconds         int64    `json:"soak_seconds,omitempty"`
	AttestationValid    bool     `json:"attestation_valid,omitempty"`
	VulnBlockingCount   int      `json:"vuln_blocking_count,omitempty"`
	FreezeActive        bool     `json:"freeze_active,omitempty"`
	Emergency           bool     `json:"emergency,omitempty"`
	IncidentLink        string   `json:"incident_link,omitempty"`
	BreakGlassApprovers []string `json:"break_glass_approvers,omitempty"`
}

type ApprovePromotionRequest struct {
	Approver     string `json:"approver"`
	ApproverRole string `json:"approver_role,omitempty"`
	PlanHash     string `json:"plan_hash"`
}

type CreateAccessRequest struct {
	Requester        string `json:"requester"`
	Role             string `json:"role"`
	Justification    string `json:"justification"`
	TicketRef        string `json:"ticket_ref,omitempty"`
	DurationSeconds  int64  `json:"duration_seconds"`
	RequiresApproval bool   `json:"requires_approval,omitempty"`
}

type EnvironmentAuditResponse struct {
	EnvUID        string           `json:"env_uid"`
	State         EnvironmentState `json:"state"`
	PostureStatus string           `json:"posture_status,omitempty"`
	Findings      []string         `json:"findings"`
}

type AdoptionAuditInput struct {
	ParentFolderID        string   `json:"parent_folder_id"`
	AllowedFolders        []string `json:"allowed_folders"`
	DirectUserBindings    []string `json:"direct_user_bindings"`
	PrimitiveRoleBindings []string `json:"primitive_role_bindings"`
	ExternalPrincipals    []string `json:"external_principals"`
	ServiceAccountKeys    []string `json:"service_account_keys"`
	DefaultSAHasEditor    bool     `json:"default_sa_has_editor"`
	DisallowedRegions     []string `json:"disallowed_regions"`
	PublicEndpoints       []string `json:"public_endpoints"`
	PublicBuckets         []string `json:"public_buckets,omitempty"`
	ExternalIPs           []string `json:"external_ips"`
	ExistingPerimeter     string   `json:"existing_perimeter,omitempty"`
	BillingAccountID      string   `json:"billing_account_id"`
	ExpectedBillingID     string   `json:"expected_billing_id"`
	HasExistingTFState    bool     `json:"has_existing_tf_state"`
}

type PostureCheckInput struct {
	ProjectExists     bool     `json:"project_exists"`
	BillingLinked     bool     `json:"billing_linked"`
	EnabledAPIs       []string `json:"enabled_apis"`
	RequiredAPIs      []string `json:"required_apis"`
	OrgPoliciesValid  bool     `json:"org_policies_valid"`
	DenyPoliciesValid bool     `json:"deny_policies_valid"`
	SharedVPCAttached bool     `json:"shared_vpc_attached"`
	HasExternalIPs    bool     `json:"has_external_ips"`
	PerimeterEnforced bool     `json:"perimeter_enforced"`
	AuditSinksActive  bool     `json:"audit_sinks_active"`
}

type PostureReport struct {
	EnvUID     string    `json:"env_uid"`
	Passed     bool      `json:"passed"`
	Violations []string  `json:"violations,omitempty"`
	VerifiedAt time.Time `json:"verified_at"`
}

type OperationLedgerEntry struct {
	ID             string    `json:"id"`
	EnvUID         string    `json:"env_uid"`
	TenantRef      string    `json:"tenant_ref"`
	IdempotencyKey string    `json:"idempotency_key"`
	OperationType  string    `json:"operation_type"`
	ExternalOpName string    `json:"external_op_name,omitempty"`
	Step           string    `json:"step"`
	PlanHash       string    `json:"plan_hash,omitempty"`
	Status         string    `json:"status"`
	ErrorMessage   string    `json:"error_message,omitempty"`
	RequestID      string    `json:"request_id,omitempty"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type OutboxEvent struct {
	ID               string            `json:"id"`
	AggregateType    string            `json:"aggregate_type"`
	AggregateID      string            `json:"aggregate_id"`
	AggregateVersion int64             `json:"aggregate_version"`
	EventType        string            `json:"event_type"`
	SchemaVersion    string            `json:"schema_version"`
	Payload          string            `json:"payload"`
	Headers          map[string]string `json:"headers"`
	OccurredAt       time.Time         `json:"occurred_at"`
	PublishedAt      *time.Time        `json:"published_at,omitempty"`
}

type ConfigRenderRequest struct {
	AppRef           string            `json:"app_ref"`
	Digest           string            `json:"digest"`
	TemplateDefaults map[string]string `json:"template_defaults"`
	ClassValues      map[string]string `json:"class_values"`
	TypeValues       map[string]string `json:"type_values"`
	EnvValues        map[string]string `json:"env_values"`
	AppOverrides     map[string]string `json:"app_overrides"`
}

type ConfigRenderResult struct {
	EnvUID         string            `json:"env_uid"`
	AppRef         string            `json:"app_ref"`
	Digest         string            `json:"digest"`
	ResolvedValues map[string]string `json:"resolved_values"`
	SecretRefs     map[string]string `json:"secret_refs"`
}

type DownloadConfigBundle struct {
	EnvUID           string            `json:"env_uid"`
	TenantRef        string            `json:"tenant_ref"`
	AppRef           string            `json:"app_ref"`
	Mode             string            `json:"mode"`
	ConfigDigestHash string            `json:"config_digest_hash"`
	Files            map[string]string `json:"files"`
	SecretRefs       map[string]string `json:"secret_refs"`
}

type TerraformPlanResource struct {
	Address     string   `json:"address"`
	Type        string   `json:"type"`
	Action      string   `json:"action"`
	Region      string   `json:"region"`
	ProjectID   string   `json:"project_id"`
	OwnerRole   string   `json:"owner_role"`
	DataBearing bool     `json:"data_bearing"`
	Roles       []string `json:"roles,omitempty"`
}

type TerraformDriftResult struct {
	Stack            string   `json:"stack"`
	ExitCode         int      `json:"exit_code"`
	DriftDetected    bool     `json:"drift_detected"`
	SecurityRelevant bool     `json:"security_relevant"`
	ActionRequired   string   `json:"action_required"`
	Findings         []string `json:"findings,omitempty"`
}

type BootstrapSAProfile struct {
	AccountID   string   `json:"account_id"`
	DisplayName string   `json:"display_name"`
	Roles       []string `json:"roles"`
	RoleKeys    []string `json:"role_keys"`
}

type BootstrapGCPRequest struct {
	ProjectID         string `json:"project_id"`
	TargetFolderOrOrg string `json:"target_folder_or_org"`
	RuntimeSA         string `json:"runtime_sa"`
	Topology          string `json:"topology,omitempty"`
	DryRun            bool   `json:"dry_run,omitempty"`
	AdminAccessToken  string `json:"admin_access_token,omitempty"`
}

type BootstrapGCPSAResult struct {
	AccountID      string   `json:"account_id"`
	Email          string   `json:"email"`
	Status         string   `json:"status"`
	GrantedRoles   []string `json:"granted_roles"`
	TokenCreatorOK bool     `json:"token_creator_ok"`
}

type BootstrapGCPResult struct {
	ProjectID          string                 `json:"project_id"`
	TargetFolderOrOrg  string                 `json:"target_folder_or_org"`
	RuntimeSA          string                 `json:"runtime_sa"`
	Topology           string                 `json:"topology"`
	DryRun             bool                   `json:"dry_run"`
	Accounts           []BootstrapGCPSAResult `json:"accounts"`
	ServiceAccountsMap map[string]string      `json:"service_accounts_map"`
}

type TerraformPlanCheckRequest struct {
	Resources []TerraformPlanResource `json:"resources"`
}

type RolloutTriggerRequest struct {
	Failed bool `json:"failed,omitempty"`
}

type DriftScanSummary struct {
	Scanned      int                    `json:"scanned"`
	DriftCount   int                    `json:"drift_count"`
	Results      []TerraformDriftResult `json:"results,omitempty"`
	ExpiredFlows int                    `json:"expired_flows"`
	RelayedCount int                    `json:"relayed_count"`
}

type RegistrySettings struct {
	JITMaxSeconds          int64
	PromoSoakSeconds       int64
	EmergencyReviewSeconds int64
	ReaperIntervalSeconds  int64
	DriftIntervalSeconds   int64
	FlowWarnSeconds        int64
	PerimeterSoakSeconds   int64
	RestMaxAttempts        int
	TokenLifetimeSeconds   int64
	TenantDefaultQuota     int
	TFStateBucket          string
	TFStateKMSKey          string
	CloudDNSZone           string
	CloudDNSProjectID      string
	IAPBackendService      string
}

func DefaultRegistrySettings() RegistrySettings {
	return RegistrySettings{
		JITMaxSeconds:          14400,
		PromoSoakSeconds:       0,
		EmergencyReviewSeconds: 86400,
		ReaperIntervalSeconds:  60,
		DriftIntervalSeconds:   300,
		FlowWarnSeconds:        86400,
		PerimeterSoakSeconds:   300,
		RestMaxAttempts:        3,
		TokenLifetimeSeconds:   3600,
		TenantDefaultQuota:     20,
	}
}

var (
	edgeProjectID    = regexp.MustCompile(`^[a-z][a-z0-9-]{4,28}[a-z0-9]$`)
	edgeResourceName = regexp.MustCompile(`^[a-z]([a-z0-9-]{0,61}[a-z0-9])?$`)
)

type EdgeSettings struct {
	DNSProjectID      string `json:"dnsProjectId"`
	DNSZone           string `json:"dnsZone"`
	IAPBackendService string `json:"iapBackendService"`
}

func (s EdgeSettings) Normalized() (EdgeSettings, error) {
	s.DNSProjectID, s.DNSZone, s.IAPBackendService = strings.TrimSpace(s.DNSProjectID), strings.TrimSpace(s.DNSZone), strings.TrimSpace(s.IAPBackendService)
	for _, f := range []struct {
		name, value string
		rule        *regexp.Regexp
	}{{"dnsProjectId", s.DNSProjectID, edgeProjectID}, {"dnsZone", s.DNSZone, edgeResourceName}, {"iapBackendService", s.IAPBackendService, edgeResourceName}} {
		if f.value != "" && !f.rule.MatchString(f.value) {
			return s, fmt.Errorf("%s is not a valid Google Cloud name", f.name)
		}
	}
	return s, nil
}

func (s EdgeSettings) Over(fallback EdgeSettings) EdgeSettings {
	if s.DNSProjectID != "" {
		fallback.DNSProjectID = s.DNSProjectID
	}
	if s.DNSZone != "" {
		fallback.DNSZone = s.DNSZone
	}
	if s.IAPBackendService != "" {
		fallback.IAPBackendService = s.IAPBackendService
	}
	return fallback
}

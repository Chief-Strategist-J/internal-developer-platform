package contracts

import "time"

type SyncPhase string

const (
	SyncPhasePending       SyncPhase = "PENDING"
	SyncPhaseSyncing       SyncPhase = "SYNCING"
	SyncPhaseSynced        SyncPhase = "SYNCED"
	SyncPhaseFailed        SyncPhase = "FAILED"
	SyncPhaseDriftDetected SyncPhase = "DRIFT_DETECTED"
	SyncPhaseRollingBack   SyncPhase = "ROLLING_BACK"
)

type HealthStatus string

const (
	HealthStatusHealthy     HealthStatus = "HEALTHY"
	HealthStatusProgressing HealthStatus = "PROGRESSING"
	HealthStatusDegraded    HealthStatus = "DEGRADED"
	HealthStatusMissing     HealthStatus = "MISSING"
	HealthStatusUnknown     HealthStatus = "UNKNOWN"
)

type DriftClassificationType string

const (
	DriftTypeAModified   DriftClassificationType = "TYPE_A_MODIFIED"
	DriftTypeBMissing    DriftClassificationType = "TYPE_B_MISSING"
	DriftTypeCExtraneous DriftClassificationType = "TYPE_C_EXTRANEOUS"
	DriftTypeDOrphaned   DriftClassificationType = "TYPE_D_ORPHANED"
)

type SyncCommand struct {
	ID                          string            `json:"id"`
	TenantID                    string            `json:"tenantId"`
	ServiceID                   string            `json:"serviceId"`
	AppName                     string            `json:"appName"`
	TargetRevision              string            `json:"targetRevision"`
	LastKnownGoodRevision       string            `json:"lastKnownGoodRevision,omitempty"`
	LastFailedSHA               string            `json:"lastFailedSha,omitempty"`
	Prune                       bool              `json:"prune"`
	DryRun                      bool              `json:"dryRun"`
	IsManualSync                bool              `json:"isManualSync"`
	ProjectEnforcesSig          bool              `json:"projectEnforcesSig"`
	CommitSigned                bool              `json:"commitSigned"`
	AllowedSigningKey           bool              `json:"allowedSigningKey"`
	RoleReviewed                bool              `json:"roleReviewed"`
	AllowWindowExists           bool              `json:"allowWindowExists"`
	InAllowWindow               bool              `json:"inAllowWindow"`
	InDenyWindow                bool              `json:"inDenyWindow"`
	WindowAllowsManual          bool              `json:"windowAllowsManual"`
	EmergencyChangePending      bool              `json:"emergencyChangePending"`
	EmergencyCommittedAndSigned bool              `json:"emergencyCommittedAndSigned"`
	OwnerAppMap                 map[string]string `json:"ownerAppMap,omitempty"`
	IdempotencyKey              string            `json:"idempotencyKey"`
	LeaseToken                  string            `json:"leaseToken,omitempty"`
	TokenExpired                bool              `json:"tokenExpired,omitempty"`
	LeaseExpired                bool              `json:"leaseExpired,omitempty"`
	TaskLeaseRequired           bool              `json:"taskLeaseRequired,omitempty"`
}

type RollbackResult struct {
	PreviousRevision string `json:"previousRevision"`
	RestoredRevision string `json:"restoredRevision"`
	Reason           string `json:"reason"`
	Success          bool   `json:"success"`
}

type ReconciliationRecord struct {
	ID                    string          `json:"id"`
	TenantID              string          `json:"tenantId"`
	ServiceID             string          `json:"serviceId"`
	AppName               string          `json:"appName"`
	TargetRevision        string          `json:"targetRevision"`
	CurrentRevision       string          `json:"currentRevision"`
	LastKnownGoodRevision string          `json:"lastKnownGoodRevision,omitempty"`
	LastFailedSHA         string          `json:"lastFailedSha,omitempty"`
	SyncPhase             SyncPhase       `json:"syncPhase"`
	HealthStatus          HealthStatus    `json:"healthStatus"`
	RollbackTriggered     bool            `json:"rollbackTriggered"`
	RollbackDetails       *RollbackResult `json:"rollbackDetails,omitempty"`
	IdempotencyKey        string          `json:"idempotencyKey"`
	Version               int64           `json:"version"`
	CreatedAt             time.Time       `json:"createdAt"`
	UpdatedAt             time.Time       `json:"updatedAt"`
}

type SyncResult struct {
	Reconciliation ReconciliationRecord `json:"reconciliation"`
	AppliedHooks   int                  `json:"appliedHooks"`
	Message        string               `json:"message"`
}

type FilterCriteria struct {
	TenantID  string
	ServiceID string
	SyncPhase SyncPhase
	Limit     int
	Offset    int
	LastID    string
}

type GitOpsWebhookPayload struct {
	RepositoryURL string `json:"repositoryUrl"`
	Branch        string `json:"branch"`
	CommitSHA     string `json:"commitSha"`
	Author        string `json:"author"`
	EventType     string `json:"eventType"`
}

type GitOpsWebhookResult struct {
	Accepted       bool     `json:"accepted"`
	RefreshedApps  []string `json:"refreshedApps"`
	TriggeredSyncs []string `json:"triggeredSyncs"`
	Message        string   `json:"message"`
}

type ClassifiedDriftItem struct {
	ResourceKind     string                  `json:"resourceKind"`
	ResourceName     string                  `json:"resourceName"`
	Namespace        string                  `json:"namespace"`
	Classification   DriftClassificationType `json:"classification"`
	LiveValue        string                  `json:"liveValue,omitempty"`
	DesiredValue     string                  `json:"desiredValue,omitempty"`
	FieldPath        string                  `json:"fieldPath,omitempty"`
	IsRuntimeIgnored bool                    `json:"isRuntimeIgnored"`
}

type DetailedDriftReport struct {
	AppName         string                `json:"appName"`
	TargetRevision  string                `json:"targetRevision"`
	HasDrift        bool                  `json:"hasDrift"`
	Items           []ClassifiedDriftItem `json:"items"`
	TotalDriftCount int                   `json:"totalDriftCount"`
	IgnoredCount    int                   `json:"ignoredCount"`
	CanAutoSync     bool                  `json:"canAutoSync"`
}

type SecretMechanismType string

const (
	SecretMechanismSealedSecrets           SecretMechanismType = "SEALED_SECRETS"
	SecretMechanismExternalSecretsOperator SecretMechanismType = "EXTERNAL_SECRETS_OPERATOR"
	SecretMechanismSecretsStoreCSI         SecretMechanismType = "SECRETS_STORE_CSI_DRIVER"
)

type SecretBackendConfig struct {
	TenantID         string              `json:"tenantId"`
	Mechanism        SecretMechanismType `json:"mechanism"`
	VaultEndpoint    string              `json:"vaultEndpoint,omitempty"`
	ClusterScope     string              `json:"clusterScope,omitempty"`
	SecretStoreRef   string              `json:"secretStoreRef,omitempty"`
	CSIDriverName    string              `json:"csiDriverName,omitempty"`
	EncryptionKeyRef string              `json:"encryptionKeyRef,omitempty"`
	Enabled          bool                `json:"enabled"`
}

type SecretReference struct {
	Name          string              `json:"name"`
	Namespace     string              `json:"namespace"`
	Mechanism     SecretMechanismType `json:"mechanism"`
	RemoteKeyRef  string              `json:"remoteKeyRef,omitempty"`
	EncryptedData map[string]string   `json:"encryptedData,omitempty"`
}

type SecretSyncValidationResult struct {
	Allowed       bool                `json:"allowed"`
	Mechanism     SecretMechanismType `json:"mechanism"`
	Reason        string              `json:"reason"`
	ViolationCode string              `json:"violationCode,omitempty"`
}

type OutboxEventType string

const (
	OutboxEventReconciliationSucceeded OutboxEventType = "ReconciliationSucceeded"
	OutboxEventReconciliationFailed    OutboxEventType = "ReconciliationFailed"
	OutboxEventRollbackTriggered       OutboxEventType = "RollbackTriggered"
	OutboxEventWebhookReceived         OutboxEventType = "WebhookReceived"
)

type WebhookInboxRecord struct {
	TenantID      string
	ID            string
	DeliveryKey   string
	RepositoryURL string
	Branch        string
	CommitSHA     string
	Body          []byte
	ReceivedAt    time.Time
	ProcessedAt   *time.Time
	Attempts      int
	ExpiresAt     time.Time
}

type WebhookConfig struct {
	Secret               string
	ReplayWindow         time.Duration
	InboxRetention       time.Duration
	MaxBodyBytes         int64
	PollInterval         time.Duration
	BatchSize            int
	DefaultWebhookTenant string
}

type WebhookIngressInput struct {
	TenantID    string
	DeliveryKey string
	Payload     GitOpsWebhookPayload
	Body        []byte
	Retention   time.Duration
}

type OutboxEvent struct {
	ID          string          `json:"id"`
	TenantID    string          `json:"tenantId"`
	AggregateID string          `json:"aggregateId"`
	EventType   OutboxEventType `json:"eventType"`
	AppName     string          `json:"appName"`
	Revision    string          `json:"revision"`
	OccurredAt  time.Time       `json:"occurredAt"`
	Traceparent string          `json:"-"`
}

const (
	SpanOutboxRelayRun         = "gitops-reconciliation.lifecycle.outbox-relay.run"
	SpanWebhookInboxRun        = "gitops-reconciliation.lifecycle.webhook-inbox.run"
	SpanWebhookInboxItem       = "gitops-reconciliation.webhook-inbox.process_item"
	SpanRetryAttempt           = "gitops.reconciliation.retry_tx.attempt"
	SpanTaskLease              = "gitops-reconciliation.task-lease.evaluate"
	SpanArgoTriggerSync        = "POST argocd trigger_sync"
	SpanArgoGetApplication     = "GET argocd get_application"
	SpanArgoListApplications   = "GET argocd list_applications"
	SpanArgoRefreshApplication = "GET argocd refresh_application"
)

type ClusterRing string

const (
	ClusterRingCanary    ClusterRing = "CANARY"
	ClusterRingStaging   ClusterRing = "STAGING"
	ClusterRingProdWave1 ClusterRing = "PROD_WAVE_1"
	ClusterRingProdWave2 ClusterRing = "PROD_WAVE_2"
)

type FleetRolloutTarget struct {
	ClusterName string      `json:"clusterName"`
	Ring        ClusterRing `json:"ring"`
	Namespace   string      `json:"namespace"`
	ProjectName string      `json:"projectName"`
}

type FleetRolloutCommand struct {
	TenantID       string               `json:"tenantId"`
	AppName        string               `json:"appName"`
	TargetRevision string               `json:"targetRevision"`
	Targets        []FleetRolloutTarget `json:"targets"`
}

type FleetTargetResult struct {
	ClusterName  string       `json:"clusterName"`
	Ring         ClusterRing  `json:"ring"`
	SyncPhase    SyncPhase    `json:"syncPhase"`
	HealthStatus HealthStatus `json:"healthStatus"`
	Error        string       `json:"error,omitempty"`
}

type FleetRolloutResult struct {
	AppName        string              `json:"appName"`
	TargetRevision string              `json:"targetRevision"`
	Halted         bool                `json:"halted"`
	HaltedRing     ClusterRing         `json:"haltedRing,omitempty"`
	Results        []FleetTargetResult `json:"results"`
}

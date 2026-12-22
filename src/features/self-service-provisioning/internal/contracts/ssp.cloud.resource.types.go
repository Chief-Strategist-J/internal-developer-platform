/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SSP CLOUD RESOURCE & OPERATION CONTRACTS (SSP-10)

 1. Role:
    - Strongly typed structs matching cloud-resource.json, cloud-operation.json, cluster-infrastructure.json,
    and self-service-provisioning/v1/openapi.yaml envelopes.
 2. Invariants:
    - Zero untyped maps except explicitly serialized metadata internal structs; zero inline comments below header.
*/
package contracts

type CloudTag struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

type CloudOperationFailure struct {
	Category  string `json:"category"`
	Message   string `json:"message"`
	Retryable bool   `json:"retryable"`
}

type CloudResource struct {
	TenantID           string            `json:"tenantId"`
	ResourceID         string            `json:"resourceId"`
	Provider           string            `json:"provider"`
	ConnectionID       string            `json:"connectionId"`
	Region             string            `json:"region"`
	ResourceType       string            `json:"resourceType"`
	ProviderResourceID string            `json:"providerResourceId"`
	Name               string            `json:"name"`
	Environment        string            `json:"environment,omitempty"`
	ProjectID          string            `json:"projectId,omitempty"`
	WorkspaceID        string            `json:"workspaceId,omitempty"`
	Status             string            `json:"status"`
	ManagedBy          string            `json:"managedBy"`
	Tags               []CloudTag        `json:"tags"`
	ProviderCreatedAt  string            `json:"providerCreatedAt,omitempty"`
	DiscoveredAt       string            `json:"discoveredAt"`
	LastSyncedAt       string            `json:"lastSyncedAt"`
	Version            int64             `json:"version"`
	Metadata           map[string]string `json:"-"`
}

type ResourceRelationship struct {
	TenantID            string `json:"tenantId"`
	RelationID          string `json:"relationId"`
	Type                string `json:"type"`
	Direction           string `json:"direction"`
	RelatedResourceID   string `json:"relatedResourceId"`
	RelatedResourceType string `json:"relatedResourceType"`
	RelatedResourceName string `json:"relatedResourceName"`
}

type ResourceHistoryChange struct {
	Attribute string `json:"attribute"`
	Before    string `json:"before,omitempty"`
	After     string `json:"after,omitempty"`
}

type ResourceHistoryEntry struct {
	TenantID   string                  `json:"tenantId"`
	EntryID    string                  `json:"entryId"`
	ResourceID string                  `json:"resourceId"`
	OccurredAt string                  `json:"occurredAt"`
	Kind       string                  `json:"kind"`
	ActorID    string                  `json:"actorId,omitempty"`
	RunID      string                  `json:"runId,omitempty"`
	Summary    string                  `json:"summary"`
	Changes    []ResourceHistoryChange `json:"changes"`
}

type ResourceTags struct {
	TenantID   string     `json:"tenantId"`
	ResourceID string     `json:"resourceId"`
	Tags       []CloudTag `json:"tags"`
}

type ResourceMetricPoint struct {
	Timestamp string  `json:"timestamp"`
	Value     float64 `json:"value"`
}

type ResourceMetricSeries struct {
	Metric string                `json:"metric"`
	Unit   string                `json:"unit"`
	Points []ResourceMetricPoint `json:"points"`
}

type ResourceMetrics struct {
	TenantID    string                 `json:"tenantId"`
	ResourceID  string                 `json:"resourceId"`
	Window      string                 `json:"window"`
	Series      []ResourceMetricSeries `json:"series"`
	CollectedAt string                 `json:"collectedAt"`
}

type ResourceTerraformLink struct {
	TenantID         string `json:"tenantId"`
	ResourceID       string `json:"resourceId"`
	Managed          bool   `json:"managed"`
	ProjectID        string `json:"projectId,omitempty"`
	WorkspaceID      string `json:"workspaceId,omitempty"`
	Address          string `json:"address,omitempty"`
	ModuleAddress    string `json:"moduleAddress,omitempty"`
	LastAppliedRunID string `json:"lastAppliedRunId,omitempty"`
	LastAppliedAt    string `json:"lastAppliedAt,omitempty"`
}

type CloudOperation struct {
	TenantID    string                 `json:"tenantId"`
	OperationID string                 `json:"operationId"`
	Kind        string                 `json:"kind"`
	ResourceID  string                 `json:"resourceId"`
	Provider    string                 `json:"provider,omitempty"`
	Status      string                 `json:"status"`
	RequestedBy string                 `json:"requestedBy"`
	RequestedAt string                 `json:"requestedAt"`
	CompletedAt string                 `json:"completedAt,omitempty"`
	Failure     *CloudOperationFailure `json:"failure,omitempty"`
}

type ClusterInfrastructureLink struct {
	TenantID                string `json:"tenantId"`
	ClusterID               string `json:"clusterId"`
	InfrastructureProjectID string `json:"infrastructureProjectId"`
	WorkspaceID             string `json:"workspaceId,omitempty"`
	Provider                string `json:"provider"`
	ClusterResourceID       string `json:"clusterResourceId"`
	ClusterName             string `json:"clusterName"`
	ConnectionMode          string `json:"connectionMode"`
	ConnectionStatus        string `json:"connectionStatus"`
	RegisteredBy            string `json:"registeredBy"`
	RegisteredAt            string `json:"registeredAt"`
}

type ClusterConnectionStatus struct {
	TenantID           string `json:"tenantId"`
	ClusterID          string `json:"clusterId"`
	Status             string `json:"status"`
	ConnectionMode     string `json:"connectionMode"`
	APIServerReachable bool   `json:"apiServerReachable"`
	LastCheckedAt      string `json:"lastCheckedAt,omitempty"`
	LastConnectedAt    string `json:"lastConnectedAt,omitempty"`
	FailureReason      string `json:"failureReason,omitempty"`
	NextRetryAt        string `json:"nextRetryAt,omitempty"`
}

type RegisterClusterFromInfrastructureRequest struct {
	InfrastructureProjectID string `json:"infrastructureProjectId"`
	Provider                string `json:"provider"`
	ClusterResourceID       string `json:"clusterResourceId"`
	ClusterName             string `json:"clusterName"`
	ConnectionMode          string `json:"connectionMode"`
}

type AwsInstanceActionRequest struct {
	ConnectionID string `json:"connectionId"`
	Region       string `json:"region"`
}

type GcpInstanceActionRequest struct {
	ConnectionID string `json:"connectionId"`
	Zone         string `json:"zone"`
}

type CloudResourceFilter struct {
	Provider     string
	Region       string
	ResourceType string
	Environment  string
	Status       string
}

type CloudListEnvelope[T any] struct {
	Items     []T  `json:"items"`
	Truncated bool `json:"truncated"`
	Partial   bool `json:"partial"`
}

type ProviderActionInput struct {
	Provider     string
	Kind         string
	ResourceID   string
	ConnectionID string
	Location     string
}

type InstanceActionInput struct {
	TenantID     string
	ActorID      string
	Provider     string
	InstanceID   string
	ConnectionID string
	Location     string
	Action       string
}

/*
ALGORITHM & ARCHITECTURE BLUEPRINT: Routing RESOURCE AND DELIVERY TYPES

  - The shared head of every routing resource, the portal-owned delivery settings and the write unit.
*/
package contracts

import "time"

const (
	StateActive        = "ACTIVE"
	StateDeletePending = "DELETE_PENDING"
	StateDeleted       = "DELETED"

	OperationCreate   = "CREATE"
	OperationUpdate   = "UPDATE"
	OperationDelete   = "DELETE"
	OperationRollback = "ROLLBACK"

	SeverityError = "ERROR"

	LedgerCommit = "COMMIT"
	LedgerSync   = "SYNC"
	LedgerVerify = "VERIFY"
)

const (
	RuleNotConfigured = "routing.delivery-not-configured"
	RuleInvalid       = "routing.resource-invalid"
	RuleRolloutHost   = "routing.host-owned-by-rollout"
	RuleApprover      = "routing.approver-differs-from-author"
	RuleInUse         = "routing.resource-in-use"
)

type Head struct {
	ID          string    `json:"id"`
	ClusterID   string    `json:"clusterId"`
	Environment string    `json:"environment"`
	Namespace   string    `json:"namespace"`
	Name        string    `json:"name"`
	State       string    `json:"state"`
	Version     int64     `json:"version"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

func (h *Head) Base() *Head { return h }

type Resource interface {
	Base() *Head
	Kind() string
}

func (*Gateway) Kind() string          { return ResourceKindGateway }
func (*VirtualService) Kind() string   { return ResourceKindVirtualService }
func (*DestinationRule) Kind() string  { return ResourceKindDestinationRule }
func (*ServiceEntry) Kind() string     { return ResourceKindServiceEntry }
func (*EgressGateway) Kind() string    { return ResourceKindEgressGateway }
func (*AppTrafficPolicy) Kind() string { return ResourceKindAppTrafficPolicy }

func NewResource(kind string) Resource {
	switch kind {
	case ResourceKindGateway:
		return &Gateway{}
	case ResourceKindVirtualService:
		return &VirtualService{}
	case ResourceKindDestinationRule:
		return &DestinationRule{}
	case ResourceKindServiceEntry:
		return &ServiceEntry{}
	case ResourceKindEgressGateway:
		return &EgressGateway{}
	}
	return &AppTrafficPolicy{}
}

type DeliverySettings struct {
	ClusterID           string  `json:"clusterId"`
	GitRepositoryURL    string  `json:"gitRepositoryUrl"`
	GitRef              string  `json:"gitRef"`
	ManifestPath        string  `json:"manifestPath"`
	ArgoApplicationName string  `json:"argoApplicationName"`
	ChangeExpirySeconds int     `json:"changeExpirySeconds"`
	SyncTimeoutSeconds  int     `json:"syncTimeoutSeconds"`
	VerifyTimeoutSecs   int     `json:"verifyTimeoutSeconds"`
	MaxErrorRatio       float64 `json:"maxErrorRatio"`
	MaxP99LatencyMs     int     `json:"maxP99LatencyMs"`
	Version             int64   `json:"version"`
}

type Scope struct {
	TenantID string
	ActorID  string
	Platform bool
}

type Write struct {
	Resource Resource
	Change   NetworkChange
	Diff     NetworkChangeDiff
}

type Accepted struct {
	ChangeID   string
	ResourceID string
	Kind       string
	CreatedAt  time.Time
}

const (
	OperationKind   = "network-change"
	OperationQueued = "QUEUED"
	SpanPrefix      = "routing"
)

type OperationResource struct {
	Type string `json:"type"`
	ID   string `json:"id"`
}

type Operation struct {
	ID        string            `json:"id"`
	Kind      string            `json:"kind"`
	Status    string            `json:"status"`
	Resource  OperationResource `json:"resource"`
	StatusURL string            `json:"statusUrl"`
	CreatedAt time.Time         `json:"createdAt"`
}

type PlatformSettingsRequest struct {
	ApplyLeaseSeconds     *int    `json:"applyLeaseSeconds"`
	EgressGatewaySelector *string `json:"egressGatewaySelector"`
}

type PlatformSettings struct {
	PlatformSettingsRequest
	Version int64 `json:"version"`
}

type GitHostRequest struct {
	Host string `json:"host"`
}

type GitHost struct {
	Host      string    `json:"host"`
	CreatedBy string    `json:"createdBy"`
	CreatedAt time.Time `json:"createdAt"`
}

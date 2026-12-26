/*
ALGORITHM & ARCHITECTURE BLUEPRINT: Routing TYPES

  - Domain models, DTOs and domain errors.
*/
package contracts

import "time"

const (
	ChangeStateValidating           = "VALIDATING"
	ChangeStateInvalid              = "INVALID"
	ChangeStatePlanned              = "PLANNED"
	ChangeStateAwaitingApproval     = "AWAITING_APPROVAL"
	ChangeStateApproved             = "APPROVED"
	ChangeStateExpired              = "EXPIRED"
	ChangeStateCommitting           = "COMMITTING"
	ChangeStateAwaitingSync         = "AWAITING_SYNC"
	ChangeStateVerifying            = "VERIFYING"
	ChangeStateSucceeded            = "SUCCEEDED"
	ChangeStateFailed               = "FAILED"
	ChangeStatePendingConfirmation  = "PENDING_CONFIRMATION"
	ChangeStateRolledBack           = "ROLLED_BACK"
	ResourceKindGateway             = "GATEWAY"
	ResourceKindVirtualService      = "VIRTUAL_SERVICE"
	ResourceKindDestinationRule     = "DESTINATION_RULE"
	ResourceKindServiceEntry        = "SERVICE_ENTRY"
	ResourceKindEgressGateway       = "EGRESS_GATEWAY"
	ResourceKindAppTrafficPolicy    = "APP_TRAFFIC_POLICY"
)

type GatewayServer struct {
	Port          int      `json:"port"`
	Protocol      string   `json:"protocol"`
	Hosts         []string `json:"hosts"`
	TlsMode       string   `json:"tlsMode,omitempty"`
	TlsSecretName string   `json:"tlsSecretName,omitempty"`
}

type RouteMatch struct {
	Kind  string `json:"kind"`
	Key   string `json:"key,omitempty"`
	Value string `json:"value"`
}

type RouteDestination struct {
	Host   string `json:"host"`
	Port   int    `json:"port,omitempty"`
	Subset string `json:"subset,omitempty"`
	Weight int    `json:"weight"`
}

type Route struct {
	ID           string             `json:"id"`
	Name         string             `json:"name,omitempty"`
	Position     int                `json:"position"`
	Matches      []RouteMatch       `json:"matches,omitempty"`
	Destinations []RouteDestination `json:"destinations"`
}

type RouteRequest struct {
	Name         string             `json:"name,omitempty"`
	Matches      []RouteMatch       `json:"matches,omitempty"`
	Destinations []RouteDestination `json:"destinations"`
}

type ReorderRoutesRequest struct {
	RouteIds []string `json:"routeIds"`
}

type Subset struct {
	Name   string            `json:"name"`
	Labels map[string]string `json:"labels"`
}

type Outlier struct {
	ConsecutiveErrors  int `json:"consecutiveErrors,omitempty"`
	IntervalMs         int `json:"intervalMs,omitempty"`
	BaseEjectionMs     int `json:"baseEjectionMs,omitempty"`
	MaxEjectionPercent int `json:"maxEjectionPercent,omitempty"`
}

type ConnectionPolicy struct {
	LbAlgorithm    string   `json:"lbAlgorithm,omitempty"`
	MaxConnections int      `json:"maxConnections,omitempty"`
	Outlier        *Outlier `json:"outlier,omitempty"`
}

type Retries struct {
	Attempts        int      `json:"attempts"`
	PerTryTimeoutMs int      `json:"perTryTimeoutMs,omitempty"`
	RetryOn         []string `json:"retryOn,omitempty"`
}

type ServicePort struct {
	Number   int    `json:"number"`
	Name     string `json:"name"`
	Protocol string `json:"protocol"`
}

type ServiceEndpoint struct {
	Address string `json:"address"`
	Port    int    `json:"port,omitempty"`
}

type EgressServer struct {
	Port     int    `json:"port"`
	Protocol string `json:"protocol"`
}

type Gateway struct {
	Head
	Servers     []GatewayServer `json:"servers"`
}

type CreateGatewayRequest struct {
	Environment string          `json:"environment"`
	Namespace   string          `json:"namespace"`
	Name        string          `json:"name"`
	Servers     []GatewayServer `json:"servers"`
}

type UpdateGatewayRequest struct {
	Servers []GatewayServer `json:"servers,omitempty"`
}

type VirtualService struct {
	Head
	Hosts       []string  `json:"hosts"`
	GatewayIds  []string  `json:"gatewayIds,omitempty"`
	Routes      []Route   `json:"routes"`
}

type CreateVirtualServiceRequest struct {
	Environment string         `json:"environment"`
	Namespace   string         `json:"namespace"`
	Name        string         `json:"name"`
	Hosts       []string       `json:"hosts"`
	GatewayIds  []string       `json:"gatewayIds,omitempty"`
	Routes      []RouteRequest `json:"routes"`
}

type UpdateVirtualServiceRequest struct {
	Hosts      []string `json:"hosts,omitempty"`
	GatewayIds []string `json:"gatewayIds,omitempty"`
}

type DestinationRule struct {
	Head
	Host          string            `json:"host"`
	Subsets       []Subset          `json:"subsets,omitempty"`
	TrafficPolicy *ConnectionPolicy `json:"trafficPolicy,omitempty"`
}

type CreateDestinationRuleRequest struct {
	Environment   string            `json:"environment"`
	Namespace     string            `json:"namespace"`
	Name          string            `json:"name"`
	Host          string            `json:"host"`
	Subsets       []Subset          `json:"subsets,omitempty"`
	TrafficPolicy *ConnectionPolicy `json:"trafficPolicy,omitempty"`
}

type UpdateDestinationRuleRequest struct {
	Host          string            `json:"host,omitempty"`
	Subsets       []Subset          `json:"subsets,omitempty"`
	TrafficPolicy *ConnectionPolicy `json:"trafficPolicy,omitempty"`
}

type ServiceEntry struct {
	Head
	Hosts       []string          `json:"hosts"`
	Location    string            `json:"location"`
	Resolution  string            `json:"resolution"`
	Ports       []ServicePort     `json:"ports"`
	Endpoints   []ServiceEndpoint `json:"endpoints,omitempty"`
}

type CreateServiceEntryRequest struct {
	Environment string            `json:"environment"`
	Namespace   string            `json:"namespace"`
	Name        string            `json:"name"`
	Hosts       []string          `json:"hosts"`
	Location    string            `json:"location"`
	Resolution  string            `json:"resolution"`
	Ports       []ServicePort     `json:"ports"`
	Endpoints   []ServiceEndpoint `json:"endpoints,omitempty"`
}

type UpdateServiceEntryRequest struct {
	Hosts      []string          `json:"hosts,omitempty"`
	Location   string            `json:"location,omitempty"`
	Resolution string            `json:"resolution,omitempty"`
	Ports      []ServicePort     `json:"ports,omitempty"`
	Endpoints  []ServiceEndpoint `json:"endpoints,omitempty"`
}

type EgressGateway struct {
	Head
	Servers     []EgressServer `json:"servers"`
	Hosts       []string       `json:"hosts"`
}

type CreateEgressGatewayRequest struct {
	Environment string         `json:"environment"`
	Namespace   string         `json:"namespace"`
	Name        string         `json:"name"`
	Servers     []EgressServer `json:"servers"`
	Hosts       []string       `json:"hosts"`
}

type UpdateEgressGatewayRequest struct {
	Servers []EgressServer `json:"servers,omitempty"`
	Hosts   []string       `json:"hosts,omitempty"`
}

type PutSubsetsRequest struct {
	Subsets []Subset `json:"subsets"`
}

type PutConnectionPolicyRequest struct {
	LbAlgorithm    string   `json:"lbAlgorithm,omitempty"`
	MaxConnections int      `json:"maxConnections,omitempty"`
	Outlier        *Outlier `json:"outlier,omitempty"`
}

type Finding struct {
	Code     string `json:"code"`
	Severity string `json:"severity"`
	Field    string `json:"field,omitempty"`
	Detail   string `json:"detail"`
}

type ValidationResult struct {
	Valid    bool      `json:"valid"`
	Findings []Finding `json:"findings"`
}

type GatewayStatus struct {
	Programmed bool   `json:"programmed"`
	Message    string `json:"message,omitempty"`
}

type GatewayAddress struct {
	Type  string `json:"type"`
	Value string `json:"value"`
}

type CircuitBreaker struct {
	MaxConnections           int      `json:"maxConnections,omitempty"`
	MaxPendingRequests       int      `json:"maxPendingRequests,omitempty"`
	MaxRequestsPerConnection int      `json:"maxRequestsPerConnection,omitempty"`
	Outlier                  *Outlier `json:"outlier,omitempty"`
}

type AppTrafficPolicy struct {
	Head
	AppID          string          `json:"appId"`
	Host           string          `json:"host"`
	TimeoutMs      int             `json:"timeoutMs,omitempty"`
	Retries        *Retries        `json:"retries,omitempty"`
	LbAlgorithm    string          `json:"lbAlgorithm,omitempty"`
	CircuitBreaker *CircuitBreaker `json:"circuitBreaker,omitempty"`
}

type PutAppTrafficPolicyRequest struct {
	ClusterID      string          `json:"clusterId"`
	Namespace      string          `json:"namespace"`
	Host           string          `json:"host"`
	TimeoutMs      int             `json:"timeoutMs,omitempty"`
	Retries        *Retries        `json:"retries,omitempty"`
	LbAlgorithm    string          `json:"lbAlgorithm,omitempty"`
	CircuitBreaker *CircuitBreaker `json:"circuitBreaker,omitempty"`
}

type PutTimeoutRequest struct {
	TimeoutMs int `json:"timeoutMs"`
}

type PutLoadBalancingRequest struct {
	LbAlgorithm string `json:"lbAlgorithm"`
}

type NetworkChange struct {
	ID             string     `json:"id"`
	ClusterID      string     `json:"clusterId"`
	Environment    string     `json:"environment"`
	ResourceKind   string     `json:"resourceKind"`
	ResourceID     string     `json:"resourceId"`
	Operation      string     `json:"operation"`
	State          string     `json:"state"`
	PlanHash       string     `json:"planHash,omitempty"`
	ExpiresAt      *time.Time `json:"expiresAt,omitempty"`
	AuthorID       string     `json:"authorId"`
	ApproverID     string     `json:"approverId,omitempty"`
	ApprovedAt     *time.Time `json:"approvedAt,omitempty"`
	GitCommit      string     `json:"gitCommit,omitempty"`
	PullRequestURL string     `json:"pullRequestUrl,omitempty"`
	FailureCode    string     `json:"failureCode,omitempty"`
	RollbackOf     string     `json:"rollbackOf,omitempty"`
	Version        int64      `json:"version"`
	CreatedAt      time.Time  `json:"createdAt"`
	UpdatedAt      time.Time  `json:"updatedAt"`
}

type NetworkChangeDiff struct {
	ChangeID       string `json:"changeId"`
	ManifestBefore string `json:"manifestBefore"`
	ManifestAfter  string `json:"manifestAfter"`
	PlanHash       string `json:"planHash"`
}

type NetworkChangeStatus struct {
	ChangeID    string    `json:"changeId"`
	State       string    `json:"state"`
	FailureCode string    `json:"failureCode,omitempty"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

type PlanHashRequest struct {
	PlanHash string `json:"planHash"`
}

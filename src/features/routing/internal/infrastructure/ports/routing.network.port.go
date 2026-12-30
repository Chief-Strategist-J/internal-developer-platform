/*
ALGORITHM & ARCHITECTURE BLUEPRINT: Routing OUTBOUND PORTS

  - Persistence, Git manifests, Argo CD sync and the three cross-feature asks.
*/
package ports

import (
	"context"
	"time"

	"internal-developer-platform/src/features/routing/internal/contracts"
)

type ResourceQuery struct {
	TenantID  string
	ClusterID string
	Kind      string
	ID        string
}

type ChangeFilter struct {
	State      string
	ClusterID  string
	ResourceID string
}

type ResourceRepositoryPort interface {
	Get(ctx context.Context, query ResourceQuery) (contracts.Resource, error)
	List(ctx context.Context, query ResourceQuery) ([]contracts.Resource, error)
	Commit(ctx context.Context, tenantID string, write contracts.Write) error
	Policy(ctx context.Context, tenantID, appID, environment string) (contracts.AppTrafficPolicy, error)
}

type ChangeRepositoryPort interface {
	GetChange(ctx context.Context, tenantID, changeID string) (contracts.NetworkChange, error)
	ListChanges(ctx context.Context, tenantID string, filter ChangeFilter) ([]contracts.NetworkChange, error)
	GetChangeDiff(ctx context.Context, tenantID, changeID string) (contracts.NetworkChangeDiff, error)
	SaveChange(ctx context.Context, tenantID string, change contracts.NetworkChange) error
	ClaimChanges(ctx context.Context, owner string, leaseSeconds int, handled []string) ([]ClaimedChange, error)
	BeginStep(ctx context.Context, tenantID, changeID, step string) (Step, error)
}

type SettingsRepositoryPort interface {
	Settings(ctx context.Context, tenantID, clusterID string) (contracts.DeliverySettings, error)
	SaveSettings(ctx context.Context, tenantID string, settings contracts.DeliverySettings) error
}

type PlatformRepositoryPort interface {
	Platform(ctx context.Context) (contracts.PlatformSettings, error)
	SavePlatform(ctx context.Context, scope contracts.Scope, settings contracts.PlatformSettings) error
	Hosts(ctx context.Context) ([]contracts.GitHost, error)
	AddHost(ctx context.Context, scope contracts.Scope, host string) error
	RemoveHost(ctx context.Context, scope contracts.Scope, host string) error
}

type RoutingRepositoryPort interface {
	PlatformRepositoryPort
	ResourceRepositoryPort
	ChangeRepositoryPort
	SettingsRepositoryPort
}

type ClaimedChange struct {
	TenantID string
	ID       string
}

type Step struct {
	ElapsedSeconds int
}

type Manifest struct {
	Path         string
	Content      []byte
	Message      string
	AllowedHosts []string
}

type ManifestRepositoryPort interface {
	CommitManifest(ctx context.Context, settings contracts.DeliverySettings, manifest Manifest) (string, error)
}

type SyncState struct {
	Done   bool
	Failed bool
}

type GitOpsSyncPort interface {
	Sync(ctx context.Context, application, revision string) (SyncState, error)
}

type ServiceRef struct {
	TenantID  string
	ClusterID string
	Namespace string
	Host      string
	Subset    string
}

type MeshServicePort interface {
	ReadyEndpoints(ctx context.Context, service ServiceRef) (int, error)
	NamespaceAccess(ctx context.Context, service ServiceRef) error
}

type RolloutHostGuardPort interface {
	HostOwnedByRollout(ctx context.Context, service ServiceRef) (bool, error)
}

type AppDirectoryPort interface {
	AppExists(ctx context.Context, tenantID, appID string) (bool, error)
}

type HealthSample struct {
	ErrorRatio   float64
	P99LatencyMs float64
}

type TrafficHealthPort interface {
	Sample(ctx context.Context, service ServiceRef) (HealthSample, error)
}

type GatewayRuntimePort interface {
	Status(ctx context.Context, namespace, name string) (contracts.GatewayStatus, error)
	Addresses(ctx context.Context) ([]contracts.GatewayAddress, error)
}

type ClockPort interface {
	Now() time.Time
	After(seconds int) time.Time
}

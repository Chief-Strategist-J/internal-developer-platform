/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SELF-SERVICE PROVISIONING MODULE (V.3 role 15, X-05)

 1. Role:
    - Assembles cluster & cloud resource client adapters, service, REST handler, router, and sweeper lifecycle.
 2. Invariants:
    - Zero goroutines or tickers in BuildModule (G-11); does not export Service (X-05).
    - Zero inline comments below this header.
*/
package selfserviceprovisioning

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"net/http"
	"time"

	"github.com/redis/go-redis/v9"
	"k8s.io/client-go/kubernetes"

	restv1 "internal-developer-platform/src/features/self-service-provisioning/internal/api/rest/v1"
	"internal-developer-platform/src/features/self-service-provisioning/internal/contracts"
	"internal-developer-platform/src/features/self-service-provisioning/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/self-service-provisioning/internal/infrastructure/lifecycle"
	"internal-developer-platform/src/features/self-service-provisioning/internal/infrastructure/ports"
	"internal-developer-platform/src/features/self-service-provisioning/internal/infrastructure/queries"
	"internal-developer-platform/src/features/self-service-provisioning/internal/service"
	"internal-developer-platform/src/infra/clients/cloudresource"
	"internal-developer-platform/src/infra/clients/cluster"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/messaging"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/shared/kernel"
)

type ModuleDeps struct {
	DB                    *sql.DB
	K8sClient             kubernetes.Interface
	Config                *config.AppConfig
	RedisAddr             string
	ResilienceCfg         resilience.ResilienceConfig
	GCPCredentials        GCPCredentialStore
	CloudSessions         CloudSessionBridge
	RBACMiddleware        *middleware.RBACMiddleware
	IdempotencyMiddleware *middleware.IdempotencyMiddleware
	Broker                *messaging.Publisher
	GCPAllowedAPIBaseURLs []string
}

type SelfServiceProvisioningModule struct {
	svc        *service.SelfServiceProvisioningService
	cloudSvc   *service.CloudDiscoveryService
	router     *restv1.SelfServiceProvisioningRouter
	lifecycles []kernel.Lifecycle
}

func newSSPCloudID(prefix string) string {
	buf := make([]byte, 12)
	_, _ = rand.Read(buf)
	return prefix + hex.EncodeToString(buf)
}

func BuildModule(deps ModuleDeps) *SelfServiceProvisioningModule {
	svc := service.NewSelfServiceProvisioningService(buildClusterPort(deps), buildCloudResourcePort(deps))
	wireProvisioningPorts(svc, deps.DB, deps.GCPCredentials, deps.GCPAllowedAPIBaseURLs)
	handler := restv1.NewSelfServiceProvisioningHandler(svc)
	handler.SetPlatformCluster(platformCluster(deps))
	router := restv1.NewSelfServiceProvisioningRouter(handler, deps.RBACMiddleware, deps.IdempotencyMiddleware)
	cloudSvc := wireCloudDiscoveryService(deps, router)
	return &SelfServiceProvisioningModule{
		svc:      svc,
		cloudSvc: cloudSvc,
		router:   router,

		lifecycles: buildProvisioningLifecycles(svc, deps),
	}
}

func platformCluster(deps ModuleDeps) restv1.PlatformCluster {
	if deps.K8sClient == nil || deps.Config == nil || !deps.Config.Kubernetes.ClusterInfo.Enabled || len(deps.Config.Mesh.ClusterIDs) == 0 {
		return restv1.PlatformCluster{}
	}
	ids := deps.Config.Mesh.ClusterIDs
	return restv1.PlatformCluster{IDs: ids, Record: func(ctx context.Context) contracts.ClusterRecord {
		status := cluster.ClusterStatusReady
		if _, err := deps.K8sClient.Discovery().ServerVersion(); err != nil {
			status = cluster.ClusterStatusDegraded
			observability.GetLogger().Warn(ctx, "platform cluster unreachable", observability.String("cluster_id", ids[0]), observability.String("error", err.Error()))
		}
		return contracts.ClusterRecord{Spec: contracts.ClusterSpec{ClusterID: ids[0]}, Status: status}
	}}
}

func wireCloudDiscoveryService(deps ModuleDeps, router *restv1.SelfServiceProvisioningRouter) *service.CloudDiscoveryService {
	var cfg config.AppConfig
	if deps.Config != nil {
		cfg = *deps.Config
	}
	awsBase := cfg.AWS.STSEndpoint
	if len(cfg.AWS.AllowedAPIBaseURLs) > 0 {
		awsBase = cfg.AWS.AllowedAPIBaseURLs[0]
	}
	provHTTP := adapters.NewCloudProviderHTTPAdapter(awsBase, cfg.GCP.CloudSQLAdminURL, time.Duration(cfg.SelfService.DiscoveryTimeoutSeconds)*time.Second, cfg.SelfService.MaxResponseBytes)
	cloudSvc := service.NewCloudDiscoveryService(adapters.NewPostgresCloudDiscoveryAdapter(deps.DB), provHTTP, service.CloudDiscoveryConfigValues{
		OperationPathPrefx: cfg.SelfService.AsyncOperationPathPrefix,
	}, time.Now, newSSPCloudID)
	cloudSvc.SetRegionSources(service.CloudRegionSources{
		Regions:     adapters.NewCloudRegionSDKAdapter(time.Duration(cfg.SelfService.DiscoveryTimeoutSeconds)*time.Second, deps.ResilienceCfg),
		Connections: deps.CloudSessions, GCPConnections: adapters.NewPostgresGCPConnectionAdapter(deps.DB), GCPCredentials: deps.GCPCredentials,
	})
	router.SetChoiceListHandler(restv1.NewChoiceListHandler(service.NewChoiceListService(adapters.NewPostgresChoiceListAdapter(deps.DB))))
	router.SetVotingHandler(restv1.NewVotingHandler(service.NewVotingService(adapters.NewPostgresVotingAdapter(deps.DB), newSSPCloudID)))
	router.SetCloudHandler(restv1.NewSSPCloudHandler(cloudSvc, cfg.SelfService.AsyncOperationPathPrefix))
	return cloudSvc
}

func buildClusterPort(deps ModuleDeps) ports.ClusterProvisionerPort {
	if deps.DB == nil {
		return nil
	}
	inner := adapters.NewTenantGKEClusterAdapter(adapters.NewPostgresGCPConnectionAdapter(deps.DB), deps.GCPCredentials, deps.ResilienceCfg, deps.GCPAllowedAPIBaseURLs)
	return adapters.NewPersistentClusterProvisionerAdapter(inner, adapters.NewPostgresClusterRegistryAdapter(deps.DB))
}

func buildCloudResourcePort(deps ModuleDeps) ports.CloudResourceProvisionerPort {
	if deps.DB == nil {
		return nil
	}
	return adapters.NewCloudResourceClientAdapter(cloudresource.NewCloudResourceClient(deps.ResilienceCfg, deps.K8sClient))
}

func wireProvisioningPorts(svc *service.SelfServiceProvisioningService, db *sql.DB, credentials GCPCredentialStore, allowedAPIBaseURLs []string) {
	if db == nil {
		return
	}
	svc.SetGCPConnectionPorts(adapters.NewPostgresGCPConnectionAdapter(db), credentials)
	svc.SetGCPAllowedAPIBaseURLs(allowedAPIBaseURLs)
	svc.SetLedgerPort(adapters.NewPostgresProvisioningLedgerAdapter(db))
	svc.SetReservationPort(adapters.NewPostgresProvisioningReservationAdapter(db))
	svc.SetApprovalPort(adapters.NewPostgresProvisioningApprovalAdapter(db))
	svc.SetGovernancePort(adapters.NewPostgresProvisioningGovernanceAdapter(db))
}

func buildProvisioningLifecycles(svc *service.SelfServiceProvisioningService, deps ModuleDeps) []kernel.Lifecycle {
	if deps.DB == nil {
		return nil
	}
	var redisClient *redis.Client
	if deps.RedisAddr != "" {
		redisClient = redis.NewClient(&redis.Options{Addr: deps.RedisAddr, DialTimeout: 2 * time.Second})
	}
	out := []kernel.Lifecycle{lifecycle.NewSelfServiceSweeperLifecycle(svc, redisClient, 24*time.Hour)}
	if deps.Broker != nil {
		out = append(out, messaging.NewOutboxRelay(deps.DB, deps.Broker, messaging.Outbox{
			Source: contracts.EventSourceClusters, ReadScope: queries.ClusterRelayReadScope, Select: queries.ClusterRelaySelect,
			ResetScope: queries.ClusterRelayResetScope, TenantScope: queries.ClusterRelayTenantScope, Mark: queries.ClusterRelayMark, Fail: queries.ClusterRelayFail,
		}))
	}
	return out
}

func (m *SelfServiceProvisioningModule) BridgeProvider() ProvisioningBridgeProvider {
	return &provisioningBridgeProvider{svc: m.svc}
}

func (m *SelfServiceProvisioningModule) ClusterCatalogProvider() ClusterCatalogBridgeProvider {
	return &clusterCatalogBridgeProvider{svc: m.svc}
}

type clusterCatalogBridgeProvider struct {
	svc *service.SelfServiceProvisioningService
}

func (p *clusterCatalogBridgeProvider) UnregisterCluster(ctx context.Context, clusterID string) error {
	return p.svc.UnregisterCluster(ctx, clusterID)
}

func (p *clusterCatalogBridgeProvider) GetRegisteredCluster(ctx context.Context, clusterID string) (*RegisteredClusterSummary, error) {
	rec, err := p.svc.GetCluster(ctx, clusterID)
	if err != nil || rec == nil {
		return nil, err
	}
	return &RegisteredClusterSummary{
		ClusterID: rec.Spec.ClusterID, ProjectID: rec.Spec.ProjectID, Location: rec.Spec.Location,
		Status: string(rec.Status), Version: rec.Version, CreatedAt: rec.CreatedAt, UpdatedAt: rec.UpdatedAt,
	}, nil
}

type provisioningBridgeProvider struct {
	svc *service.SelfServiceProvisioningService
}

func (p *provisioningBridgeProvider) CountTenantClusters(ctx context.Context, tenantID string) (int, error) {
	clusters, err := p.svc.ListClusters(ctx, tenantID)
	return len(clusters), err
}

func (m *SelfServiceProvisioningModule) Name() string                         { return "self-service-provisioning" }
func (m *SelfServiceProvisioningModule) EventHandlers() []kernel.EventHandler { return nil }
func (m *SelfServiceProvisioningModule) Lifecycles() []kernel.Lifecycle       { return m.lifecycles }
func (m *SelfServiceProvisioningModule) Provides() []string                   { return nil }

func (m *SelfServiceProvisioningModule) RegisterRoutes(mux *http.ServeMux) {
	if m.router != nil {
		m.router.RegisterRoutes(mux)
	}
}

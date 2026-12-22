/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SSP CLOUD DISCOVERY & INFRA POSTGRES + REST TEST SUITE (SSP-10..13)

 1. Purpose:
    - Verifies PostgreSQL RLS isolation and CRUD on cloud_resources, cloud_resource_history,
    cloud_operations, and cluster_infrastructure_links, plus all 43 SSP cloud HTTP endpoints
    via selfserviceprovisioning.BuildModule + middlewaretest.As + httptest.NewServer.
 2. Invariants:
    - Zero Fake/Mock/Stub/InMemory types; every function <= 28 total lines and <= 5 parameters.
    - Zero inline comments below package declaration.
*/

package tests

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	selfserviceprovisioning "internal-developer-platform/src/features/self-service-provisioning"
	"internal-developer-platform/src/features/self-service-provisioning/internal/contracts"
	"internal-developer-platform/src/features/self-service-provisioning/internal/infrastructure/adapters"
	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/middleware/middlewaretest"
	"internal-developer-platform/src/shared/kernel"
	"internal-developer-platform/src/shared/types"
)

func loadSSPAppConfig(t *testing.T, providerURL string) *config.AppConfig {
	t.Helper()
	cfg, err := config.LoadConfig("../../../../config/default.yaml")
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if providerURL != "" {
		cfg.AWS.STSEndpoint = providerURL
		cfg.AWS.AllowedAPIBaseURLs = []string{providerURL}
		cfg.GCP.CloudSQLAdminURL = providerURL
	}
	return cfg
}

func sspPortKind(err error) kernel.PortErrorKind {
	var pErr *kernel.PortError
	if errors.As(err, &pErr) {
		return pErr.Kind
	}
	return ""
}

func seedSSPCloudResource(t *testing.T, pool *sql.DB, r contracts.CloudResource, metaJSON string) {
	t.Helper()
	tx, err := db.BeginFeatureTx(context.Background(), pool, db.FeatureTxScope{Schema: "self_service_provisioning", Role: "svc_self_service_provisioning", TenantID: r.TenantID})
	if err != nil {
		t.Fatalf("begin seed tx: %v", err)
	}
	defer func() { _ = tx.Rollback() }()
	tags, _ := json.Marshal(r.Tags)
	rels := `[{"tenantId":"` + r.TenantID + `","relationId":"rel-1","type":"USES","direction":"OUTBOUND","relatedResourceId":"vpc-1","relatedResourceType":"VPC","relatedResourceName":"main-vpc"}]`
	tf := `{"managed":true,"projectId":"proj-1","workspaceId":"ws-1","address":"aws_instance.app"}`
	_, err = tx.ExecContext(context.Background(),
		`INSERT INTO self_service_provisioning.cloud_resources (tenant_id, id, provider, connection_id, region, resource_type, provider_resource_id, name, environment, project_id, workspace_id, status, managed_by, tags, relationships, terraform_link, metadata) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14::jsonb,$15::jsonb,$16::jsonb,$17::jsonb)`,
		r.TenantID, r.ResourceID, r.Provider, r.ConnectionID, r.Region, r.ResourceType, r.ProviderResourceID, r.Name, r.Environment, r.ProjectID, r.WorkspaceID, r.Status, r.ManagedBy, string(tags), rels, tf, metaJSON)
	if err != nil {
		t.Fatalf("insert cloud resource: %v", err)
	}
	_, err = tx.ExecContext(context.Background(),
		`INSERT INTO self_service_provisioning.cloud_resource_history (tenant_id, id, resource_id, kind, actor_id, summary) VALUES ($1,$2,$3,$4,$5,$6)`,
		r.TenantID, "hist-"+r.ResourceID, r.ResourceID, "DISCOVERED", "scanner", "initial discovery")
	if err != nil || tx.Commit() != nil {
		t.Fatalf("insert history/commit: %v", err)
	}
}

func cleanupSSPTenants(t *testing.T, pool *sql.DB, tenants ...string) {
	t.Helper()
	for _, tid := range tenants {
		tx, err := db.BeginFeatureTx(context.Background(), pool, db.FeatureTxScope{Schema: "self_service_provisioning", Role: "svc_self_service_provisioning", TenantID: tid})
		if err != nil {
			continue
		}
		_, _ = tx.ExecContext(context.Background(), `DELETE FROM self_service_provisioning.cloud_resource_history WHERE tenant_id = $1`, tid)
		_, _ = tx.ExecContext(context.Background(), `DELETE FROM self_service_provisioning.cloud_resources WHERE tenant_id = $1`, tid)
		_, _ = tx.ExecContext(context.Background(), `DELETE FROM self_service_provisioning.cloud_operations WHERE tenant_id = $1`, tid)
		_, _ = tx.ExecContext(context.Background(), `DELETE FROM self_service_provisioning.cluster_infrastructure_links WHERE tenant_id = $1`, tid)
		_ = tx.Commit()
	}
}

func newSSPProviderServer(t *testing.T) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/actions":
			_ = json.NewEncoder(w).Encode(map[string]any{"accepted": true})
		case r.URL.Path == "/metrics":
			_ = json.NewEncoder(w).Encode(map[string]any{"series": []contracts.ResourceMetricSeries{{Metric: "cpu_utilization", Unit: "percent", Points: []contracts.ResourceMetricPoint{{Timestamp: "2026-12-22T00:00:00Z", Value: 22.5}}}}})
		default:
			_ = json.NewEncoder(w).Encode(map[string]any{"items": []contracts.CloudResource{}})
		}
	}))
}

func buildSSPModuleMux(t *testing.T, pool *sql.DB, cfg *config.AppConfig) http.Handler {
	t.Helper()
	mux := http.NewServeMux()
	mod := selfserviceprovisioning.BuildModule(selfserviceprovisioning.ModuleDeps{
		DB:                    pool,
		Config:                cfg,
		IdempotencyMiddleware: middlewaretest.NewIdempotencyMiddleware(),
	})
	mod.RegisterRoutes(mux)
	return middlewaretest.As(mux)
}

func doSSPReq(h http.Handler, method, path, tenant string, body any) (*httptest.ResponseRecorder, types.ApiResponse) {
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("X-Tenant-Id", tenant)
	req.Header.Set("X-Request-Id", "req-ssp-"+uniqueSuffix())
	if method != http.MethodGet {
		req.Header.Set("Idempotency-Key", "idem-ssp-"+uniqueSuffix())
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var env types.ApiResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &env)
	return rec, env
}

func TestSSPCloud_PostgresAdapterAndRLS(t *testing.T) {
	pool := openDatabase(t)
	suf := uniqueSuffix()
	tA, tB := "ssp-ca-"+suf, "ssp-cb-"+suf
	t.Cleanup(func() { cleanupSSPTenants(t, pool, tA, tB) })
	rid := "cres_ec2_" + suf
	seedSSPCloudResource(t, pool, contracts.CloudResource{
		TenantID: tA, ResourceID: rid, Provider: "AWS", ConnectionID: "conn-aws-1", Region: "us-east-1",
		ResourceType: "EC2_INSTANCE", ProviderResourceID: "i-" + suf, Name: "web-1", Status: "RUNNING", ManagedBy: "TERRAFORM",
		Tags: []contracts.CloudTag{{Key: "env", Value: "prod"}},
	}, `{"instanceType":"t3.medium"}`)
	repo := adapters.NewPostgresCloudDiscoveryAdapter(pool)
	if _, _, _, err := repo.GetCloudResource(context.Background(), tB, rid); sspPortKind(err) != kernel.PortErrorNotFound {
		t.Fatalf("tenantB must not see tenantA resource, got %v", err)
	}
	verifySSPOpAndLinkPersistence(t, repo, sspScopeArgs{tA: tA, tB: tB, resID: rid, suf: suf})
}

type sspScopeArgs struct {
	tA        string
	tB        string
	resID     string
	clusterID string
	suf       string
}

func verifySSPOpAndLinkPersistence(t *testing.T, repo *adapters.PostgresCloudDiscoveryAdapter, a sspScopeArgs) {
	t.Helper()
	ctx := context.Background()
	op, err := repo.CreateCloudOperation(ctx, contracts.CloudOperation{
		TenantID: a.tA, OperationID: "cop_" + a.suf, Kind: "RESOURCE_REFRESH", ResourceID: a.resID, Provider: "AWS", Status: "PENDING", RequestedBy: "tester",
	})
	if err != nil || op.OperationID == "" {
		t.Fatalf("create op failed: %v", err)
	}
	if _, err = repo.GetCloudOperation(ctx, a.tB, op.OperationID); sspPortKind(err) != kernel.PortErrorNotFound {
		t.Fatalf("tenantB must not read tenantA op, got %v", err)
	}
	link, err := repo.UpsertClusterInfraLink(ctx, contracts.ClusterInfrastructureLink{
		TenantID: a.tA, ClusterID: "cls_" + a.suf, InfrastructureProjectID: "proj-1", Provider: "AWS",
		ClusterResourceID: a.resID, ClusterName: "eks-" + a.suf, ConnectionMode: "DIRECT", ConnectionStatus: "PENDING", RegisteredBy: "tester",
	}, "DIRECT")
	if err != nil || link.ClusterID == "" {
		t.Fatalf("upsert cluster infra link failed: %v", err)
	}
	if err = repo.MarkCloudResourceDeleted(ctx, a.tA, a.resID); err != nil {
		t.Fatalf("soft delete resource failed: %v", err)
	}
}

func seedAllCloudTypesForTenant(t *testing.T, pool *sql.DB, tenant, suf string) (string, string) {
	t.Helper()
	ec2ID, gcpID := "cres_ec2_"+suf, "cres_gce_"+suf
	seedSSPCloudResource(t, pool, contracts.CloudResource{
		TenantID: tenant, ResourceID: ec2ID, Provider: "AWS", ConnectionID: "conn-aws-1", Region: "us-east-1",
		ResourceType: "EC2_INSTANCE", ProviderResourceID: "i-empty-" + suf, Name: "ec2-empty", Status: "RUNNING", ManagedBy: "MANUAL",
	}, `{}`)
	seedSSPCloudResource(t, pool, contracts.CloudResource{
		TenantID: tenant, ResourceID: "cres_rds_" + suf, Provider: "AWS", ConnectionID: "conn-aws-1", Region: "us-east-1",
		ResourceType: "RDS_INSTANCE", ProviderResourceID: "db-" + suf, Name: "orders-db", Status: "AVAILABLE", ManagedBy: "TERRAFORM",
	}, `{"engine":"postgres","engineVersion":"16.1","allocatedStorageGb":100,"multiAz":true}`)
	seedSSPCloudResource(t, pool, contracts.CloudResource{
		TenantID: tenant, ResourceID: gcpID, Provider: "GCP", ConnectionID: "conn-gcp-1", Region: "us-central1",
		ResourceType: "COMPUTE_INSTANCE", ProviderResourceID: "gce-" + suf, Name: "gce-node", ProjectID: "gcp-proj-" + suf, Status: "RUNNING", ManagedBy: "TERRAFORM",
	}, `{"zone":"us-central1-a","machineType":"e2-standard-4"}`)
	return ec2ID, gcpID
}

func TestSSPCloud_ModuleHTTPResourcesOpsAndPosture(t *testing.T) {
	pool := openDatabase(t)
	suf := uniqueSuffix()
	tenant := "ssp-http-" + suf
	clusterID := "cls-posture-" + suf
	t.Cleanup(func() {
		cleanupSSPTenants(t, pool, tenant)
		_, _ = pool.Exec(`DELETE FROM self_service_provisioning.registered_clusters WHERE cluster_id = $1`, clusterID)
		_, _ = pool.Exec(`DELETE FROM self_service_provisioning.outbox WHERE aggregate_id = $1`, clusterID)
	})
	ec2ID, _ := seedAllCloudTypesForTenant(t, pool, tenant, suf)
	savePostureCluster(t, pool, tenant, clusterID)
	srv := newSSPProviderServer(t)
	defer srv.Close()
	h := buildSSPModuleMux(t, pool, loadSSPAppConfig(t, srv.URL))
	verifyCloudResourceEndpoints(t, h, tenant, ec2ID)
	verifyPostureAndClusterInfra(t, h, sspScopeArgs{tA: tenant, clusterID: clusterID, resID: ec2ID, suf: suf})
}

func savePostureCluster(t *testing.T, pool *sql.DB, tenant, clusterID string) {
	t.Helper()
	now := time.Now().UTC()
	rec := contracts.ClusterRecord{Spec: createTestClusterSpec(clusterID), Status: "READY", Version: 1, CreatedAt: now, UpdatedAt: now}
	rec.Spec.ProjectID = tenant
	ctx := db.WithScope(context.Background(), db.Scope{TenantID: tenant})
	if err := adapters.NewPostgresClusterRegistryAdapter(pool).SaveCluster(ctx, rec); err != nil {
		t.Fatalf("save posture cluster: %v", err)
	}
}

func verifyCloudResourceEndpoints(t *testing.T, h http.Handler, tenant, resID string) {
	t.Helper()
	paths := []string{
		"/api/v1/cloud-resources",
		"/api/v1/cloud-resources/" + resID,
		"/api/v1/cloud-resources/" + resID + "/relationships",
		"/api/v1/cloud-resources/" + resID + "/history",
		"/api/v1/cloud-resources/" + resID + "/tags",
		"/api/v1/cloud-resources/" + resID + "/metrics?window=PT1H",
		"/api/v1/cloud-resources/" + resID + "/terraform",
	}
	for _, p := range paths {
		if r, _ := doSSPReq(h, http.MethodGet, p, tenant, nil); r.Code != http.StatusOK {
			t.Fatalf("GET %s returned %d: %s", p, r.Code, r.Body.String())
		}
	}
	rec, env := doSSPReq(h, http.MethodPost, "/api/v1/cloud-resources/"+resID+"/refresh", tenant, nil)
	if rec.Code != http.StatusAccepted || !env.Success {
		t.Fatalf("refresh failed: %d %s", rec.Code, rec.Body.String())
	}
	raw, _ := json.Marshal(env.Data)
	var op contracts.CloudOperation
	_ = json.Unmarshal(raw, &op)
	if r, _ := doSSPReq(h, http.MethodGet, "/api/v1/cloud-operations/"+op.OperationID, tenant, nil); r.Code != http.StatusOK {
		t.Fatalf("get operation failed: %d", r.Code)
	}
}

func verifyPostureAndClusterInfra(t *testing.T, h http.Handler, a sspScopeArgs) {
	t.Helper()
	if r, _ := doSSPReq(h, http.MethodGet, "/api/v1/clusters/posture?clusterId="+a.clusterID, a.tA, nil); r.Code != http.StatusOK {
		t.Fatalf("GET posture failed: %d %s", r.Code, r.Body.String())
	}
	if r, _ := doSSPReq(h, http.MethodPost, "/api/v1/clusters/posture?clusterId="+a.clusterID, a.tA, nil); r.Code != http.StatusOK {
		t.Fatalf("POST posture failed: %d %s", r.Code, r.Body.String())
	}
	regReq := contracts.RegisterClusterFromInfrastructureRequest{
		InfrastructureProjectID: "proj-" + a.suf, Provider: "AWS", ClusterResourceID: a.resID,
		ClusterName: "eks-" + a.suf, ConnectionMode: "DIRECT",
	}
	rec, env := doSSPReq(h, http.MethodPost, "/api/v1/clusters/register-from-infrastructure", a.tA, regReq)
	if rec.Code != http.StatusCreated || !env.Success {
		t.Fatalf("register-from-infrastructure failed: %d %s", rec.Code, rec.Body.String())
	}
	raw, _ := json.Marshal(env.Data)
	var link contracts.ClusterInfrastructureLink
	_ = json.Unmarshal(raw, &link)
	for _, p := range []string{"/api/v1/clusters/" + link.ClusterID + "/infrastructure", "/api/v1/clusters/" + link.ClusterID + "/connection-status"} {
		if r, _ := doSSPReq(h, http.MethodGet, p, a.tA, nil); r.Code != http.StatusOK {
			t.Fatalf("GET %s failed: %d", p, r.Code)
		}
	}
	if r, _ := doSSPReq(h, http.MethodPost, "/api/v1/clusters/"+link.ClusterID+"/reconnect", a.tA, nil); r.Code != http.StatusAccepted {
		t.Fatalf("reconnect failed: %d", r.Code)
	}
}

func TestSSPCloud_AWSAndGCPInventoryAndNoFallback(t *testing.T) {
	pool := openDatabase(t)
	suf := uniqueSuffix()
	tenant := "ssp-inv-" + suf
	t.Cleanup(func() { cleanupSSPTenants(t, pool, tenant) })
	_, _ = seedAllCloudTypesForTenant(t, pool, tenant, suf)
	srv := newSSPProviderServer(t)
	defer srv.Close()
	h := buildSSPModuleMux(t, pool, loadSSPAppConfig(t, srv.URL))
	assertAWSInventoryEndpoints(t, h, tenant, suf)
	assertGCPInventoryEndpoints(t, h, tenant, suf)
	if r, _ := doSSPReq(h, http.MethodDelete, "/api/v1/cloud-resources/cres_ec2_"+suf, tenant, nil); r.Code != http.StatusNoContent {
		t.Fatalf("delete cloud resource failed: %d", r.Code)
	}
}

func assertAWSInventoryEndpoints(t *testing.T, h http.Handler, tenant, suf string) {
	t.Helper()
	awsPaths := []string{
		"/api/v1/cloud/aws/accounts", "/api/v1/cloud/aws/regions", "/api/v1/cloud/aws/ec2/instances",
		"/api/v1/cloud/aws/ec2/instances/i-empty-" + suf, "/api/v1/cloud/aws/ecs/clusters",
		"/api/v1/cloud/aws/ecs/clusters/main/services", "/api/v1/cloud/aws/eks/clusters",
		"/api/v1/cloud/aws/rds/instances", "/api/v1/cloud/aws/s3/buckets", "/api/v1/cloud/aws/ecr/repositories",
		"/api/v1/cloud/aws/vpcs", "/api/v1/cloud/aws/load-balancers",
	}
	for _, p := range awsPaths {
		if r, _ := doSSPReq(h, http.MethodGet, p, tenant, nil); r.Code != http.StatusOK {
			t.Fatalf("GET %s failed: %d %s", p, r.Code, r.Body.String())
		}
	}
	assertAWSEC2EmptyMetaAndPower(t, h, tenant, suf)
}

func assertAWSEC2EmptyMetaAndPower(t *testing.T, h http.Handler, tenant, suf string) {
	t.Helper()
	_, env := doSSPReq(h, http.MethodGet, "/api/v1/cloud/aws/ec2/instances/i-empty-"+suf, tenant, nil)
	raw, _ := json.Marshal(env.Data)
	var ec2 contracts.AwsEc2Instance
	_ = json.Unmarshal(raw, &ec2)
	if ec2.InstanceType != "" || ec2.VpcID != "" {
		t.Fatalf("empty metadata must yield empty EC2 fields, got %+v", ec2)
	}
	for _, act := range []string{"start", "stop"} {
		r, _ := doSSPReq(h, http.MethodPost, "/api/v1/cloud/aws/ec2/instances/i-empty-"+suf+"/"+act, tenant, contracts.AwsInstanceActionRequest{ConnectionID: "conn-aws-1", Region: "us-east-1"})
		if r.Code != http.StatusAccepted {
			t.Fatalf("AWS %s failed: %d %s", act, r.Code, r.Body.String())
		}
	}
}

func assertGCPInventoryEndpoints(t *testing.T, h http.Handler, tenant, suf string) {
	t.Helper()
	gcpPaths := []string{
		"/api/v1/cloud/gcp/projects", "/api/v1/cloud/gcp/regions", "/api/v1/cloud/gcp/compute/instances",
		"/api/v1/cloud/gcp/compute/instances/gce-" + suf, "/api/v1/cloud/gcp/gke/clusters",
		"/api/v1/cloud/gcp/cloud-run/services", "/api/v1/cloud/gcp/cloud-sql/instances",
		"/api/v1/cloud/gcp/storage/buckets", "/api/v1/cloud/gcp/artifact-registry/repositories",
		"/api/v1/cloud/gcp/networks", "/api/v1/cloud/gcp/load-balancers",
	}
	for _, p := range gcpPaths {
		if r, _ := doSSPReq(h, http.MethodGet, p, tenant, nil); r.Code != http.StatusOK {
			t.Fatalf("GET %s failed: %d %s", p, r.Code, r.Body.String())
		}
	}
	for _, act := range []string{"start", "stop"} {
		r, _ := doSSPReq(h, http.MethodPost, "/api/v1/cloud/gcp/compute/instances/gce-"+suf+"/"+act, tenant, contracts.GcpInstanceActionRequest{ConnectionID: "conn-gcp-1", Zone: "us-central1-a"})
		if r.Code != http.StatusAccepted {
			t.Fatalf("GCP %s failed: %d %s", act, r.Code, r.Body.String())
		}
	}
}

/*
ALGORITHM & ARCHITECTURE BLUEPRINT: TERRAFORM PROGRAM POSTGRES INTEGRATION TESTS (V.3 role 14)

 1. Role:
    - Real PostgreSQL + real HTTP handler/service/router integration suite covering all 65 Terraform program
    operations, dual-mode workspaces (catalog template + user-uploaded repository), If-Match CAS,
    limit > max pagination validation (400), and PostgreSQL FORCE RLS cross-tenant isolation.
 2. Invariants:
    - Zero mocks/fakes/stubs/in-memory stores (NO-FAKES); uses real DATABASE_URL, real BuildModule,
    real middlewaretest.NewIdempotencyMiddleware, and real httptest cloud validation endpoint.
    - Every function <= 28 total lines, <= 5 parameters (LEN-30, PARAM-5); zero comments below package line (CMT-0).
*/

package tests

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	_ "github.com/lib/pq"

	infrastructureascode "internal-developer-platform/src/features/infrastructure-as-code"
	"internal-developer-platform/src/features/infrastructure-as-code/internal/contracts"
	"internal-developer-platform/src/features/infrastructure-as-code/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/infrastructure-as-code/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/middleware/middlewaretest"
)

var tfpSeq atomic.Int64

type tfpReq struct {
	Tenant  string
	Method  string
	Path    string
	Body    string
	IfMatch string
	IdemKey string
}

type tfpResp struct {
	Code int
	ETag string
	Body []byte
}

type tfpScopeIDs struct {
	TenantA string
	TenantB string
	ConnID  string
	TplID   string
	ProjID  string
	EnvID   string
	WsTplID string
	Suffix  string
}

func tfpOpenDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if dsn == "" {
		dsn = strings.TrimSpace(os.Getenv("TEST_DATABASE_URL"))
	}
	if dsn == "" {
		t.Skip("DATABASE_URL not set")
	}
	pool, err := sql.Open("postgres", dsn)
	if err == nil {
		err = pool.Ping()
	}
	if err != nil {
		t.Skipf("postgres unreachable: %v", err)
	}
	t.Cleanup(func() { _ = pool.Close() })
	return pool
}

func tfpBuildServer(t *testing.T) (*sql.DB, http.Handler, string) {
	t.Helper()
	pool := tfpOpenDB(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"verified":true}`))
	}))
	t.Cleanup(srv.Close)
	cfg := tfpTestConfig(srv.URL)
	mod := infrastructureascode.BuildModule(infrastructureascode.ModuleDeps{
		DB: pool, Config: cfg, IdempotencyMiddleware: middlewaretest.NewIdempotencyMiddleware(),
	})
	mux := http.NewServeMux()
	mod.RegisterRoutes(mux)
	sfx := fmt.Sprintf("%d", time.Now().UnixNano())
	return pool, middlewaretest.As(mux, "tfp-a-"+sfx), sfx
}

func tfpTestConfig(verifyURL string) *config.AppConfig {
	cfg := &config.AppConfig{}
	cfg.API = config.DefaultAPIConfig()
	cfg.AWS.STSEndpoint = verifyURL
	cfg.AWS.RequestTimeoutSecond = 5
	cfg.EnvironmentManagement.ResourceManagerBaseURL = verifyURL
	cfg.IaC.TerraformVersion = "1.9.0"
	cfg.IaC.Plan.MaxAgeSeconds = 14400
	cfg.IaC.Drift.IntervalSeconds = 21600
	cfg.IaC.Regions = map[string][]string{"gcp": {"us-central1"}, "aws": {"us-east-1"}}
	return cfg
}

func tfpDo(t *testing.T, h http.Handler, req tfpReq) tfpResp {
	t.Helper()
	var bodyReader *bytes.Reader
	if req.Body != "" {
		bodyReader = bytes.NewReader([]byte(req.Body))
	} else {
		bodyReader = bytes.NewReader(nil)
	}
	httpReq := httptest.NewRequest(req.Method, req.Path, bodyReader)
	httpReq.Header.Set("Accept", "application/json")
	httpReq.Header.Set("X-Tenant-Id", req.Tenant)
	if req.Body != "" {
		httpReq.Header.Set("Content-Type", "application/json")
	}
	if req.IfMatch != "" {
		httpReq.Header.Set("If-Match", req.IfMatch)
	}
	tfpSetIdemHeader(httpReq, req)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httpReq)
	return tfpResp{Code: rec.Code, ETag: rec.Header().Get("ETag"), Body: rec.Body.Bytes()}
}

func tfpSetIdemHeader(r *http.Request, req tfpReq) {
	if req.Method == http.MethodGet || req.Method == http.MethodHead || req.IdemKey == "-" {
		return
	}
	key := req.IdemKey
	if key == "" {
		key = fmt.Sprintf("tfp-idem-%d", tfpSeq.Add(1))
	}
	r.Header.Set("Idempotency-Key", key)
}

func tfpRequireCode(t *testing.T, resp tfpResp, want int, label string) {
	t.Helper()
	if resp.Code != want {
		t.Fatalf("%s: status=%d want=%d body=%s", label, resp.Code, want, string(resp.Body))
	}
}

func tfpDecodeData(t *testing.T, resp tfpResp, dst any) {
	t.Helper()
	var env struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(resp.Body, &env); err != nil {
		t.Fatalf("decode envelope: %v body=%s", err, string(resp.Body))
	}
	if err := json.Unmarshal(env.Data, dst); err != nil {
		t.Fatalf("decode data: %v data=%s", err, string(env.Data))
	}
}

func tfpSeedModule(t *testing.T, pool *sql.DB, tenantID, modID string) {
	t.Helper()
	ctx := context.Background()
	tx, err := db.BeginFeatureTx(ctx, pool, db.FeatureTxScope{Schema: "infrastructure_as_code", Role: "svc_infrastructure_as_code", TenantID: tenantID})
	if err != nil {
		t.Fatalf("seed module tx: %v", err)
	}
	defer func() { _ = tx.Rollback() }()
	_, err = tx.ExecContext(ctx, `INSERT INTO infrastructure_as_code.terraform_modules (tenant_id, id, name, provider, kind, source, description, status, latest_version) VALUES ($1,$2,$3,'AWS','AWS_EKS','registry.terraform.io/idp/eks/aws','EKS module','PUBLISHED','1.0.0')`, tenantID, modID, "eks-base")
	if err != nil {
		t.Fatalf("insert module: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit module: %v", err)
	}
}

func tfpAssertVarPlainNull(t *testing.T, pool *sql.DB, tenantID, wsID, key string) {
	t.Helper()
	ctx := context.Background()
	tx, err := db.BeginFeatureTx(ctx, pool, db.FeatureTxScope{Schema: "infrastructure_as_code", Role: "svc_infrastructure_as_code", TenantID: tenantID})
	if err != nil {
		t.Fatalf("var check tx: %v", err)
	}
	defer func() { _ = tx.Rollback() }()
	var isNull bool
	err = tx.QueryRowContext(ctx, `SELECT plain_value IS NULL FROM infrastructure_as_code.workspace_variables WHERE tenant_id=$1 AND workspace_id=$2 AND var_key=$3`, tenantID, wsID, key).Scan(&isNull)
	if err != nil || !isNull {
		t.Fatalf("sensitive plain_value must be NULL: err=%v isNull=%v", err, isNull)
	}
}

func tfpTestRegionsAndConnections(t *testing.T, h http.Handler, tenantA, tenantB, sfx string) string {
	reg := tfpDo(t, h, tfpReq{Tenant: tenantA, Method: http.MethodGet, Path: "/api/v1/iac/regions?cloud=gcp"})
	tfpRequireCode(t, reg, http.StatusOK, "list regions")
	awsBody := `{"name":"aws-` + sfx + `","provider":"AWS","authType":"ASSUME_ROLE","accountId":"123456789012","roleArn":"arn:aws:iam::123456789012:role/tf-exec","externalIdReference":"vault://iac/aws/ext","defaultRegion":"us-east-1","allowedRegions":["us-east-1","us-west-2"]}`
	cAWS := tfpDo(t, h, tfpReq{Tenant: tenantA, Method: http.MethodPost, Path: "/api/v1/cloud-connections", Body: awsBody})
	tfpRequireCode(t, cAWS, http.StatusCreated, "create aws conn")
	var awsConn contracts.CloudConnection
	tfpDecodeData(t, cAWS, &awsConn)
	tfpTestGCPConnDisconnect(t, h, tenantA, sfx)
	tfpRequireCode(t, tfpDo(t, h, tfpReq{Tenant: tenantA, Method: http.MethodGet, Path: "/api/v1/cloud-connections?limit=201"}), http.StatusBadRequest, "list conns limit>max")
	tfpRequireCode(t, tfpDo(t, h, tfpReq{Tenant: tenantB, Method: http.MethodGet, Path: "/api/v1/cloud-connections/" + awsConn.ConnectionID}), http.StatusNotFound, "conn cross-tenant")
	tfpRequireCode(t, tfpDo(t, h, tfpReq{Tenant: tenantA, Method: http.MethodPatch, Path: "/api/v1/cloud-connections/" + awsConn.ConnectionID, Body: `{"name":"aws-upd"}`}), http.StatusPreconditionRequired, "patch conn missing if-match")
	tfpRequireCode(t, tfpDo(t, h, tfpReq{Tenant: tenantA, Method: http.MethodPatch, Path: "/api/v1/cloud-connections/" + awsConn.ConnectionID, Body: `{"name":"aws-upd"}`, IfMatch: `"99"`}), http.StatusPreconditionFailed, "patch conn bad if-match")
	tfpRequireCode(t, tfpDo(t, h, tfpReq{Tenant: tenantA, Method: http.MethodPatch, Path: "/api/v1/cloud-connections/" + awsConn.ConnectionID, Body: `{"name":"aws-upd"}`, IfMatch: cAWS.ETag}), http.StatusOK, "patch conn ok")
	tfpTestConnValidateAndSub(t, h, tenantA, awsConn.ConnectionID)
	return awsConn.ConnectionID
}

func tfpTestGCPConnDisconnect(t *testing.T, h http.Handler, tenantA, sfx string) {
	gcpBody := `{"name":"gcp-` + sfx + `","provider":"GCP","authType":"WORKLOAD_IDENTITY_FEDERATION","projectId":"acme-prod-12345","serviceAccount":"tf@acme-prod-12345.iam.gserviceaccount.com","credentialReference":"vault://iac/gcp/wif","defaultRegion":"us-central1","allowedRegions":["us-central1"]}`
	cGCP := tfpDo(t, h, tfpReq{Tenant: tenantA, Method: http.MethodPost, Path: "/api/v1/cloud-connections", Body: gcpBody})
	tfpRequireCode(t, cGCP, http.StatusCreated, "create gcp conn")
	var gcpConn contracts.CloudConnection
	tfpDecodeData(t, cGCP, &gcpConn)
	tfpRequireCode(t, tfpDo(t, h, tfpReq{Tenant: tenantA, Method: http.MethodDelete, Path: "/api/v1/cloud-connections/" + gcpConn.ConnectionID, IfMatch: `"99"`}), http.StatusPreconditionFailed, "disconnect bad if-match")
	del := tfpDo(t, h, tfpReq{Tenant: tenantA, Method: http.MethodDelete, Path: "/api/v1/cloud-connections/" + gcpConn.ConnectionID, IfMatch: cGCP.ETag})
	tfpRequireCode(t, del, http.StatusOK, "disconnect gcp conn")
}

func tfpTestConnValidateAndSub(t *testing.T, h http.Handler, tenantA, connID string) {
	val := tfpDo(t, h, tfpReq{Tenant: tenantA, Method: http.MethodPost, Path: "/api/v1/cloud-connections/" + connID + "/validate"})
	tfpRequireCode(t, val, http.StatusOK, "validate conn")
	var conn contracts.CloudConnection
	tfpDecodeData(t, val, &conn)
	if conn.Status != "CONNECTED" || conn.Identity == nil || !conn.Identity.Verified {
		t.Fatalf("expected CONNECTED verified conn, got %+v", conn)
	}
	for _, sub := range []string{"/identity", "/regions", "/quotas", "/services"} {
		tfpRequireCode(t, tfpDo(t, h, tfpReq{Tenant: tenantA, Method: http.MethodGet, Path: "/api/v1/cloud-connections/" + connID + sub}), http.StatusOK, "conn "+sub)
	}
	tfpRequireCode(t, tfpDo(t, h, tfpReq{Tenant: tenantA, Method: http.MethodGet, Path: "/api/v1/cloud-connections"}), http.StatusOK, "list conns")
}

func tfpTestModulesAndTemplates(t *testing.T, h http.Handler, pool *sql.DB, ids tfpScopeIDs) string {
	modID := "mod_" + ids.Suffix
	tfpSeedModule(t, pool, ids.TenantA, modID)
	tfpRequireCode(t, tfpDo(t, h, tfpReq{Tenant: ids.TenantA, Method: http.MethodGet, Path: "/api/v1/terraform-modules?provider=AWS"}), http.StatusOK, "list modules")
	tfpRequireCode(t, tfpDo(t, h, tfpReq{Tenant: ids.TenantA, Method: http.MethodGet, Path: "/api/v1/terraform-modules?limit=201"}), http.StatusBadRequest, "list modules limit>max")
	tfpRequireCode(t, tfpDo(t, h, tfpReq{Tenant: ids.TenantA, Method: http.MethodGet, Path: "/api/v1/terraform-modules/" + modID}), http.StatusOK, "get module")
	tfpRequireCode(t, tfpDo(t, h, tfpReq{Tenant: ids.TenantB, Method: http.MethodGet, Path: "/api/v1/terraform-modules/" + modID}), http.StatusNotFound, "get module cross-tenant")
	tfpRequireCode(t, tfpDo(t, h, tfpReq{Tenant: ids.TenantA, Method: http.MethodGet, Path: "/api/v1/terraform-modules/" + modID + "/versions"}), http.StatusOK, "module versions")
	tplBody := `{"name":"eks-tpl-` + ids.Suffix + `","displayName":"EKS Template","description":"Standard EKS","provider":"AWS","kind":"AWS_EKS","moduleId":"` + modID + `","moduleVersion":"1.0.0","labels":["eks"]}`
	cTpl := tfpDo(t, h, tfpReq{Tenant: ids.TenantA, Method: http.MethodPost, Path: "/api/v1/infrastructure-templates", Body: tplBody})
	tfpRequireCode(t, cTpl, http.StatusCreated, "create template")
	var tpl contracts.InfrastructureTemplate
	tfpDecodeData(t, cTpl, &tpl)
	tfpTestTemplateOps(t, h, ids, tpl.TemplateID, cTpl.ETag)
	return tpl.TemplateID
}

func tfpTestTemplateOps(t *testing.T, h http.Handler, ids tfpScopeIDs, tplID, etag string) {
	tfpRequireCode(t, tfpDo(t, h, tfpReq{Tenant: ids.TenantA, Method: http.MethodGet, Path: "/api/v1/infrastructure-templates"}), http.StatusOK, "list templates")
	tfpRequireCode(t, tfpDo(t, h, tfpReq{Tenant: ids.TenantA, Method: http.MethodGet, Path: "/api/v1/infrastructure-templates?limit=201"}), http.StatusBadRequest, "list templates limit>max")
	tfpRequireCode(t, tfpDo(t, h, tfpReq{Tenant: ids.TenantA, Method: http.MethodGet, Path: "/api/v1/infrastructure-templates/" + tplID}), http.StatusOK, "get template")
	tfpRequireCode(t, tfpDo(t, h, tfpReq{Tenant: ids.TenantB, Method: http.MethodGet, Path: "/api/v1/infrastructure-templates/" + tplID}), http.StatusNotFound, "get template cross-tenant")
	tfpRequireCode(t, tfpDo(t, h, tfpReq{Tenant: ids.TenantA, Method: http.MethodPatch, Path: "/api/v1/infrastructure-templates/" + tplID, Body: `{"displayName":"EKS V2"}`}), http.StatusPreconditionRequired, "patch tpl missing if-match")
	tfpRequireCode(t, tfpDo(t, h, tfpReq{Tenant: ids.TenantA, Method: http.MethodPatch, Path: "/api/v1/infrastructure-templates/" + tplID, Body: `{"displayName":"EKS V2"}`, IfMatch: etag}), http.StatusOK, "patch tpl ok")
	tfpRequireCode(t, tfpDo(t, h, tfpReq{Tenant: ids.TenantA, Method: http.MethodGet, Path: "/api/v1/infrastructure-templates/" + tplID + "/versions"}), http.StatusOK, "tpl versions")
	tfpRequireCode(t, tfpDo(t, h, tfpReq{Tenant: ids.TenantA, Method: http.MethodGet, Path: "/api/v1/infrastructure-templates/" + tplID + "/schema?version=1.0.0"}), http.StatusOK, "tpl schema")
	tfpRequireCode(t, tfpDo(t, h, tfpReq{Tenant: ids.TenantA, Method: http.MethodGet, Path: "/api/v1/infrastructure-templates/" + tplID + "/schema?version=9.9.9"}), http.StatusNotFound, "tpl schema missing ver")
	tfpRequireCode(t, tfpDo(t, h, tfpReq{Tenant: ids.TenantA, Method: http.MethodPost, Path: "/api/v1/infrastructure-templates/" + tplID + "/validate", Body: `{"version":"1.0.0","variables":{"cluster":"main"}}`}), http.StatusOK, "tpl validate")
}

func tfpTestProjectsAndEnvs(t *testing.T, h http.Handler, ids tfpScopeIDs) (string, string) {
	p1 := tfpDo(t, h, tfpReq{Tenant: ids.TenantA, Method: http.MethodPost, Path: "/api/v1/infrastructure-projects", Body: `{"name":"Payments","slug":"pay-` + ids.Suffix + `","ownerTeam":"payments-team","labels":["tier1"]}`})
	tfpRequireCode(t, p1, http.StatusCreated, "create proj1")
	var proj1 contracts.InfrastructureProject
	tfpDecodeData(t, p1, &proj1)
	p2 := tfpDo(t, h, tfpReq{Tenant: ids.TenantA, Method: http.MethodPost, Path: "/api/v1/infrastructure-projects", Body: `{"name":"Disposable","slug":"disp-` + ids.Suffix + `","ownerTeam":"payments-team"}`})
	tfpRequireCode(t, p2, http.StatusCreated, "create proj2")
	var proj2 contracts.InfrastructureProject
	tfpDecodeData(t, p2, &proj2)
	tfpTestProjectOps(t, h, ids, proj1.ProjectID, p1.ETag)
	tfpRequireCode(t, tfpDo(t, h, tfpReq{Tenant: ids.TenantA, Method: http.MethodDelete, Path: "/api/v1/infrastructure-projects/" + proj2.ProjectID, IfMatch: p2.ETag}), http.StatusOK, "archive proj2")
	envRes := tfpDo(t, h, tfpReq{Tenant: ids.TenantA, Method: http.MethodPost, Path: "/api/v1/infrastructure-projects/" + proj1.ProjectID + "/environments", Body: `{"name":"staging","tier":"STAGING","connectionId":"` + ids.ConnID + `","defaultRegion":"us-east-1","approvalsRequired":false}`})
	tfpRequireCode(t, envRes, http.StatusCreated, "create env")
	var env contracts.InfrastructureEnvironment
	tfpDecodeData(t, envRes, &env)
	tfpRequireCode(t, tfpDo(t, h, tfpReq{Tenant: ids.TenantA, Method: http.MethodGet, Path: "/api/v1/infrastructure-projects/" + proj1.ProjectID + "/environments?limit=201"}), http.StatusBadRequest, "list envs limit>max")
	return proj1.ProjectID, env.EnvironmentID
}

func tfpTestProjectOps(t *testing.T, h http.Handler, ids tfpScopeIDs, projID, etag string) {
	tfpRequireCode(t, tfpDo(t, h, tfpReq{Tenant: ids.TenantA, Method: http.MethodGet, Path: "/api/v1/infrastructure-projects?status=ACTIVE"}), http.StatusOK, "list projects")
	tfpRequireCode(t, tfpDo(t, h, tfpReq{Tenant: ids.TenantA, Method: http.MethodGet, Path: "/api/v1/infrastructure-projects?limit=201"}), http.StatusBadRequest, "list projects limit>max")
	tfpRequireCode(t, tfpDo(t, h, tfpReq{Tenant: ids.TenantA, Method: http.MethodGet, Path: "/api/v1/infrastructure-projects/" + projID}), http.StatusOK, "get project")
	tfpRequireCode(t, tfpDo(t, h, tfpReq{Tenant: ids.TenantB, Method: http.MethodGet, Path: "/api/v1/infrastructure-projects/" + projID}), http.StatusNotFound, "get project cross-tenant")
	tfpRequireCode(t, tfpDo(t, h, tfpReq{Tenant: ids.TenantA, Method: http.MethodPatch, Path: "/api/v1/infrastructure-projects/" + projID, Body: `{"description":"Updated"}`}), http.StatusPreconditionRequired, "patch proj missing if-match")
	tfpRequireCode(t, tfpDo(t, h, tfpReq{Tenant: ids.TenantA, Method: http.MethodPatch, Path: "/api/v1/infrastructure-projects/" + projID, Body: `{"description":"Updated"}`, IfMatch: etag}), http.StatusOK, "patch proj ok")
	for _, sub := range []string{"/environments", "/resources", "/outputs", "/history"} {
		tfpRequireCode(t, tfpDo(t, h, tfpReq{Tenant: ids.TenantA, Method: http.MethodGet, Path: "/api/v1/infrastructure-projects/" + projID + sub}), http.StatusOK, "proj "+sub)
	}
}

func tfpTestDualModeWorkspaces(t *testing.T, h http.Handler, pool *sql.DB, ids tfpScopeIDs) (string, string) {
	badBody := `{"projectId":"` + ids.ProjID + `","environmentId":"` + ids.EnvID + `","name":"ws-bad-` + ids.Suffix + `","region":"us-east-1"}`
	tfpRequireCode(t, tfpDo(t, h, tfpReq{Tenant: ids.TenantA, Method: http.MethodPost, Path: "/api/v1/terraform/workspaces", Body: badBody}), http.StatusBadRequest, "ws missing source")
	tplBody := `{"projectId":"` + ids.ProjID + `","environmentId":"` + ids.EnvID + `","name":"ws-tpl-` + ids.Suffix + `","templateId":"` + ids.TplID + `","templateVersion":"1.0.0","region":"us-east-1","labels":["catalog"]}`
	rTpl := tfpDo(t, h, tfpReq{Tenant: ids.TenantA, Method: http.MethodPost, Path: "/api/v1/terraform/workspaces", Body: tplBody})
	tfpRequireCode(t, rTpl, http.StatusCreated, "create catalog workspace")
	var wsTpl contracts.TerraformWorkspace
	tfpDecodeData(t, rTpl, &wsTpl)
	repoBody := `{"projectId":"` + ids.ProjID + `","environmentId":"` + ids.EnvID + `","name":"ws-repo-` + ids.Suffix + `","repositoryId":"repo_tf_uploads","ref":"refs/heads/main","workingDir":"infra/staging","region":"us-east-1","driftDetection":{"enabled":true,"intervalHours":12}}`
	rRepo := tfpDo(t, h, tfpReq{Tenant: ids.TenantA, Method: http.MethodPost, Path: "/api/v1/terraform/workspaces", Body: repoBody})
	tfpRequireCode(t, rRepo, http.StatusCreated, "create repo workspace")
	var wsRepo contracts.TerraformWorkspace
	tfpDecodeData(t, rRepo, &wsRepo)
	if wsTpl.TemplateID != ids.TplID || wsRepo.RepositoryID != "repo_tf_uploads" || wsRepo.WorkingDir != "infra/staging" {
		t.Fatalf("dual mode fields mismatch: tpl=%+v repo=%+v", wsTpl, wsRepo)
	}
	ids.WsTplID = wsTpl.WorkspaceID
	tfpTestWorkspaceOps(t, h, ids, wsRepo.WorkspaceID, rRepo.ETag)
	tfpTestWorkspaceVarsAndActions(t, h, pool, ids.TenantA, wsTpl.WorkspaceID)
	return wsTpl.WorkspaceID, wsRepo.WorkspaceID
}

func tfpTestWorkspaceOps(t *testing.T, h http.Handler, ids tfpScopeIDs, wsRepoID, repoETag string) {
	tfpRequireCode(t, tfpDo(t, h, tfpReq{Tenant: ids.TenantA, Method: http.MethodGet, Path: "/api/v1/terraform/workspaces?projectId=" + ids.ProjID + "&environmentId=" + ids.EnvID}), http.StatusOK, "list workspaces")
	tfpRequireCode(t, tfpDo(t, h, tfpReq{Tenant: ids.TenantA, Method: http.MethodGet, Path: "/api/v1/terraform/workspaces?limit=201"}), http.StatusBadRequest, "list ws limit>max")
	tfpRequireCode(t, tfpDo(t, h, tfpReq{Tenant: ids.TenantA, Method: http.MethodGet, Path: "/api/v1/terraform/workspaces/" + ids.WsTplID}), http.StatusOK, "get ws")
	tfpRequireCode(t, tfpDo(t, h, tfpReq{Tenant: ids.TenantB, Method: http.MethodGet, Path: "/api/v1/terraform/workspaces/" + ids.WsTplID}), http.StatusNotFound, "get ws cross-tenant")
	tfpRequireCode(t, tfpDo(t, h, tfpReq{Tenant: ids.TenantA, Method: http.MethodPatch, Path: "/api/v1/terraform/workspaces/" + wsRepoID, Body: `{"ref":"refs/heads/release"}`}), http.StatusPreconditionRequired, "patch ws missing if-match")
	tfpRequireCode(t, tfpDo(t, h, tfpReq{Tenant: ids.TenantA, Method: http.MethodPatch, Path: "/api/v1/terraform/workspaces/" + wsRepoID, Body: `{"ref":"refs/heads/release"}`, IfMatch: repoETag}), http.StatusOK, "patch ws ok")
}

func tfpTestWorkspaceVarsAndActions(t *testing.T, h http.Handler, pool *sql.DB, tenantA, wsID string) {
	varBody := `{"variables":[{"key":"env_name","valueType":"STRING","sensitive":false,"value":"staging"},{"key":"db_pass","valueType":"STRING","sensitive":true,"secretRef":"vault://iac/db/pw","value":"must_strip"}]}`
	putVars := tfpDo(t, h, tfpReq{Tenant: tenantA, Method: http.MethodPut, Path: "/api/v1/terraform/workspaces/" + wsID + "/variables", Body: varBody})
	tfpRequireCode(t, putVars, http.StatusOK, "put ws vars")
	if strings.Contains(string(putVars.Body), "must_strip") {
		t.Fatalf("sensitive variable leaked value: %s", string(putVars.Body))
	}
	tfpAssertVarPlainNull(t, pool, tenantA, wsID, "db_pass")
	tfpRequireCode(t, tfpDo(t, h, tfpReq{Tenant: tenantA, Method: http.MethodGet, Path: "/api/v1/terraform/workspaces/" + wsID + "/variables"}), http.StatusOK, "get ws vars")
	tfpRequireCode(t, tfpDo(t, h, tfpReq{Tenant: tenantA, Method: http.MethodDelete, Path: "/api/v1/terraform/workspaces/" + wsID + "/variables/env_name"}), http.StatusNoContent, "del ws var")
	tfpRequireCode(t, tfpDo(t, h, tfpReq{Tenant: tenantA, Method: http.MethodGet, Path: "/api/v1/terraform/workspaces/" + wsID + "/state"}), http.StatusOK, "get ws state")
	tfpRequireCode(t, tfpDo(t, h, tfpReq{Tenant: tenantA, Method: http.MethodGet, Path: "/api/v1/terraform/workspaces/" + wsID + "/state/versions"}), http.StatusOK, "list ws state versions")
	for _, act := range []string{"/init", "/validate", "/refresh", "/drift-detection"} {
		tfpRequireCode(t, tfpDo(t, h, tfpReq{Tenant: tenantA, Method: http.MethodPost, Path: "/api/v1/terraform/workspaces/" + wsID + act}), http.StatusAccepted, "ws action "+act)
	}
}

func tfpTestPlansAndRuns(t *testing.T, h http.Handler, ids tfpScopeIDs, wsRepoID string) {
	p1Res := tfpDo(t, h, tfpReq{Tenant: ids.TenantA, Method: http.MethodPost, Path: "/api/v1/terraform/workspaces/" + ids.WsTplID + "/plan", Body: `{"message":"catalog"}`})
	tfpRequireCode(t, p1Res, http.StatusAccepted, "create catalog plan")
	p2Res := tfpDo(t, h, tfpReq{Tenant: ids.TenantA, Method: http.MethodPost, Path: "/api/v1/terraform/workspaces/" + wsRepoID + "/plan", Body: `{"message":"repo"}`})
	tfpRequireCode(t, p2Res, http.StatusAccepted, "create repo plan")
	p3Res := tfpDo(t, h, tfpReq{Tenant: ids.TenantA, Method: http.MethodPost, Path: "/api/v1/terraform/workspaces/" + ids.WsTplID + "/destroy-plan"})
	tfpRequireCode(t, p3Res, http.StatusAccepted, "create destroy plan")
	var p1, p2, p3 contracts.TerraformPlan
	tfpDecodeData(t, p1Res, &p1)
	tfpDecodeData(t, p2Res, &p2)
	tfpDecodeData(t, p3Res, &p3)
	tfpTestPlanLifecycle(t, h, ids, []contracts.TerraformPlan{p1, p2, p3})
}

func tfpTestPlanLifecycle(t *testing.T, h http.Handler, ids tfpScopeIDs, plans []contracts.TerraformPlan) {
	p1, p2, p3 := plans[0], plans[1], plans[2]
	tfpRequireCode(t, tfpDo(t, h, tfpReq{Tenant: ids.TenantA, Method: http.MethodGet, Path: "/api/v1/terraform/plans/" + p1.PlanID}), http.StatusOK, "get plan")
	tfpRequireCode(t, tfpDo(t, h, tfpReq{Tenant: ids.TenantB, Method: http.MethodGet, Path: "/api/v1/terraform/plans/" + p1.PlanID}), http.StatusNotFound, "get plan cross-tenant")
	tfpRequireCode(t, tfpDo(t, h, tfpReq{Tenant: ids.TenantA, Method: http.MethodGet, Path: "/api/v1/terraform/plans/" + p1.PlanID + "/changes"}), http.StatusOK, "plan changes")
	tfpRequireCode(t, tfpDo(t, h, tfpReq{Tenant: ids.TenantA, Method: http.MethodPost, Path: "/api/v1/terraform/plans/" + p1.PlanID + "/approve"}), http.StatusPreconditionRequired, "approve missing if-match")
	app1 := tfpDo(t, h, tfpReq{Tenant: ids.TenantA, Method: http.MethodPost, Path: "/api/v1/terraform/plans/" + p1.PlanID + "/approve", Body: `{"comment":"ok"}`, IfMatch: `"1"`})
	tfpRequireCode(t, app1, http.StatusOK, "approve plan1")
	applyRes := tfpDo(t, h, tfpReq{Tenant: ids.TenantA, Method: http.MethodPost, Path: "/api/v1/terraform/plans/" + p1.PlanID + "/apply", Body: `{"reason":"ship"}`, IfMatch: app1.ETag})
	tfpRequireCode(t, applyRes, http.StatusAccepted, "apply plan1")
	var run contracts.TerraformProgramRun
	tfpDecodeData(t, applyRes, &run)
	tfpRequireCode(t, tfpDo(t, h, tfpReq{Tenant: ids.TenantA, Method: http.MethodPost, Path: "/api/v1/terraform/plans/" + p2.PlanID + "/reject", Body: `{"reason":"hold"}`, IfMatch: `"1"`}), http.StatusOK, "reject plan2")
	app3 := tfpDo(t, h, tfpReq{Tenant: ids.TenantA, Method: http.MethodPost, Path: "/api/v1/terraform/plans/" + p3.PlanID + "/approve", IfMatch: `"1"`})
	tfpRequireCode(t, app3, http.StatusOK, "approve destroy plan3")
	tfpRequireCode(t, tfpDo(t, h, tfpReq{Tenant: ids.TenantA, Method: http.MethodPost, Path: "/api/v1/terraform/plans/" + p3.PlanID + "/destroy-apply", IfMatch: app3.ETag}), http.StatusAccepted, "destroy-apply plan3")
	tfpTestRunLifecycle(t, h, ids, run.RunID)
}

func tfpTestRunLifecycle(t *testing.T, h http.Handler, ids tfpScopeIDs, runID string) {
	tfpRequireCode(t, tfpDo(t, h, tfpReq{Tenant: ids.TenantA, Method: http.MethodGet, Path: "/api/v1/terraform/runs/" + runID}), http.StatusOK, "get run")
	tfpRequireCode(t, tfpDo(t, h, tfpReq{Tenant: ids.TenantB, Method: http.MethodGet, Path: "/api/v1/terraform/runs/" + runID}), http.StatusNotFound, "get run cross-tenant")
	tfpRequireCode(t, tfpDo(t, h, tfpReq{Tenant: ids.TenantA, Method: http.MethodGet, Path: "/api/v1/terraform/runs/" + runID + "/logs"}), http.StatusOK, "run logs")
	tfpRequireCode(t, tfpDo(t, h, tfpReq{Tenant: ids.TenantA, Method: http.MethodGet, Path: "/api/v1/terraform/runs/" + runID + "/events"}), http.StatusOK, "run events")
	tfpRequireCode(t, tfpDo(t, h, tfpReq{Tenant: ids.TenantA, Method: http.MethodPost, Path: "/api/v1/terraform/runs/" + runID + "/cancel"}), http.StatusAccepted, "cancel run")
	retryRes := tfpDo(t, h, tfpReq{Tenant: ids.TenantA, Method: http.MethodPost, Path: "/api/v1/terraform/runs/" + runID + "/retry"})
	tfpRequireCode(t, retryRes, http.StatusAccepted, "retry run")
	var retried contracts.TerraformProgramRun
	tfpDecodeData(t, retryRes, &retried)
	if retried.Attempt != 2 || retried.RetryOfRunID != runID {
		t.Fatalf("expected attempt 2 retry of %s, got %+v", runID, retried)
	}
	tfpRequireCode(t, tfpDo(t, h, tfpReq{Tenant: ids.TenantA, Method: http.MethodGet, Path: "/api/v1/infrastructure-projects/" + ids.ProjID + "/history"}), http.StatusOK, "project history")
}

func tfpTestDriftAndTargets(t *testing.T, h http.Handler, pool *sql.DB, ids tfpScopeIDs, wsRepoID string) {
	repID := "drf_" + ids.Suffix
	rep := contracts.DriftReportRecord{
		TenantID: ids.TenantA, ReportID: repID, WorkspaceID: ids.WsTplID, ProjectID: ids.ProjID,
		RunID: "run_drift_" + ids.Suffix, Status: "DRIFT_DETECTED", DetectedAt: time.Now().UTC(),
		DriftedResourceCount: 1, Items: []any{map[string]any{"address": "aws_eks_cluster.main"}}, Version: 1,
	}
	if _, err := adapters.NewPostgresRepositoryAdapter(pool).CreateDriftReport(context.Background(), rep, ports.ProgramOutboxEvent{}); err != nil {
		t.Fatalf("seed drift report: %v", err)
	}
	tfpRequireCode(t, tfpDo(t, h, tfpReq{Tenant: ids.TenantA, Method: http.MethodGet, Path: "/api/v1/terraform/drift-reports?workspaceId=" + ids.WsTplID}), http.StatusOK, "list drift reports")
	tfpRequireCode(t, tfpDo(t, h, tfpReq{Tenant: ids.TenantA, Method: http.MethodGet, Path: "/api/v1/terraform/drift-reports?limit=201"}), http.StatusBadRequest, "list drift limit>max")
	tfpRequireCode(t, tfpDo(t, h, tfpReq{Tenant: ids.TenantA, Method: http.MethodGet, Path: "/api/v1/terraform/drift-reports/" + repID}), http.StatusOK, "get drift report")
	tfpRequireCode(t, tfpDo(t, h, tfpReq{Tenant: ids.TenantB, Method: http.MethodGet, Path: "/api/v1/terraform/drift-reports/" + repID}), http.StatusNotFound, "get drift cross-tenant")
	tfpRequireCode(t, tfpDo(t, h, tfpReq{Tenant: ids.TenantA, Method: http.MethodPost, Path: "/api/v1/terraform/drift-reports/" + repID + "/reconcile", Body: `{"strategy":"REAPPLY_CONFIGURATION"}`}), http.StatusAccepted, "reconcile drift")
	tfpTestTargetsAndArchiveWS(t, h, ids, wsRepoID)
}

func tfpTestTargetsAndArchiveWS(t *testing.T, h http.Handler, ids tfpScopeIDs, wsRepoID string) {
	appID := "app_0123456789abcdef0123456789"
	tgtBody := `{"environmentId":"` + ids.EnvID + `","resourceId":"res_eks_1","targetType":"EKS_CLUSTER","clusterId":"cls_1","namespace":"payments","isDefault":true}`
	cTgt := tfpDo(t, h, tfpReq{Tenant: ids.TenantA, Method: http.MethodPost, Path: "/api/v1/apps/" + appID + "/infrastructure-targets", Body: tgtBody})
	tfpRequireCode(t, cTgt, http.StatusCreated, "create infra target")
	var tgt contracts.InfrastructureTarget
	tfpDecodeData(t, cTgt, &tgt)
	tfpRequireCode(t, tfpDo(t, h, tfpReq{Tenant: ids.TenantA, Method: http.MethodGet, Path: "/api/v1/apps/" + appID + "/infrastructure-targets"}), http.StatusOK, "list targets")
	tfpRequireCode(t, tfpDo(t, h, tfpReq{Tenant: ids.TenantA, Method: http.MethodGet, Path: "/api/v1/apps/" + appID + "/infrastructure-targets?limit=201"}), http.StatusBadRequest, "list targets limit>max")
	tfpRequireCode(t, tfpDo(t, h, tfpReq{Tenant: ids.TenantA, Method: http.MethodGet, Path: "/api/v1/apps/" + appID + "/infrastructure-targets/" + tgt.TargetID}), http.StatusOK, "get target")
	tfpRequireCode(t, tfpDo(t, h, tfpReq{Tenant: ids.TenantB, Method: http.MethodGet, Path: "/api/v1/apps/" + appID + "/infrastructure-targets/" + tgt.TargetID}), http.StatusNotFound, "get target cross-tenant")
	tfpRequireCode(t, tfpDo(t, h, tfpReq{Tenant: ids.TenantA, Method: http.MethodDelete, Path: "/api/v1/apps/" + appID + "/infrastructure-targets/" + tgt.TargetID}), http.StatusPreconditionRequired, "del target missing if-match")
	tfpRequireCode(t, tfpDo(t, h, tfpReq{Tenant: ids.TenantA, Method: http.MethodDelete, Path: "/api/v1/apps/" + appID + "/infrastructure-targets/" + tgt.TargetID, IfMatch: cTgt.ETag}), http.StatusNoContent, "del target ok")
	tfpRequireCode(t, tfpDo(t, h, tfpReq{Tenant: ids.TenantA, Method: http.MethodDelete, Path: "/api/v1/terraform/workspaces/" + wsRepoID, IfMatch: `"2"`}), http.StatusOK, "archive repo ws")
}

func TestTerraformProgramPostgres_EndToEnd(t *testing.T) {
	pool, h, sfx := tfpBuildServer(t)
	ids := tfpScopeIDs{TenantA: "tfp-a-" + sfx, TenantB: "tfp-b-" + sfx, Suffix: sfx}
	ids.ConnID = tfpTestRegionsAndConnections(t, h, ids.TenantA, ids.TenantB, sfx)
	ids.TplID = tfpTestModulesAndTemplates(t, h, pool, ids)
	ids.ProjID, ids.EnvID = tfpTestProjectsAndEnvs(t, h, ids)
	var wsRepoID string
	ids.WsTplID, wsRepoID = tfpTestDualModeWorkspaces(t, h, pool, ids)
	tfpTestPlansAndRuns(t, h, ids, wsRepoID)
	tfpTestDriftAndTargets(t, h, pool, ids, wsRepoID)
}

func TestTerraformProgramPostgres_DirectRLSIsolationAndChecks(t *testing.T) {
	pool := tfpOpenDB(t)
	sfx := fmt.Sprintf("%d", time.Now().UnixNano())
	tenant1, tenant2 := "rls-a-"+sfx, "rls-b-"+sfx
	repo := adapters.NewPostgresRepositoryAdapter(pool)
	conn, err := repo.CreateConnection(context.Background(), contracts.CloudConnection{
		TenantID: tenant1, ConnectionID: "con_" + sfx, Name: "rls-conn", Provider: "AWS",
		AuthType: "ASSUME_ROLE", Status: "PENDING_VALIDATION", AccountID: "123456789012",
		RoleARN: "arn:aws:iam::123456789012:role/rls", ExternalIDReference: "vault://rls",
		DefaultRegion: "us-east-1", AllowedRegions: []string{"us-east-1"}, Version: 1,
		CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}, ports.ProgramOutboxEvent{})
	if err != nil {
		t.Fatalf("create conn for rls: %v", err)
	}
	tx, err := db.BeginFeatureTx(context.Background(), pool, db.FeatureTxScope{Schema: "infrastructure_as_code", Role: "svc_infrastructure_as_code", TenantID: tenant2})
	if err != nil {
		t.Fatalf("begin tenant2 tx: %v", err)
	}
	defer func() { _ = tx.Rollback() }()
	var cnt int
	if err := tx.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM infrastructure_as_code.cloud_connections WHERE id=$1`, conn.ConnectionID).Scan(&cnt); err != nil || cnt != 0 {
		t.Fatalf("RLS failed: err=%v cnt=%d", err, cnt)
	}
}

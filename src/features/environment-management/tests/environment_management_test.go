/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ENVIRONMENT MANAGEMENT TEST SUITE (V.3 role 14)

 1. Purpose:
    - Verifies architecture invariants (zero inline comments, zero cross-feature imports),
    CREATE_NEW and ATTACH_EXISTING project onboarding workflows, HTTP GCP API failure injection
    (I-146 redirect block, 403 IAM missing, I-15 kill switch), REST endpoints, and live Postgres RLS.
*/
package tests

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"go/parser"
	"go/token"
	"internal-developer-platform/src/infra/middleware/middlewaretest"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	_ "github.com/lib/pq"

	environmentmanagement "internal-developer-platform/src/features/environment-management"
	"internal-developer-platform/src/features/environment-management/internal/contracts"
	"internal-developer-platform/src/features/environment-management/internal/infrastructure/adapters"
)

func TestEnvironmentManagementArchitecture_NoInlineCommentsOrCrossFeatureImports(t *testing.T) {
	err := filepath.Walk("..", func(path string, info os.FileInfo, walkErr error) error {
		if walkErr != nil || info.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return walkErr
		}
		fset := token.NewFileSet()
		file, pErr := parser.ParseFile(fset, path, nil, parser.ParseComments)
		if pErr != nil {
			t.Fatalf("parse %s: %v", path, pErr)
		}
		for _, imp := range file.Imports {
			v := strings.Trim(imp.Path.Value, `"`)
			if strings.HasPrefix(v, "internal-developer-platform/src/features/") && !strings.HasPrefix(v, "internal-developer-platform/src/features/environment-management") {
				t.Errorf("G-02 cross-feature import in %s: %s", path, v)
			}
		}
		for _, cg := range file.Comments {
			if fset.Position(cg.Pos()).Line > fset.Position(file.Package).Line {
				t.Errorf("C-01 inline comment in %s:%d", path, fset.Position(cg.Pos()).Line)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk failed: %v", err)
	}
}

func TestEnvironmentManagementREST_CreateNewAndAttachExisting(t *testing.T) {
	sfx := testSuffix(t)
	prov := newProjectProvisionerDouble()
	prov.Existing["existing-proj-1"] = true

	mod := environmentmanagement.BuildModule(environmentmanagement.ModuleDeps{
		DB:           openRequiredTestDB(t),
		Provisioner:  prov,
		ControlPlane: newControlPlaneDouble(),
	})
	mux := http.NewServeMux()
	mod.RegisterRoutes(mux)

	createBody, _ := json.Marshal(contracts.InitializeProjectCommand{
		TenantID:         "tenant-1" + sfx,
		GCPProjectID:     "new-proj-1",
		ParentResource:   "folders/123456",
		BillingAccountID: "012345-6789AB-CDEF01",
		Mode:             contracts.OnboardingModeCreateNew,
	})
	rec1 := httptest.NewRecorder()
	middlewaretest.As(mux).ServeHTTP(rec1, httptest.NewRequest(http.MethodPost, "/api/v1/projects:initialize", bytes.NewReader(createBody)))
	if rec1.Code != http.StatusCreated || !strings.Contains(rec1.Body.String(), `"ACTIVE"`) {
		t.Fatalf("expected 201 ACTIVE for CREATE_NEW, got %d body=%s", rec1.Code, rec1.Body.String())
	}

	attachBody, _ := json.Marshal(contracts.InitializeProjectCommand{
		TenantID:     "tenant-1" + sfx,
		GCPProjectID: "existing-proj-1",
		Mode:         contracts.OnboardingModeAttachExisting,
	})
	rec2 := httptest.NewRecorder()
	middlewaretest.As(mux).ServeHTTP(rec2, httptest.NewRequest(http.MethodPost, "/api/v1/projects:initialize", bytes.NewReader(attachBody)))
	if rec2.Code != http.StatusCreated || !strings.Contains(rec2.Body.String(), `"ACTIVE"`) {
		t.Fatalf("expected 201 ACTIVE for ATTACH_EXISTING, got %d body=%s", rec2.Code, rec2.Body.String())
	}

	listRec := httptest.NewRecorder()
	middlewaretest.As(mux).ServeHTTP(listRec, httptest.NewRequest(http.MethodGet, "/api/v1/projects?tenantId=tenant-1"+sfx, nil))
	if listRec.Code != http.StatusOK || !strings.Contains(listRec.Body.String(), "new-proj-1") || !strings.Contains(listRec.Body.String(), "existing-proj-1") {
		t.Fatalf("expected both projects listed, got %d body=%s", listRec.Code, listRec.Body.String())
	}
}

func TestEnvironmentManagementGCPHTTP_FailureInjectionAndKillSwitch(t *testing.T) {
	redirectSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://evil.example.com", http.StatusFound)
	}))
	defer redirectSrv.Close()

	eps := loadTestExternalEndpoints(t)
	badAdapter := adapters.NewGCPHTTPProvisionerAdapter(redirectSrv.URL, redirectSrv.URL, redirectSrv.URL, "tok", 2*time.Second)
	badAdapter.SetEndpoints(eps)
	if err := badAdapter.CreateProject(context.Background(), "proj-1", "folders/1"); err == nil {
		t.Fatal("expected HTTP redirect to be blocked per I-146")
	}

	gcpSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, ":testIamPermissions"):
			_, _ = w.Write([]byte(`{"permissions":["resourcemanager.projects.get"]}`))
		case strings.HasPrefix(r.URL.Path, "/v3/projects/"):
			_, _ = w.Write([]byte(`{"projectId":"proj-1"}`))
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	defer gcpSrv.Close()

	adapter := adapters.NewGCPHTTPProvisionerAdapter(gcpSrv.URL, gcpSrv.URL, gcpSrv.URL, "tok", 2*time.Second)
	adapter.SetEndpoints(eps)
	if err := adapter.VerifyExistingProject(context.Background(), "proj-1"); err == nil {
		t.Fatal("expected missing serviceusage.services.enable permission to fail with 403")
	}
	if err := adapter.BatchEnableAPIs(context.Background(), "proj-1", contracts.DefaultRequiredGCPAPIs); err != nil {
		t.Fatalf("expected BatchEnableAPIs to succeed, got %v", err)
	}

	adapter.SetDisabled(true)
	if err := adapter.BatchEnableAPIs(context.Background(), "proj-1", contracts.DefaultRequiredGCPAPIs); err == nil {
		t.Fatal("expected disabled provisioner to fail closed per I-15")
	}
}

func TestEnvironmentManagementPostgres_LiveSchemaAndRLS(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		if os.Getenv("ENV_MGMT_REQUIRE_DB") == "1" {
			t.Fatal("DATABASE_URL required when ENV_MGMT_REQUIRE_DB=1")
		}
		t.Skip("DATABASE_URL not set")
	}
	db, err := sql.Open("postgres", url)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer func() { _ = db.Close() }()
	if err := db.Ping(); err != nil {
		if os.Getenv("ENV_MGMT_REQUIRE_DB") == "1" {
			t.Fatalf("db ping failed: %v", err)
		}
		t.Skipf("db unreachable: %v", err)
	}

	sfx := testSuffix(t)
	repo := adapters.NewPostgresRepositoryAdapter(db)
	ctx := context.Background()
	err = repo.SaveProject(ctx, contracts.TenantProjectRecord{
		ID:               "proj-pg-01" + sfx,
		TenantID:         "tenant-pg" + sfx,
		GCPProjectID:     "gcp-pg-01" + sfx,
		BillingAccountID: "012345-6789AB-CDEF01",
		Mode:             contracts.OnboardingModeCreateNew,
		Status:           contracts.OnboardingStatusActive,
		EnabledAPIs:      contracts.DefaultRequiredGCPAPIs,
	}, contracts.OnboardingStatusProvisioning, "verified")
	if err != nil {
		t.Fatalf("SaveProject failed: %v", err)
	}
	got, err := repo.GetProject(ctx, "tenant-pg"+sfx, "gcp-pg-01"+sfx)
	if err != nil || got == nil || got.Status != contracts.OnboardingStatusActive {
		t.Fatalf("GetProject failed: got=%+v err=%v", got, err)
	}
	other, err := repo.GetProject(ctx, "tenant-other"+sfx, "gcp-pg-01"+sfx)
	if err != nil || other != nil {
		t.Fatalf("expected RLS isolation, got=%+v err=%v", other, err)
	}
}

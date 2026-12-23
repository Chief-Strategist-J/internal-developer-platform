/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ENVIRONMENT MANAGEMENT TEST SUITE (V.3 role 14)

 1. Purpose:
    - Verifies architecture invariants (zero inline comments, zero cross-feature imports),
    CREATE_NEW and ATTACH_EXISTING project onboarding workflows, HTTP GCP API failure injection
    (I-146 redirect block, 403 IAM missing, I-15 kill switch), REST endpoints, and live Postgres RLS.
*/
package tests

import (
	"context"
	"database/sql"

	"go/parser"
	"go/token"

	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/lib/pq"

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

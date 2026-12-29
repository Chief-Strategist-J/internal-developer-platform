/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INFRA DB ISOLATION & SCHEMA LOCK TESTS
*/
package db

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func findRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("go.mod not found")
		}
		dir = parent
	}
}

func TestBuildSessionPreludeStatements_RejectsInvalidIdentifiers(t *testing.T) {
	if _, err := BuildSessionPreludeStatements(FeatureTxScope{Schema: "bad-schema;", Role: "svc_rbac"}); err == nil {
		t.Fatal("expected error for invalid schema identifier")
	}
	stmts, err := BuildSessionPreludeStatements(FeatureTxScope{
		Schema:   "role_based_access_control",
		Role:     "svc_rbac",
		TenantID: "tenant-1",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(stmts) != 4 {
		t.Fatalf("expected 4 prelude statements, got %d", len(stmts))
	}
	if strings.Contains(stmts[3], "public") {
		t.Fatalf("search_path must exclude public, got %s", stmts[3])
	}
	platStmts, err := BuildSessionPreludeStatements(FeatureTxScope{
		Schema:   "kubernetes_workload_provisioning",
		Role:     "svc_workload_provisioning",
		TenantID: "tenant-1",
		Platform: true,
	})
	if err != nil || !strings.Contains(platStmts[2], "svc_platform_worker") {
		t.Fatalf("expected platform scope with tenant to switch to svc_platform_worker, got %v err=%v", platStmts, err)
	}
}

func TestBeginFeatureTx_FailsClosedWithoutTenantOrPlatformScope(t *testing.T) {
	_, err := BeginFeatureTx(context.Background(), &sql.DB{}, FeatureTxScope{Schema: "routing", Role: "svc_routing", TenantID: "   "})
	if !errors.Is(err, ErrScopeRequired) {
		t.Fatalf("expected ErrScopeRequired when TenantID is blank and Platform is false, got %v", err)
	}
}

func TestVerifySchemaLock_MatchesAllFeatureMigrations(t *testing.T) {
	root := findRoot(t)
	if err := VerifySchemaLock(root); err != nil {
		t.Fatalf("schema.lock verification failed: %v", err)
	}
}

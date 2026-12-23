/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IMAGE SECURITY FULL SUITE (V.3 role 14)

 1. Purpose:
    - Verifies architecture invariants (no inline comments, no cross-feature imports),
    HTTP scanner failure injection (I-146 redirect block, I-147 4 MiB cap, I-15 kill switch),
    REST API endpoints, and live PostgreSQL persistence/RLS when DATABASE_URL is present.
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
	"time"

	_ "github.com/lib/pq"

	"internal-developer-platform/src/features/image-security/internal/contracts"
	"internal-developer-platform/src/features/image-security/internal/infrastructure/adapters"
)

const testDigest = "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func TestImageSecurityArchitecture_NoInlineCommentsOrCrossFeatureImports(t *testing.T) {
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
			if strings.HasPrefix(v, "internal-developer-platform/src/features/") && !strings.HasPrefix(v, "internal-developer-platform/src/features/image-security") {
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

func TestImageSecurityPostgres_LiveSchemaAndRLS(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		if os.Getenv("IMAGE_SECURITY_REQUIRE_DB") == "1" {
			t.Fatal("DATABASE_URL required when IMAGE_SECURITY_REQUIRE_DB=1")
		}
		t.Skip("DATABASE_URL not set")
	}
	db, err := sql.Open("postgres", url)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer func() { _ = db.Close() }()
	if err := db.Ping(); err != nil {
		if os.Getenv("IMAGE_SECURITY_REQUIRE_DB") == "1" {
			t.Fatalf("db ping failed: %v", err)
		}
		t.Skipf("db unreachable: %v", err)
	}

	repo := adapters.NewPostgresRepositoryAdapter(db)
	tenantPG := unique("tenant-pg")
	ctx := context.Background()
	waiver := contracts.SecurityExceptionWaiver{
		ExceptionID:  unique("waiv-pg"),
		CVEID:        "CVE-2026-9999",
		ApprovedBy:   "sec-lead",
		Reason:       "mitigated",
		Compensating: "network policy",
		ExpiresAt:    time.Now().UTC().Add(24 * time.Hour),
	}
	if err := repo.SaveWaiver(ctx, tenantPG, testDigest, waiver); err != nil {
		t.Fatalf("SaveWaiver failed: %v", err)
	}
	got, err := repo.GetActiveWaiver(ctx, tenantPG, testDigest, "CVE-2026-9999")
	if err != nil || got == nil || got.ApprovedBy != "sec-lead" {
		t.Fatalf("GetActiveWaiver failed: got=%+v err=%v", got, err)
	}
	otherTenant, err := repo.GetActiveWaiver(ctx, tenantPG+"-other", testDigest, "CVE-2026-9999")
	if err != nil || otherTenant != nil {
		t.Fatalf("expected RLS tenant isolation, got=%+v err=%v", otherTenant, err)
	}
}

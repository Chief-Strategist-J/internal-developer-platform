/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ENVIRONMENT MANAGEMENT REAL POSTGRESQL INTEGRATION TESTS

 1. Role:
    - Tier 1 real-database integration suite (09-test-writing.md) verifying FK integrity
      (em_cidr_env_fk), unique constraints (23505), CAS version conflicts, and full
      CreateOrAdoptEnvironment persistence + CIDR allocation in live PostgreSQL.
*/
package tests

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	_ "github.com/lib/pq"
	"github.com/stretchr/testify/require"

	"internal-developer-platform/src/features/environment-management/internal/contracts"
	"internal-developer-platform/src/features/environment-management/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/environment-management/internal/service"
	infradb "internal-developer-platform/src/infra/db"
)

func openRequiredTestDB(t *testing.T) *sql.DB {
	t.Helper()
	url := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if url == "" {
		if os.Getenv("ENV_MGMT_REQUIRE_DB") == "1" {
			t.Fatal("DATABASE_URL required when ENV_MGMT_REQUIRE_DB=1")
		}
		t.Skip("DATABASE_URL not set; skipping Tier 1 Postgres integration test")
	}
	db, err := sql.Open("postgres", url)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	if err := db.Ping(); err != nil {
		if os.Getenv("ENV_MGMT_REQUIRE_DB") == "1" {
			t.Fatalf("postgres unreachable: %v", err)
		}
		t.Skipf("postgres unreachable: %v", err)
	}
	return db
}

func TestEnvironmentManagementPostgres_CIDRForeignKeyUniqueAndCAS(t *testing.T) {
	db := openRequiredTestDB(t)
	suffix := fmt.Sprintf("pg-%d", time.Now().UnixNano())
	tenantID := "tenant-" + suffix
	ctx := infradb.WithTenantScope(context.Background(), tenantID)
	classID := "cls-" + suffix
	typeID := "typ-" + suffix

	regRepo := adapters.NewPostgresRegistryAdapter(db)
	regSvc := service.NewEnvironmentRegistryServiceWithDeps(regRepo, nil, adapters.SystemClock{}, adapters.UUIDGenerator{}, contracts.DefaultRegistrySettings())

	_, err := regSvc.UpsertEnvClass(ctx, contracts.EnvironmentClass{
		ID:                     classID,
		Name:                   "class-" + suffix,
		FolderID:               "folders/999",
		AllowedRegions:         []string{"us-central1"},
		PerimeterID:            "accessPolicies/1/servicePerimeters/test",
		ApproverRoles:          []string{"PlatformAdmin"},
		TFStateBucket:          "tfstate-" + suffix,
		GuardrailBundleVersion: "v1",
	})
	require.NoError(t, err)

	_, err = regSvc.UpsertEnvType(ctx, contracts.EnvironmentType{
		ID:           typeID,
		Name:         "type-" + suffix,
		ClassRef:     classID,
		RequiredAPIs: []string{"compute.googleapis.com"},
	})
	require.NoError(t, err)

	env, err := regSvc.CreateOrAdoptEnvironment(ctx, contracts.CreateEnvironmentRequest{
		TenantRef:      tenantID,
		AppRef:         "app-" + suffix,
		TypeRef:        typeID,
		Mode:           contracts.EnvironmentModeCreate,
		Regions:        []string{"us-central1"},
		Requester:      "tester",
		RequesterRoles: []string{"PlatformAdmin"},
	})
	require.NoError(t, err)
	require.NotEmpty(t, env.SubnetCIDRs["us-central1"])

	fetched, err := regRepo.GetEnvironment(ctx, env.EnvUID)
	require.NoError(t, err)
	require.Equal(t, env.SubnetCIDRs["us-central1"], fetched.SubnetCIDRs["us-central1"])

	_, fkErr := regRepo.AllocateRegionCIDR(ctx, tenantID, classID, "us-central1", "missing-env-"+suffix)
	require.Error(t, fkErr)

	_, dupErr := db.ExecContext(ctx,
		`INSERT INTO environment_management.cidr_allocations (id, tenant_id, env_class_id, region, env_uid, cidr) VALUES ($1, $2, $3, 'us-central1', $4, $5)`,
		"dup-"+suffix, tenantID, classID, env.EnvUID, env.SubnetCIDRs["us-central1"],
	)
	require.Error(t, dupErr)

	_, ckErr := db.ExecContext(ctx,
		`INSERT INTO environment_management.cidr_allocations (id, tenant_id, env_class_id, region, env_uid, cidr) VALUES ($1, $2, $3, 'us-east1', $4, '   ')`,
		"ck-"+suffix, tenantID, classID, env.EnvUID,
	)
	require.Error(t, ckErr)

	res, casErr := db.ExecContext(ctx,
		`UPDATE environment_management.environments SET version = version + 1 WHERE env_uid = $1 AND version = 999`,
		env.EnvUID,
	)
	require.NoError(t, casErr)
	affected, rowsErr := res.RowsAffected()
	require.NoError(t, rowsErr)
	require.Equal(t, int64(0), affected)
}

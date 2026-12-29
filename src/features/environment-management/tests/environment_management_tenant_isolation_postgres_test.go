/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ENVIRONMENT MANAGEMENT TENANT ISOLATION + RLS (REAL POSTGRESQL, NON-SUPERUSER ROLE)

 1. Role:
    - Proves E1/E2/E3: id-only lookups across tenants return not-found, writes with empty or foreign tenant are
    rejected, and raw SQL under SET ROLE svc_environment_management sees only the GUC tenant (or platform scope).
*/
package tests

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/lib/pq"
	"github.com/stretchr/testify/require"

	"internal-developer-platform/src/features/environment-management/internal/contracts"
	"internal-developer-platform/src/features/environment-management/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/environment-management/internal/service"
	infradb "internal-developer-platform/src/infra/db"
)

type isoFixture struct {
	db     *sql.DB
	repo   *adapters.PostgresRegistryAdapter
	svc    *service.EnvironmentRegistryService
	typeID string
	a, b   string
}

func newIsoFixture(t *testing.T) *isoFixture {
	t.Helper()
	db := openRequiredTestDB(t)
	suffix := fmt.Sprintf("iso-%d", time.Now().UnixNano())
	repo := adapters.NewPostgresRegistryAdapter(db)
	svc := service.NewEnvironmentRegistryServiceWithDeps(repo, nil, adapters.SystemClock{}, adapters.UUIDGenerator{}, contracts.DefaultRegistrySettings())
	fx := &isoFixture{db: db, repo: repo, svc: svc, typeID: "typ-" + suffix, a: "tenant-a-" + suffix, b: "tenant-b-" + suffix}
	ctx := context.Background()
	_, err := svc.UpsertEnvClass(ctx, contracts.EnvironmentClass{
		ID: "cls-" + suffix, Name: "class-" + suffix, FolderID: "folders/999", AllowedRegions: []string{"us-central1"},
		PerimeterID: "accessPolicies/1/servicePerimeters/test", ApproverRoles: []string{"PlatformAdmin"},
		TFStateBucket: "tfstate-" + suffix, GuardrailBundleVersion: "v1",
	})
	require.NoError(t, err)
	_, err = svc.UpsertEnvType(ctx, contracts.EnvironmentType{ID: fx.typeID, Name: "type-" + suffix, ClassRef: "cls-" + suffix, RequiredAPIs: []string{"compute.googleapis.com"}})
	require.NoError(t, err)
	t.Cleanup(func() { fx.cleanup(suffix) })
	return fx
}

func (fx *isoFixture) cleanup(suffix string) {
	for _, q := range []string{
		`DELETE FROM environment_management.access_requests WHERE tenant_ref LIKE '%' || $1`,
		`DELETE FROM environment_management.cross_env_flows WHERE tenant_ref LIKE '%' || $1`,
		`DELETE FROM environment_management.cidr_allocations WHERE tenant_id LIKE '%' || $1`,
		`DELETE FROM environment_management.operation_ledger WHERE tenant_ref LIKE '%' || $1`,
		`DELETE FROM environment_management.outbox WHERE tenant_ref LIKE '%' || $1`,
		`DELETE FROM environment_management.environments WHERE tenant_ref LIKE '%' || $1`,
		`DELETE FROM environment_management.env_types WHERE id = 'typ-' || $1`,
		`DELETE FROM environment_management.env_classes WHERE id = 'cls-' || $1`,
	} {
		_, _ = fx.db.Exec(q, suffix)
	}
}

func (fx *isoFixture) newEnv(t *testing.T, tenant string) contracts.Environment {
	t.Helper()
	ctx := infradb.WithTenantScope(context.Background(), tenant)
	env, err := fx.svc.CreateOrAdoptEnvironment(ctx, contracts.CreateEnvironmentRequest{
		TenantRef: tenant, AppRef: "app-" + tenant, TypeRef: fx.typeID, Mode: contracts.EnvironmentModeCreate,
		Regions: []string{"us-central1"}, Requester: "tester", RequesterRoles: []string{"PlatformAdmin"},
	})
	require.NoError(t, err)
	return env
}

func TestEMIsolation_IdOnlyLookupsAcrossTenantsAreNotFound(t *testing.T) {
	fx := newIsoFixture(t)
	envA := fx.newEnv(t, fx.a)
	scopeA := infradb.WithTenantScope(context.Background(), fx.a)
	scopeB := infradb.WithTenantScope(context.Background(), fx.b)

	got, err := fx.repo.GetEnvironment(scopeA, envA.EnvUID)
	require.NoError(t, err)
	require.Equal(t, fx.a, got.TenantRef)

	_, err = fx.repo.GetEnvironment(scopeB, envA.EnvUID)
	require.True(t, errors.Is(err, adapters.ErrRegistryNotFound), "tenant B must get not-found, got %v", err)

	listB, err := fx.repo.ListEnvironments(scopeB, "")
	require.NoError(t, err)
	for _, e := range listB {
		require.NotEqual(t, envA.EnvUID, e.EnvUID)
	}
	listA, err := fx.repo.ListEnvironments(scopeA, "")
	require.NoError(t, err)
	require.NotEmpty(t, listA)
	for _, e := range listA {
		require.Equal(t, fx.a, e.TenantRef)
	}

	_, err = fx.repo.GetEnvironment(context.Background(), envA.EnvUID)
	require.Error(t, err, "no tenant context must fail closed")
	_, err = fx.repo.ListEnvironments(context.Background(), "")
	require.Error(t, err)

	plat, err := fx.repo.GetEnvironment(infradb.WithPlatformScope(context.Background()), envA.EnvUID)
	require.NoError(t, err)
	require.Equal(t, envA.EnvUID, plat.EnvUID)
}

func TestEMIsolation_FlowsAndAccessRequestsCarryTenantAndHideFromOthers(t *testing.T) {
	fx := newIsoFixture(t)
	src, tgt := fx.newEnv(t, fx.a), fx.newEnv(t, fx.a)
	scopeA := infradb.WithTenantScope(context.Background(), fx.a)
	scopeB := infradb.WithTenantScope(context.Background(), fx.b)
	now := time.Now().UTC()

	flow := contracts.CrossEnvFlow{ID: "flow-" + fx.a, TenantRef: fx.a, SourceEnv: src.EnvUID, TargetEnv: tgt.EnvUID, Kind: contracts.FlowKind("OTHER"),
		Direction: "OUTBOUND", State: contracts.FlowStatePendingApproval, ExpiresAt: now.Add(time.Hour), CreatedAt: now, UpdatedAt: now}
	require.NoError(t, fx.repo.SaveFlow(scopeA, flow))
	_, err := fx.repo.GetFlow(scopeB, flow.ID)
	require.True(t, errors.Is(err, adapters.ErrRegistryNotFound))
	flows, err := fx.repo.ListFlowsByEnv(scopeB, src.EnvUID)
	require.NoError(t, err)
	require.Empty(t, flows)

	foreign := flow
	foreign.ID = "flow-foreign-" + fx.a
	require.Error(t, fx.repo.SaveFlow(scopeB, foreign), "tenant B must not write a tenant A flow")
	empty := flow
	empty.ID, empty.TenantRef = "flow-empty-"+fx.a, ""
	require.Error(t, fx.repo.SaveFlow(scopeA, empty), "empty tenant_ref is rejected at the boundary")

	ar := contracts.AccessRequest{ID: "ar-" + fx.a, TenantRef: fx.a, EnvUID: src.EnvUID, Requester: "u", Role: "viewer", Justification: "j",
		DurationSeconds: 60, State: contracts.AccessGrantStatePendingApproval, ExpiresAt: now.Add(time.Hour), CreatedAt: now, UpdatedAt: now}
	require.NoError(t, fx.repo.SaveAccessRequest(scopeA, ar))
	_, err = fx.repo.GetAccessRequest(scopeB, ar.ID)
	require.True(t, errors.Is(err, adapters.ErrRegistryNotFound))
	ar.ID, ar.TenantRef = "ar-empty-"+fx.a, ""
	require.Error(t, fx.repo.SaveAccessRequest(scopeA, ar))
}

func rolledTx(t *testing.T, db *sql.DB, guc map[string]string) *sql.Tx {
	return rolledTxAsRole(t, db, "svc_environment_management", guc)
}

func rolledTxAsRole(t *testing.T, db *sql.DB, role string, guc map[string]string) *sql.Tx {
	t.Helper()
	tx, err := db.BeginTx(context.Background(), nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = tx.Rollback() })
	_, err = tx.Exec(`SET LOCAL ROLE ` + role)
	require.NoError(t, err)
	for k, v := range guc {
		_, err = tx.Exec(`SELECT set_config($1, $2, true)`, k, v)
		require.NoError(t, err)
	}
	return tx
}

func countWhere(t *testing.T, tx *sql.Tx, table, col, tenant string) (total, foreign int) {
	t.Helper()
	require.NoError(t, tx.QueryRow(fmt.Sprintf(`SELECT count(*), count(*) FILTER (WHERE %s <> $1) FROM environment_management.%s`, col, table), tenant).Scan(&total, &foreign))
	return total, foreign
}

func assertNoTenantCountBlocked(t *testing.T, tx *sql.Tx, table, col, msg string) {
	t.Helper()
	var total, foreign int
	err := tx.QueryRow(fmt.Sprintf(`SELECT count(*), count(*) FILTER (WHERE %s <> $1) FROM environment_management.%s`, col, table), "").Scan(&total, &foreign)
	if err == nil {
		require.Equal(t, 0, total, msg)
		return
	}
	var pqErr *pq.Error
	require.ErrorAs(t, err, &pqErr, msg)
	require.Contains(t, []string{"22023", "42704"}, string(pqErr.Code), msg)
}

func TestEMRLS_RoleMatrixNoTenantTenantAndPlatformScope(t *testing.T) {
	fx := newIsoFixture(t)
	fx.newEnv(t, fx.a)
	fx.newEnv(t, fx.b)
	tables := map[string]string{"environments": "tenant_ref", "cross_env_flows": "tenant_ref", "access_requests": "tenant_ref", "operation_ledger": "tenant_ref", "outbox": "tenant_ref", "ephemeral_previews": "tenant_ref", "cidr_allocations": "tenant_id"}
	for table, col := range tables {
		tx := rolledTx(t, fx.db, nil)
		assertNoTenantCountBlocked(t, tx, table, col, table+": no tenant context must fail closed")
		tx = rolledTx(t, fx.db, map[string]string{"app.current_tenant_id": ""})
		assertNoTenantCountBlocked(t, tx, table, col, table+": empty tenant GUC must fail closed")
		tx = rolledTx(t, fx.db, map[string]string{"app.current_tenant": fx.a})
		assertNoTenantCountBlocked(t, tx, table, col, table+": legacy GUC name grants nothing")
		tx = rolledTx(t, fx.db, map[string]string{"app.current_tenant_id": fx.a})
		_, foreign := countWhere(t, tx, table, col, fx.a)
		require.Equal(t, 0, foreign, "%s: tenant A must see only A", table)
		tx = rolledTx(t, fx.db, map[string]string{"app.current_tenant_id": "tenant-none-" + fx.b})
		total, _ := countWhere(t, tx, table, col, "")
		require.Equal(t, 0, total, "%s: unknown tenant sees nothing", table)
	}
	txA := rolledTx(t, fx.db, map[string]string{"app.current_tenant_id": fx.a})
	totalA, _ := countWhere(t, txA, "environments", "tenant_ref", fx.a)
	require.Equal(t, 1, totalA)
	txDeniedPlat := rolledTx(t, fx.db, map[string]string{"app.statement_scope": "platform"})
	assertNoTenantCountBlocked(t, txDeniedPlat, "environments", "tenant_ref", "svc_environment_management must not escalate via app.statement_scope")
	txP := rolledTxAsRole(t, fx.db, "svc_platform_worker", map[string]string{"app.statement_scope": "platform"})
	totalP, _ := countWhere(t, txP, "environments", "tenant_ref", "")
	require.GreaterOrEqual(t, totalP, 2, "svc_platform_worker platform scope sees all tenants")
}

func TestEMRLS_WritesRejectedWithoutMatchingTenantAndPolicyCatalog(t *testing.T) {
	fx := newIsoFixture(t)
	tx := rolledTx(t, fx.db, map[string]string{"app.current_tenant_id": fx.b})
	_, err := tx.Exec(`INSERT INTO environment_management.outbox (id, tenant_ref, aggregate_type, aggregate_id, event_type, payload) VALUES ('x-' || $1, $1, 'a', 'a', 'e', '{}')`, fx.a)
	require.Error(t, err, "tenant B must not insert tenant A outbox rows")

	rows, err := fx.db.Query(`SELECT c.relname, c.relforcerowsecurity, coalesce(string_agg(p.qual || coalesce(p.with_check, ''), ' '), '')
		FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace LEFT JOIN pg_policies p ON p.schemaname = n.nspname AND p.tablename = c.relname
		WHERE n.nspname = 'environment_management' AND c.relkind = 'r' AND c.relname IN
		('access_requests','cross_env_flows','environments','ephemeral_previews','operation_ledger','promotions','outbox','processed_events','tenant_projects','project_onboarding_transitions','cidr_allocations')
		GROUP BY c.relname, c.relforcerowsecurity`)
	require.NoError(t, err)
	defer rows.Close()
	seen := 0
	for rows.Next() {
		var name, quals string
		var force bool
		require.NoError(t, rows.Scan(&name, &force, &quals))
		require.True(t, force, "%s must FORCE RLS", name)
		require.NotContains(t, quals, "app.current_tenant'", "%s must use app.current_tenant_id only", name)
		require.False(t, strings.Contains(quals, "= ''::text) OR") && !strings.Contains(quals, "NULLIF"), "%s policy must not allow empty tenant", name)
		seen++
	}
	require.Equal(t, 11, seen)
}

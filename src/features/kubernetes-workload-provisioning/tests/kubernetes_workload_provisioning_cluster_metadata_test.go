// Package tests verifies the Postgres cluster metadata adapter: owner scoping, optimistic concurrency and row-level security.
package tests

import (
	"context"
	"database/sql"
	"fmt"
	"testing"
	"time"

	"github.com/lib/pq"
	"github.com/stretchr/testify/require"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters"
	"internal-developer-platform/src/infra/db"
)

const (
	metaAppRole   = "svc_workload_provisioning"
	metaRelayRole = "cdc_kubernetes_workload_provisioning"
	metaTenantGUC = "SELECT set_config('app.current_tenant_id', $1, true)"
)

func tenantCtx(tenant string) context.Context {
	return db.WithScope(context.Background(), db.Scope{TenantID: tenant})
}

func platformCtx(tenant string) context.Context {
	return db.WithScope(context.Background(), db.Scope{TenantID: tenant, Platform: true})
}

func TestPostgresClusterMetadataAdapterLive(t *testing.T) {
	conn := getTestDatabaseConnection(t)
	defer conn.Close()
	adapter := adapters.NewPostgresClusterMetadataAdapter(conn)
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	owner, other, cluster := "project-meta-"+suffix, "project-meta-other-"+suffix, "cluster-"+suffix
	t.Cleanup(func() {
		_, _ = conn.Exec("DELETE FROM kubernetes_workload_provisioning.cluster_metadata WHERE cluster_id = $1", cluster)
	})
	ctx := tenantCtx(owner)

	missing, err := adapter.Get(ctx, owner, cluster)
	require.NoError(t, err)
	require.Nil(t, missing)

	rec := contracts.ClusterMetadataRecord{
		OwnerID: owner, ClusterID: cluster, DisplayName: "Primary", Labels: map[string]string{"env": "prod"},
		Version: 2, UpdatedAt: time.Now().UTC(),
	}
	saved, err := adapter.Save(ctx, rec, 1, nil)
	require.NoError(t, err)
	require.Equal(t, int64(2), saved.Version)
	require.Equal(t, "prod", saved.Labels["env"])

	stale := rec
	stale.DisplayName = "Stale"
	_, err = adapter.Save(ctx, stale, 1, nil)
	require.Error(t, err)

	next := rec
	next.Version, next.DisplayName = 3, "Renamed"
	saved, err = adapter.Save(ctx, next, 2, nil)
	require.NoError(t, err)
	require.Equal(t, int64(3), saved.Version)

	got, err := adapter.Get(ctx, owner, cluster)
	require.NoError(t, err)
	require.Equal(t, "Renamed", got.DisplayName)

	isolated, err := adapter.Get(ctx, other, cluster)
	require.NoError(t, err)
	require.Nil(t, isolated)
}

func TestClusterMetadataRowLevelSecurityLive(t *testing.T) {
	conn := getTestDatabaseConnection(t)
	defer conn.Close()
	adapter := adapters.NewPostgresClusterMetadataAdapter(conn)
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	tenantA, tenantB, cluster := "rls-a-"+suffix, "rls-b-"+suffix, "rls-cluster-"+suffix
	t.Cleanup(func() {
		_, _ = conn.Exec("DELETE FROM kubernetes_workload_provisioning.cluster_metadata WHERE cluster_id = $1", cluster)
	})
	recA := contracts.ClusterMetadataRecord{OwnerID: tenantA, ClusterID: cluster, DisplayName: "A", Version: 1, UpdatedAt: time.Now().UTC()}
	_, err := adapter.Save(tenantCtx(tenantA), recA, 0, nil)
	require.NoError(t, err)

	t.Run("tenant B cannot write an A-owned row", func(t *testing.T) {
		forged := recA
		forged.DisplayName = "forged"
		_, err := adapter.Save(tenantCtx(tenantB), forged, 1, nil)
		require.Error(t, err)
	})

	t.Run("tenant B sees no A rows without any WHERE clause", func(t *testing.T) {
		require.Equal(t, 0, countAsTenant(t, conn, tenantB, "SELECT count(*) FROM kubernetes_workload_provisioning.cluster_metadata WHERE cluster_id = '"+cluster+"'"))
		require.Equal(t, 0, countAsTenant(t, conn, tenantB, "SELECT count(*) FROM kubernetes_workload_provisioning.cluster_metadata WHERE owner_id = '"+tenantA+"'"))
		require.Equal(t, 1, countAsTenant(t, conn, tenantA, "SELECT count(*) FROM kubernetes_workload_provisioning.cluster_metadata WHERE cluster_id = '"+cluster+"'"))
	})

	t.Run("no tenant context sees nothing", func(t *testing.T) {
		assertUnsetTenantCountBlocked(t, conn, "SELECT count(*) FROM kubernetes_workload_provisioning.cluster_metadata WHERE cluster_id = '"+cluster+"'")
	})

	t.Run("platform scope reads and writes across owners", func(t *testing.T) {
		got, err := adapter.Get(platformCtx(tenantB), tenantA, cluster)
		require.NoError(t, err)
		require.NotNil(t, got)
		upd := recA
		upd.Version, upd.DisplayName = 2, "by-platform"
		_, err = adapter.Save(platformCtx(tenantB), upd, 1, nil)
		require.NoError(t, err)
	})

	t.Run("missing scope fails closed", func(t *testing.T) {
		_, err := adapter.Get(context.Background(), tenantA, cluster)
		require.Error(t, err)
	})
}

func TestClusterOutboxRowLevelSecurityAndRelayLive(t *testing.T) {
	conn := getTestDatabaseConnection(t)
	defer conn.Close()
	adapter := adapters.NewPostgresClusterMetadataAdapter(conn)
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	tenantA, tenantB := "rls-out-a-"+suffix, "rls-out-b-"+suffix
	t.Cleanup(func() {
		_, _ = conn.Exec("DELETE FROM kubernetes_workload_provisioning.cluster_outbox_events WHERE tenant_id IN ($1, $2)", tenantA, tenantB)
	})
	for i, tenant := range []string{tenantA, tenantB} {
		require.NoError(t, adapter.Emit(context.Background(), contracts.ClusterEvent{
			ID: fmt.Sprintf("evt-%s-%d", suffix, i), Type: contracts.EventTypeClusterUpdated, AggregateType: contracts.EventAggCluster,
			AggregateID: "c", TenantID: tenant, OccurredAt: time.Now().UTC(), Payload: map[string]any{"tenantId": tenant},
		}))
	}
	pred := fmt.Sprintf("tenant_id IN ('%s', '%s')", tenantA, tenantB)
	all := "SELECT count(*) FROM kubernetes_workload_provisioning.cluster_outbox_events WHERE " + pred

	require.Equal(t, 1, countAsTenant(t, conn, tenantA, all))
	require.Equal(t, 1, countAsTenant(t, conn, tenantB, all))
	assertUnsetTenantCountBlocked(t, conn, all)

	tx, err := conn.Begin()
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()
	_, err = tx.Exec("SET LOCAL ROLE " + metaRelayRole)
	require.NoError(t, err)
	var relayCount int
	require.NoError(t, tx.QueryRow(all).Scan(&relayCount))
	require.Equal(t, 2, relayCount)
	_, err = tx.Exec("UPDATE kubernetes_workload_provisioning.cluster_outbox_events SET published_at = now() WHERE " + pred)
	require.Error(t, err)
}

func countAsTenant(t *testing.T, conn *sql.DB, tenant, query string) int {
	t.Helper()
	tx, err := conn.Begin()
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()
	_, err = tx.Exec("SET LOCAL ROLE " + metaAppRole)
	require.NoError(t, err)
	_, err = tx.Exec(metaTenantGUC, tenant)
	require.NoError(t, err)
	var n int
	require.NoError(t, tx.QueryRow(query).Scan(&n))
	return n
}

func assertUnsetTenantCountBlocked(t *testing.T, conn *sql.DB, query string) {
	t.Helper()
	tx, err := conn.Begin()
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()
	_, err = tx.Exec("SET LOCAL ROLE " + metaAppRole)
	require.NoError(t, err)
	_, err = tx.Exec(metaTenantGUC, "")
	require.NoError(t, err)
	var n int
	err = tx.QueryRow(query).Scan(&n)
	if err == nil {
		require.Equal(t, 0, n)
		return
	}
	var pqErr *pq.Error
	require.ErrorAs(t, err, &pqErr)
	require.Contains(t, []string{"22023", "42704"}, string(pqErr.Code))
}

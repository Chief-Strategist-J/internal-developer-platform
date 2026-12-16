// Package tests verifies the Postgres cluster registry: tenant row-level security, unregister and the cluster.registered outbox row.
package tests

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"testing"
	"time"

	_ "github.com/lib/pq"
	"github.com/stretchr/testify/require"

	"internal-developer-platform/src/features/self-service-provisioning/internal/contracts"
	"internal-developer-platform/src/features/self-service-provisioning/internal/infrastructure/adapters"
	"internal-developer-platform/src/infra/db"
)

const (
	registryAppRole   = "svc_self_service_provisioning"
	registryRelayRole = "cdc_self_service_provisioning"
	registryTenantGUC = "SELECT set_config('app.current_tenant_id', $1, true)"
)

func registryEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func openRegistryDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=disable connect_timeout=3",
		registryEnv("DB_HOST", "127.0.0.1"), registryEnv("DB_PORT", "5432"), registryEnv("DB_USER", "postgres"),
		registryEnv("DB_PASSWORD", "postgres_dev_password_123"), registryEnv("DB_NAME", "idp_db"))
	conn, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Skipf("database unavailable: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err = conn.PingContext(ctx); err != nil {
		t.Skipf("database not reachable: %v", err)
	}
	return conn
}

func registryCount(t *testing.T, conn *sql.DB, role, tenant, query string) int {
	t.Helper()
	tx, err := conn.Begin()
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()
	_, err = tx.Exec("SET LOCAL ROLE " + role)
	require.NoError(t, err)
	_, err = tx.Exec(registryTenantGUC, tenant)
	require.NoError(t, err)
	var n int
	require.NoError(t, tx.QueryRow(query).Scan(&n))
	return n
}

func TestClusterRegistryRowLevelSecurityLive(t *testing.T) {
	conn := openRegistryDB(t)
	defer conn.Close()
	reg := adapters.NewPostgresClusterRegistryAdapter(conn)
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	tenantA, tenantB, clusterID := "reg-a-"+suffix, "reg-b-"+suffix, "reg-cluster-"+suffix
	t.Cleanup(func() {
		_, _ = conn.Exec("DELETE FROM self_service_provisioning.registered_clusters WHERE cluster_id = $1", clusterID)
		_, _ = conn.Exec("DELETE FROM self_service_provisioning.outbox WHERE aggregate_id = $1", clusterID)
	})
	now := time.Now().UTC()
	rec := contracts.ClusterRecord{Version: 1, CreatedAt: now, UpdatedAt: now}
	rec.Spec.ClusterID, rec.Spec.ProjectID, rec.Spec.Location = clusterID, tenantA, "us-central1"
	rec.Status = "READY"

	ctxA := db.WithScope(context.Background(), db.Scope{TenantID: tenantA})
	ctxB := db.WithScope(context.Background(), db.Scope{TenantID: tenantB})
	ctxP := db.WithScope(context.Background(), db.Scope{TenantID: tenantB, Platform: true})

	require.NoError(t, reg.SaveCluster(ctxA, rec))
	require.Error(t, reg.SaveCluster(ctxB, rec), "tenant B must not register a cluster for project A")

	_, err := reg.GetCluster(ctxB, clusterID)
	require.Error(t, err, "tenant B must not read A's cluster")
	got, err := reg.GetCluster(ctxA, clusterID)
	require.NoError(t, err)
	require.Equal(t, tenantA, got.Spec.ProjectID)
	got, err = reg.GetCluster(ctxP, clusterID)
	require.NoError(t, err)
	require.NotNil(t, got)
	_, err = reg.GetCluster(context.Background(), clusterID)
	require.Error(t, err, "missing scope fails closed")

	table := "SELECT count(*) FROM self_service_provisioning.registered_clusters WHERE cluster_id = '" + clusterID + "'"
	require.Equal(t, 0, registryCount(t, conn, registryAppRole, tenantB, table))
	require.Equal(t, 1, registryCount(t, conn, registryAppRole, tenantA, table))

	outbox := "SELECT count(*) FROM self_service_provisioning.outbox WHERE aggregate_id = '" + clusterID + "' AND event_type = '" + contracts.EventTypeClusterRegistered + "'"
	require.Equal(t, 0, registryCount(t, conn, registryAppRole, tenantB, outbox))
	require.Equal(t, 1, registryCount(t, conn, registryAppRole, tenantA, outbox))
	require.Equal(t, 1, registryCount(t, conn, registryRelayRole, "", outbox), "relay role reads across tenants")

	require.Error(t, reg.UnregisterCluster(ctxB, clusterID))
	require.NoError(t, reg.UnregisterCluster(ctxA, clusterID))
	_, err = reg.GetCluster(ctxA, clusterID)
	require.Error(t, err, "unregistered cluster is not visible")
}

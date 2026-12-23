/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CLUSTER SERVEMUX COEXISTENCE TEST (V.3 role 14)

 1. Role:
    - Verifies zero Go 1.22+ http.ServeMux route conflicts when mounting both SelfServiceProvisioningModule
    and WorkloadModule onto the same ServeMux, and verifies registered cluster bridging across modules.
 2. Invariants:
    - Zero panics on dual registration; /api/v1/clusters, /api/v1/clusters/posture, and /api/v1/clusters/{clusterId}
    all dispatch cleanly.
*/
package app

import (
	"context"
	"database/sql"

	"fmt"

	"os"
	"strconv"
	"testing"
	"time"

	_ "github.com/lib/pq"
)

func coexistenceEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

var coexClusterID = "coex-gke-" + strconv.FormatInt(time.Now().UnixNano(), 36)

func openCoexistenceDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=disable connect_timeout=3",
		coexistenceEnv("DB_HOST", "127.0.0.1"), coexistenceEnv("DB_PORT", "5432"), coexistenceEnv("DB_USER", "postgres"),
		coexistenceEnv("DB_PASSWORD", "postgres_dev_password_123"), coexistenceEnv("DB_NAME", "idp_db"))
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Skipf("skipping cluster coexistence test: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err = db.PingContext(ctx); err != nil {
		t.Skipf("skipping cluster coexistence test: database not reachable: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.Exec("DELETE FROM self_service_provisioning.registered_clusters WHERE cluster_id = $1", coexClusterID)
		_, _ = db.Exec("DELETE FROM self_service_provisioning.outbox WHERE aggregate_id = $1", coexClusterID)
		_ = db.Close()
	})
	return db
}

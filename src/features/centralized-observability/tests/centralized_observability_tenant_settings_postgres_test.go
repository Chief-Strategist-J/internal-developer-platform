package tests

import (
	"context"
	"database/sql"
	"os"
	"testing"

	"github.com/google/uuid"
	_ "github.com/lib/pq"
	"github.com/stretchr/testify/require"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	"internal-developer-platform/src/features/centralized-observability/internal/infrastructure/adapters"
)

func TestTenantSettingsAreVersionedAndTenantScoped(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL not set")
	}
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	ctx, tenant := context.Background(), "tenant-settings-"+uuid.NewString()
	store := adapters.NewOperationsPostgresAdapter(db)

	unset, err := store.CheckDefaults(ctx, tenant)
	require.NoError(t, err)
	require.Zero(t, unset.Version)
	in := contracts.CheckDefaultsInput{PeriodSeconds: 30, TimeoutSeconds: 5, FailureThreshold: 3, SuccessThreshold: 1, TCPPort: 22}
	version, err := store.SaveCheckDefaults(ctx, tenant, in, 0, audited(tenant))
	require.NoError(t, err)
	require.EqualValues(t, 1, version)
	_, err = store.SaveCheckDefaults(ctx, tenant, in, 7, audited(tenant))
	require.Error(t, err)
	all, err := store.AllCheckDefaults(ctx, "tenant-settings", 1000)
	require.NoError(t, err)
	require.Contains(t, all, contracts.CheckDefaults{TenantID: tenant, CheckDefaultsInput: in, Version: 1})

	loki := "https://loki.example.invalid"
	_, err = store.SaveTelemetryAddresses(ctx, tenant, contracts.TelemetryAddressesInput{LokiURL: &loki}, 0, audited(tenant))
	require.NoError(t, err)
	got, err := store.TelemetryAddresses(ctx, tenant)
	require.NoError(t, err)
	require.Equal(t, loki, adapters.TenantAddress(got, "loki"))
	require.Empty(t, adapters.TenantAddress(got, "tempo"))
	other, err := store.TelemetryAddresses(ctx, tenant+"-other")
	require.NoError(t, err)
	require.Zero(t, other.Version)
}

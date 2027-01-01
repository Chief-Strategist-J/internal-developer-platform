package tests

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"internal-developer-platform/src/features/self-service-provisioning/internal/contracts"
	"internal-developer-platform/src/features/self-service-provisioning/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/self-service-provisioning/internal/service"
)

func TestChoiceListRefusesAnOldVersion(t *testing.T) {
	db := openDatabase(t)
	svc := service.NewChoiceListService(adapters.NewPostgresChoiceListAdapter(db))
	ctx, tenant := context.Background(), "tenant-choices-"+uniqueSuffix()
	t.Cleanup(func() {
		_, _ = db.Exec(`DELETE FROM self_service_provisioning.choice_lists WHERE tenant_id = $1`, tenant)
	})

	first, err := svc.Put(ctx, tenant, contracts.ChoiceList{Key: "regions", Values: []string{"a"}})
	require.NoError(t, err)
	_, err = svc.Put(ctx, tenant, contracts.ChoiceList{Key: "regions", Values: []string{"b"}})
	require.Error(t, err, "an existing list needs its version")
	second, err := svc.Put(ctx, tenant, contracts.ChoiceList{Key: "regions", Values: []string{"b"}, Version: first.Version})
	require.NoError(t, err)
	_, err = svc.Put(ctx, tenant, contracts.ChoiceList{Key: "regions", Values: []string{"c"}, Version: first.Version})
	require.Error(t, err, "the old version is refused")

	lists, err := svc.List(ctx, tenant)
	require.NoError(t, err)
	require.Len(t, lists, 1)
	require.Equal(t, []string{"b"}, lists[0].Values)
	require.Equal(t, second.Version, lists[0].Version)
}

package tests

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	catalogContracts "internal-developer-platform/src/features/service-catalog/internal/contracts"
	"internal-developer-platform/src/features/service-catalog/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/service-catalog/internal/service"
)

func TestPostgresServiceOwnerMovesOnceAndOnlyFromItsOwner(t *testing.T) {
	ctx, tenant := context.Background(), "tenant-own-"+strconv.FormatInt(time.Now().UnixNano(), 36)
	svc := service.NewServiceCatalogService(adapters.NewPostgresServiceCatalogAdapter(openDomainsDB(t)))
	_, err := svc.RegisterService(ctx, catalogContracts.RegisterServiceInput{ID: tenant, TenantID: tenant, Name: "web", Owner: "Derek@corp.io"})
	require.NoError(t, err)
	from := []string{"derek@corp.io"}
	owned, err := svc.ListServicesByOwner(ctx, tenant, from)
	require.NoError(t, err)
	require.Len(t, owned, 1)
	require.NoError(t, svc.ReassignServiceOwner(ctx, tenant, tenant, from, "leo@corp.io"))
	require.NoError(t, svc.ReassignServiceOwner(ctx, tenant, tenant, from, "leo@corp.io"))
	require.Error(t, svc.ReassignServiceOwner(ctx, tenant, tenant, from, "eve@corp.io"))
	owned, err = svc.ListServicesByOwner(ctx, tenant, from)
	require.NoError(t, err)
	require.Empty(t, owned)
}

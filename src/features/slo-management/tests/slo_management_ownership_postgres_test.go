package tests

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"internal-developer-platform/src/features/slo-management/internal/infrastructure/adapters"
)

func TestOwnedSLOs(t *testing.T) {
	db := openSLOManagementDB(t)
	repo := adapters.NewPostgresSLORepositoryAdapter(db)
	found, err := repo.ListOwned(context.Background(), "tenant-ownership-none", []string{"nobody@example.invalid"})
	require.NoError(t, err)
	require.Empty(t, found)
	err = repo.ReassignOwner(context.Background(), "tenant-ownership-none", "missing", []string{"nobody@example.invalid"}, "next@example.invalid")
	require.ErrorContains(t, err, "the owner changed")
}

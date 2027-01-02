package tests

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"internal-developer-platform/src/features/service-templates/internal/infrastructure/adapters"
)

func TestOwnedTemplates(t *testing.T) {
	db := openServiceTemplatesDB(t)
	repo := adapters.NewPostgresTemplateRepositoryAdapter(db)
	found, err := repo.ListOwned(context.Background(), "tenant-ownership-none", []string{"nobody@example.invalid"})
	require.NoError(t, err)
	require.Empty(t, found)
	err = repo.ReassignOwner(context.Background(), "tenant-ownership-none", "missing", []string{"nobody@example.invalid"}, "next@example.invalid")
	require.ErrorContains(t, err, "the owner changed")
}

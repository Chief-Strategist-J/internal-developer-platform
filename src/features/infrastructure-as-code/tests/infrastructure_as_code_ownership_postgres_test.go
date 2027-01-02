package tests

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"internal-developer-platform/src/features/infrastructure-as-code/internal/contracts"
	"internal-developer-platform/src/features/infrastructure-as-code/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/infrastructure-as-code/internal/infrastructure/ports"
	"internal-developer-platform/src/shared/types"
)

func TestSeededInfraProjectIsListedAndReassigned(t *testing.T) {
	repo := adapters.NewPostgresRepositoryAdapter(tfpOpenDB(t))
	ctx, now := context.Background(), time.Now().UTC()
	suffix := strconv.FormatInt(now.UnixNano(), 36)
	tenant, id := "tenant-own-"+suffix, "prj_"+suffix
	_, err := repo.CreateProject(ctx, contracts.InfrastructureProject{
		TenantID: tenant, ProjectID: id, Name: "owned-" + suffix, Slug: "owned-" + suffix,
		OwnerTeam: "Leaver@example.invalid", Status: "ACTIVE", Version: 1, CreatedAt: now, UpdatedAt: now,
	}, ports.ProgramOutboxEvent{ID: "evt_" + suffix, AggregateID: id, EventType: "iac.project.created", Payload: map[string]any{"projectId": id}})
	require.NoError(t, err)
	from := []string{"leaver@example.invalid"}

	found, err := repo.ListOwned(ctx, tenant, from)
	require.NoError(t, err)
	require.Equal(t, []types.OwnedRecord{{ID: id, Name: "owned-" + suffix}}, found)
	require.NoError(t, repo.ReassignOwner(ctx, tenant, id, from, "next@example.invalid"))

	found, err = repo.ListOwned(ctx, tenant, from)
	require.NoError(t, err)
	require.Empty(t, found)
	found, err = repo.ListOwned(ctx, tenant, []string{"next@example.invalid"})
	require.NoError(t, err)
	require.Len(t, found, 1)
}

func TestOwnedInfraProjects(t *testing.T) {
	repo := adapters.NewPostgresRepositoryAdapter(tfpOpenDB(t))
	found, err := repo.ListOwned(context.Background(), "tenant-ownership-none", []string{"nobody@example.invalid"})
	require.NoError(t, err)
	require.Empty(t, found)
	err = repo.ReassignOwner(context.Background(), "tenant-ownership-none", "missing", []string{"nobody@example.invalid"}, "next@example.invalid")
	require.ErrorContains(t, err, "the owner changed")
}

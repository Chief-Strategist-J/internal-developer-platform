package tests

import (
	"context"
	"database/sql"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"internal-developer-platform/src/features/service-templates/internal/contracts"
	"internal-developer-platform/src/features/service-templates/internal/infrastructure/adapters"
)

func TestPolicyConfig_ValidateNamesEveryMissingField(t *testing.T) {
	var domErr *contracts.DomainError
	require.ErrorAs(t, contracts.PolicySettings{}.Config(1).Validate(), &domErr)
	require.Equal(t, "ST-CFG-01", domErr.RuleID)
	require.Len(t, domErr.Fields, 17)
	require.NoError(t, testPolicyConfig().Validate())
}

func TestPolicySettings_StoreIsVersionedAndTenantScoped(t *testing.T) {
	db := openServiceTemplatesDB(t)
	var reg sql.NullString
	require.NoError(t, db.QueryRow(`SELECT to_regclass('service_templates.policy_settings')`).Scan(&reg))
	require.True(t, reg.Valid, "migration 20270102700000 is not applied")
	repo, ctx := adapters.NewPostgresTemplateRepositoryAdapter(db), context.Background()
	tenant := "tenant-policy-" + uuid.NewString()
	view, err := repo.PolicySettings(ctx, tenant)
	require.NoError(t, err)
	require.False(t, view.Configured)
	require.Nil(t, view.Settings)
	version, err := repo.SavePolicySettings(ctx, tenant, contracts.PolicySettings{DefaultTier: "first"}, 0)
	require.NoError(t, err)
	require.EqualValues(t, 1, version)
	_, err = repo.SavePolicySettings(ctx, tenant, contracts.PolicySettings{DefaultTier: "stale"}, 0)
	require.Error(t, err)
	version, err = repo.SavePolicySettings(ctx, tenant, contracts.PolicySettings{DefaultTier: "second"}, version)
	require.NoError(t, err)
	require.EqualValues(t, 2, version)
	view, err = repo.PolicySettings(ctx, tenant)
	require.NoError(t, err)
	require.Equal(t, "second", view.Settings.DefaultTier)
	other, err := repo.PolicySettings(ctx, tenant+"-other")
	require.NoError(t, err)
	require.False(t, other.Configured)
}

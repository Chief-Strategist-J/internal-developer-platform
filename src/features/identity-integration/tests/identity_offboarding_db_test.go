package tests

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"internal-developer-platform/src/features/identity-integration/internal/contracts"
	"internal-developer-platform/src/features/identity-integration/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/identity-integration/internal/service"
)

func TestPostgresOffboardingScheduleCancelThenRunNow(t *testing.T) {
	ctx, tenant := context.Background(), uniqueIdentityTenant("tenant-offboard")
	repo := adapters.NewPostgresRepositoryAdapter(openIdentityTestDB(t))
	user := contracts.IdentityUser{ID: tenant + "-u", PublicID: tenant + "-pu", TenantID: tenant, Issuer: "https://idp.test", Subject: "derek", Status: contracts.UserStatusActive}
	require.NoError(t, repo.SaveUser(ctx, user, 0, "", ""))
	svc := service.NewIdentityService(repo, nil, nil, nil, contracts.ServiceConfig{}).WithClock(time.Now)
	later := time.Now().Add(time.Hour)
	cmd := service.OffboardCommand{TenantID: tenant, Actor: "admin", UserID: user.ID,
		Request: contracts.OffboardingRequest{Mode: contracts.OffboardingAt, ExecuteAt: &later}}
	record, err := svc.ScheduleOffboarding(ctx, cmd)
	require.NoError(t, err)
	require.Equal(t, contracts.OffboardingScheduled, record.Status)
	_, err = svc.ScheduleOffboarding(ctx, cmd)
	require.ErrorContains(t, err, "already scheduled")
	require.NoError(t, svc.RunDueOffboardings(ctx))
	record, err = svc.CancelOffboarding(ctx, cmd, "stays", record.Version)
	require.NoError(t, err)
	require.Equal(t, contracts.OffboardingCancelled, record.Status)
	cmd.Request = contracts.OffboardingRequest{Mode: contracts.OffboardingNow}
	record, err = svc.ScheduleOffboarding(ctx, cmd)
	require.NoError(t, err)
	require.Equal(t, contracts.OffboardingCompleted, record.Status)
	left, err := repo.GetUserByID(ctx, tenant, user.ID)
	require.NoError(t, err)
	require.Equal(t, contracts.UserStatusSuspended, left.Status)
}

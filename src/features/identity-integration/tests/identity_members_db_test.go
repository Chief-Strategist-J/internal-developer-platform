package tests

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"internal-developer-platform/src/features/identity-integration/internal/contracts"
	"internal-developer-platform/src/features/identity-integration/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/identity-integration/internal/service"
)

func TestPostgresOwnPhotoNeedsTenantLimitAndRealImage(t *testing.T) {
	ctx, tenant := context.Background(), uniqueIdentityTenant("tenant-photo")
	repo := adapters.NewPostgresRepositoryAdapter(openIdentityTestDB(t))
	user := contracts.IdentityUser{ID: tenant + "-u", PublicID: tenant + "-pu", TenantID: tenant, Issuer: "https://idp.test", Subject: "alice", Status: contracts.UserStatusActive}
	require.NoError(t, repo.SaveUser(ctx, user, 0, "", ""))
	svc := service.NewIdentityService(repo, nil, nil, nil, contracts.ServiceConfig{})
	png := []byte("\x89PNG\r\n\x1a\nbody")
	require.ErrorContains(t, svc.SaveOwnPhoto(ctx, tenant, user.ID, png), "admin must set")
	limit := int64(len(png))
	_, err := svc.SaveMemberSettings(ctx, tenant, user.ID, contracts.MemberSettings{MaxPhotoBytes: &limit})
	require.NoError(t, err)
	_, err = svc.SaveMemberSettings(ctx, tenant, user.ID, contracts.MemberSettings{})
	require.ErrorContains(t, err, "changed since")
	require.Error(t, svc.SaveOwnPhoto(ctx, tenant, user.ID, []byte("<script></script>")[:limit]))
	require.Error(t, svc.SaveOwnPhoto(ctx, tenant, user.ID, append(png, 'x')))
	require.NoError(t, svc.SaveOwnPhoto(ctx, tenant, user.ID, png))
	photo, err := svc.OwnPhoto(ctx, tenant, user.ID)
	require.NoError(t, err)
	require.Equal(t, "image/png", photo.ContentType)
	members, err := svc.ListMembers(ctx, contracts.MemberFilter{TenantID: tenant, Principal: user.ID, Limit: 1})
	require.NoError(t, err)
	require.True(t, members[0].Self && members[0].PhotoUpdatedAt != nil)
	require.NoError(t, svc.DeleteOwnPhoto(ctx, tenant, user.ID))
}

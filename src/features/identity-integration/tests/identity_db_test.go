package tests

import (
	"context"
	"database/sql"
	"fmt"
	"github.com/stretchr/testify/require"
	"internal-developer-platform/src/features/identity-integration/internal/contracts"
	"internal-developer-platform/src/features/identity-integration/internal/infrastructure/adapters"
	"os"
	"strings"
	"testing"
	"time"

	_ "github.com/lib/pq"
)

func uniqueIdentityTenant(prefix string) string {
	return fmt.Sprintf("%s-%d", prefix, time.Now().UnixNano())
}

func openIdentityTestDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if dsn == "" {
		t.Skip("DATABASE_URL not set; identity-integration requires live Postgres")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatalf("sql.Open failed: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.Ping(); err != nil {
		t.Fatalf("postgres ping failed: %v", err)
	}
	return db
}

func TestPostgresRevokeSubjectSessionsReturnsLiveSessionsAgainOnRetry(t *testing.T) {
	ctx, tenant := context.Background(), uniqueIdentityTenant("tenant-signout")
	repo := adapters.NewPostgresRepositoryAdapter(openIdentityTestDB(t))
	user := contracts.IdentityUser{ID: tenant + "-u", PublicID: tenant + "-pu", TenantID: tenant, Issuer: "https://idp.test", Subject: "alice", Status: contracts.UserStatusActive}
	require.NoError(t, repo.SaveUser(ctx, user, 0, "", ""))
	session := contracts.IdentitySession{ID: tenant + "-s", PublicID: tenant + "-ps", TenantID: tenant, UserID: user.ID, Issuer: user.Issuer, Subject: user.Subject, ExpiresAt: time.Now().Add(time.Hour)}
	require.NoError(t, repo.SaveSession(ctx, session))
	req := contracts.RevokeSubjectSessionsRequest{TenantID: tenant, Issuer: user.Issuer, Subject: user.Subject, Reason: "test", RevokedAt: time.Now().UTC()}
	for range 2 {
		ids, err := repo.RevokeSubjectSessions(ctx, req)
		require.NoError(t, err)
		require.Equal(t, []string{session.ID}, ids)
	}
}

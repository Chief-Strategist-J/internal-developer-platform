package tests

import (
	"context"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"internal-developer-platform/src/features/role-based-access-control/internal/contracts"
	"io"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"internal-developer-platform/src/features/role-based-access-control/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/role-based-access-control/internal/service"
)

// Two services share one Redis, as two API copies do.
func TestRedisRevocationOnOneCopyClosesTheStreamOnAnother(t *testing.T) {
	addr := os.Getenv("REDIS_ADDR")
	if addr == "" {
		t.Skip("REDIS_ADDR is not set")
	}
	ctx := context.Background()
	first := service.NewRBACService(nil, adapters.NewRedisRevocationAdapter(addr, time.Second))
	second := service.NewRBACService(nil, adapters.NewRedisRevocationAdapter(addr, time.Second))
	subject := "stream-" + strconv.FormatInt(time.Now().UnixNano(), 36)
	second.TrackStreamingSession(subject+":s", subject, subject+":jti", io.NopCloser(strings.NewReader("")), time.Now().Add(time.Hour))
	if n := second.ReapExpiredStreamingSessions(ctx); n != 0 {
		t.Fatalf("closed %d live streams", n)
	}
	if err := first.RevokeSubject(ctx, subject); err != nil {
		t.Fatal(err)
	}
	if n := second.ReapExpiredStreamingSessions(ctx); n != 1 {
		t.Fatalf("closed %d streams, want 1", n)
	}
}

func TestSignOutRevokesTheOldSessionButNotTheNextSignIn(t *testing.T) {
	addr := os.Getenv("REDIS_ADDR")
	if addr == "" {
		t.Skip("REDIS_ADDR is not set")
	}
	ctx := context.Background()
	verifier := adapters.NewJWTTokenVerifierAdapter(uuid.NewString(), "")
	svc := service.NewRBACService(verifier, adapters.NewRedisRevocationAdapter(addr, time.Second))
	issue := func(jti string) string {
		token, err := svc.IssueApprovedToken(ctx, rbac.Subject{ID: "https://idp|alice", TenantID: "tenant-signout", JTI: jti, ExpiresAt: time.Now().Add(time.Minute)})
		require.NoError(t, err)
		return token
	}
	oldSession, newSession := uuid.NewString(), uuid.NewString()
	old := issue(oldSession)
	require.NoError(t, svc.RevokeSignedOutSessions(ctx, "tenant-signout", "https://idp|alice", []string{oldSession}, "test"))
	_, err := svc.AuthenticateToken(ctx, old)
	require.Error(t, err)
	_, err = svc.AuthenticateToken(ctx, issue(newSession))
	require.NoError(t, err)
}

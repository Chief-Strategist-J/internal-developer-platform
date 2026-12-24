package db_test

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"testing"

	_ "github.com/lib/pq"

	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/shared/types"
)

func TestPendingOperationIsVisibleOnlyToItsPrincipal(t *testing.T) {
	dsn := config.TestDatabaseURL()
	if dsn == "" {
		t.Skip("DATABASE_URL is not set")
	}
	pool, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	store, ctx := db.NewPostgresIdempotencyStore(pool), context.Background()
	scope := types.IdempotencyScope{PrincipalID: "owner-" + rand.Text(), RouteTpl: "/probe", Key: rand.Text(), Fingerprint: "f"}
	got, err := store.Acquire(ctx, scope, config.APIIdempotencyConfig{LeaseSeconds: 30, RetentionSeconds: 60})
	if err != nil {
		t.Fatal(err)
	}
	opID := "op_" + rand.Text()
	store.MarkPending(ctx, scope, got.Fence, opID)
	if state, _, err := store.FindOperation(ctx, scope.PrincipalID, opID); err != nil || state != "pending_confirmation" {
		t.Fatalf("owner sees %q, %v", state, err)
	}
	if _, _, err := store.FindOperation(ctx, "someone-else", opID); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("another principal got %v", err)
	}
}

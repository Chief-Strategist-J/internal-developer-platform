package db_test

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	_ "github.com/lib/pq"

	"internal-developer-platform/src/infra/db"
)

func TestExclusiveJobKeepsTheWholeSharedPool(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL not set")
	}
	open := func() *sql.DB {
		pool, err := sql.Open("postgres", url)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = pool.Close() })
		return pool
	}
	shared, locks := open(), open()
	shared.SetMaxOpenConns(1)
	db.SetLockPool(locks)
	t.Cleanup(func() { db.SetLockPool(nil) })
	ran := false
	db.NewExclusive(shared, t.Name()).Run(context.Background(), func(ctx context.Context) {
		ran = true
		ctx, cancel := context.WithTimeout(ctx, testAcquireWait)
		defer cancel()
		if err := shared.PingContext(ctx); err != nil {
			t.Errorf("the job could not get a connection while holding its lock: %v", err)
		}
	})
	if !ran {
		t.Fatal("job did not run")
	}
}

const testAcquireWait = 5 * time.Second

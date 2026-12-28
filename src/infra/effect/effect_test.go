package effect_test

import (
	"context"
	"database/sql"
	"testing"

	_ "github.com/lib/pq"

	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/effect"
)

func TestCommitMarksOnlyTransactionsThatWrote(t *testing.T) {
	dsn := config.TestDatabaseURL()
	if dsn == "" {
		t.Skip("DATABASE_URL is not set")
	}
	pool, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	for statement, wrote := range map[string]bool{"SELECT 1": false, "CREATE TEMP TABLE effect_probe (n int)": true} {
		marked := false
		ctx := effect.With(context.Background(), func() { marked = true })
		tx, err := pool.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			t.Fatal(err)
		}
		if err := effect.Commit(ctx, tx); err != nil || marked != wrote {
			t.Fatalf("%s: marked=%v err=%v", statement, marked, err)
		}
	}
}

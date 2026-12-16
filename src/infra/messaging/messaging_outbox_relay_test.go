package messaging

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"testing"

	_ "github.com/lib/pq"
)

type flakySink struct{ sent []string }

func (s *flakySink) Publish(_ context.Context, ev Event) error {
	if ev.ID == "bad" {
		return errors.New("broker refused")
	}
	s.sent = append(s.sent, ev.ID)
	return nil
}

func TestOutboxRelayMarksOnlyWhatTheBrokerAccepted(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL not set")
	}
	pool, err := sql.Open("postgres", url)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = pool.Close() }()
	pool.SetMaxOpenConns(1)
	ctx := context.Background()
	_, err = pool.ExecContext(ctx, `CREATE TEMP TABLE relay_probe (id text, sent boolean DEFAULT false);
		INSERT INTO relay_probe (id) VALUES ('bad'), ('good')`)
	if err != nil {
		t.Fatal(err)
	}
	sink := &flakySink{}
	relay := NewOutboxRelay(pool, sink, Outbox{
		Source: "probe", ReadScope: "SELECT 1", ResetScope: "SELECT 1",
		Select:      `SELECT id, 'tenant', 'created', id, '{}'::text, now() FROM relay_probe WHERE NOT sent ORDER BY id LIMIT $1`,
		TenantScope: `SELECT set_config('app.current_tenant_id', $1, true)`,
		Mark:        `UPDATE relay_probe SET sent = true WHERE $1 <> '' AND id = $2`,
	})
	if err := relay.Relay(ctx); err == nil {
		t.Fatal("expected the refused publish to be reported")
	}
	var queued string
	if err := pool.QueryRowContext(ctx, `SELECT string_agg(id, ',') FROM relay_probe WHERE NOT sent`).Scan(&queued); err != nil {
		t.Fatal(err)
	}
	if queued != "bad" || len(sink.sent) != 1 {
		t.Fatalf("queued=%q sent=%v", queued, sink.sent)
	}
}

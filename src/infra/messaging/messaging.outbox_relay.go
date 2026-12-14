/*
ALGORITHM & ARCHITECTURE BLUEPRINT: OUTBOX RELAY LIFECYCLE (I-85, X-05)

 1. Role:
    - Publishes a feature's unpublished outbox rows to the broker and marks them published.
    - The feature owns every statement; this file only runs them.
 2. Invariants:
    - A row that cannot be published stays queued and does not block the rows behind it.
    - One replica at a time (exclusive lock), at-least-once: a row is marked only after the broker accepts it.
    - ReadScope widens the read across tenants inside the transaction; ResetScope drops it before any write.
    - Zero inline comments below this header.
*/
package messaging

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
)

const (
	relayInterval = 5 * time.Second
	relayBatch    = 50
)

type Outbox struct {
	Source      string
	ReadScope   string
	Select      string
	ResetScope  string
	TenantScope string
	Mark        string
}

type Sink interface {
	Publish(ctx context.Context, ev Event) error
}

type OutboxRelay struct {
	pool      *sql.DB
	broker    Sink
	outbox    Outbox
	exclusive db.Exclusive
	cancel    context.CancelFunc
}

func NewOutboxRelay(pool *sql.DB, broker Sink, outbox Outbox) *OutboxRelay {
	return &OutboxRelay{pool: pool, broker: broker, outbox: outbox}
}

func (r *OutboxRelay) Name() string { return r.outbox.Source + "-outbox-relay" }

func (r *OutboxRelay) Ready() bool { return r.cancel != nil }

func (r *OutboxRelay) Start(ctx context.Context) error {
	runCtx, cancel := context.WithCancel(ctx)
	r.cancel = cancel
	r.exclusive = db.NewExclusive(r.pool, r.Name())
	instrument.Launch(runCtx, r.loop)
	return nil
}

func (r *OutboxRelay) Stop(context.Context) error {
	if r.cancel != nil {
		r.cancel()
	}
	return nil
}

func (r *OutboxRelay) loop(ctx context.Context) {
	ticker := time.NewTicker(relayInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			r.exclusive.Run(ctx, r.runOnce)
		}
	}
}

func (r *OutboxRelay) runOnce(ctx context.Context) {
	if err := r.Relay(ctx); err != nil {
		instrument.Log(ctx, observability.LogLevelWarn, "outbox relay failed",
			observability.String("relay", r.Name()), observability.String("error", err.Error()))
	}
}

func (r *OutboxRelay) Relay(ctx context.Context) error {
	events, err := r.pending(ctx)
	if err != nil {
		return err
	}
	var failed []error
	for _, ev := range events {
		if err := r.broker.Publish(ctx, ev); err != nil {
			failed = append(failed, err)
			continue
		}
		failed = append(failed, r.mark(ctx, ev))
	}
	return errors.Join(failed...)
}

func (r *OutboxRelay) inTx(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := r.pool.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err = fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *OutboxRelay) pending(ctx context.Context) ([]Event, error) {
	var out []Event
	err := r.inTx(ctx, func(tx *sql.Tx) (err error) {
		if _, err = tx.ExecContext(ctx, r.outbox.ReadScope); err != nil {
			return err
		}
		if out, err = r.scan(ctx, tx); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, r.outbox.ResetScope)
		return err
	})
	return out, err
}

func (r *OutboxRelay) scan(ctx context.Context, tx *sql.Tx) ([]Event, error) {
	rows, err := tx.QueryContext(ctx, r.outbox.Select, relayBatch)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []Event
	for rows.Next() {
		ev := Event{Source: r.outbox.Source}
		var data []byte
		if err := rows.Scan(&ev.ID, &ev.TenantID, &ev.Type, &ev.Subject, &data, &ev.Time); err != nil {
			return nil, err
		}
		ev.Data = json.RawMessage(data)
		out = append(out, ev)
	}
	return out, rows.Err()
}

func (r *OutboxRelay) mark(ctx context.Context, ev Event) error {
	return r.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, r.outbox.TenantScope, ev.TenantID); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, r.outbox.Mark, ev.TenantID, ev.ID)
		return err
	})
}

/*
ALGORITHM & ARCHITECTURE BLUEPRINT: OUTBOX RELAY LIFECYCLE (I-85, X-05)

 1. Role:
    - Publishes a feature's unpublished outbox rows to the broker and marks them published.
    - The feature owns every statement; this file only runs them.
    - A Select may return a seventh column, the trace headers JSON, to continue the writer's trace (OB-51).
 2. Invariants:
    - A row that cannot be published stays queued and does not block the rows behind it.
    - One replica at a time (exclusive lock), at-least-once: a row is marked only after the broker accepts it; failed rows go to the back of the queue.
    - ReadScope widens the read across tenants inside the transaction; ResetScope drops it before any write.
    - Zero inline comments below this header.
*/
package messaging

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"internal-developer-platform/src/infra/effect"
	"strconv"
	"time"

	"internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
)

type RelaySettings struct {
	Interval    time.Duration
	Batch       int
	MaxAttempts int
}

var relaySettings RelaySettings

func ConfigureRelay(settings RelaySettings) { relaySettings = settings }

const relayMaxAttemptsStatement = "SELECT set_config('app.outbox_max_attempts', $1, true)"

var errRelayUnconfigured = errors.New("outbox relay needs a positive interval and batch: call ConfigureRelay")

type Outbox struct {
	Source      string
	ReadScope   string
	Select      string
	ResetScope  string
	TenantScope string
	Mark        string
	Fail        string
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
	if relaySettings.Interval <= 0 || relaySettings.Batch <= 0 {
		return errRelayUnconfigured
	}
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
	ticker := time.NewTicker(relaySettings.Interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			r.tick(ctx)
		}
	}
}

func (r *OutboxRelay) tick(ctx context.Context) {
	_ = instrument.LinkedRootSpan(ctx, r.outbox.Source+".lifecycle.outbox_relay.run", nil, func(ctx context.Context) (failed error) {
		r.exclusive.Run(ctx, func(ctx context.Context) { failed = r.runOnce(ctx) })
		return failed
	})
}

func (r *OutboxRelay) runOnce(ctx context.Context) error {
	err := r.Relay(ctx)
	if err != nil {
		instrument.Log(ctx, observability.LogLevelWarn, "outbox relay failed",
			observability.String("relay", r.Name()), observability.String("error", err.Error()))
	}
	return err
}

func publishTraced(ctx context.Context, ev Event, publish func(context.Context, Event) error) error {
	return instrument.ProducerSpan(instrument.ExtractMap(ctx, ev.carrier), "publish "+ev.Type, func(ctx context.Context) error {
		carrier := map[string]string{}
		instrument.InjectMap(ctx, carrier)
		ev.Traceparent = carrier["traceparent"]
		return publish(ctx, ev)
	})
}

func decodeCarrier(headers []byte) map[string]string {
	var carrier map[string]string
	if json.Unmarshal(headers, &carrier) != nil {
		return nil
	}
	return carrier
}

func (r *OutboxRelay) Relay(ctx context.Context) error {
	if relaySettings.Batch <= 0 {
		return errRelayUnconfigured
	}
	events, err := r.pending(ctx)
	if err != nil {
		return err
	}
	var failed []error
	for _, ev := range events {
		instrument.AddLink(ctx, ev.carrier)
		if err := publishTraced(ctx, ev, r.broker.Publish); err != nil {
			failed = append(failed, err, r.fail(ctx, ev))
			continue
		}
		failed = append(failed, r.update(ctx, r.outbox.Mark, ev))
	}
	return errors.Join(failed...)
}

func (r *OutboxRelay) inTx(ctx context.Context, fn func(*sql.Tx) error) error {
	stmts, err := db.SessionTimeoutStatements()
	if err != nil {
		return err
	}
	tx, err := r.pool.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, stmt := range stmts {
		if _, err = tx.ExecContext(ctx, stmt); err != nil {
			return err
		}
	}
	if err = fn(tx); err != nil {
		return err
	}
	return effect.Commit(ctx, tx)
}

func (r *OutboxRelay) pending(ctx context.Context) ([]Event, error) {
	var out []Event
	err := r.inTx(ctx, func(tx *sql.Tx) (err error) {
		if _, err = tx.ExecContext(ctx, r.outbox.ReadScope); err != nil {
			return err
		}
		if relaySettings.MaxAttempts > 0 {
			if _, err = tx.ExecContext(ctx, relayMaxAttemptsStatement, strconv.Itoa(relaySettings.MaxAttempts)); err != nil {
				return err
			}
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
	rows, err := tx.QueryContext(ctx, r.outbox.Select, relaySettings.Batch)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	columns, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	var out []Event
	for rows.Next() {
		ev := Event{Source: r.outbox.Source}
		var data, headers []byte
		dest := []any{&ev.ID, &ev.TenantID, &ev.Type, &ev.Subject, &data, &ev.Time, &headers}
		if err := rows.Scan(dest[:min(len(columns), len(dest))]...); err != nil {
			return nil, err
		}
		ev.carrier = decodeCarrier(headers)
		ev.Data = json.RawMessage(data)
		out = append(out, ev)
	}
	return out, rows.Err()
}

func (r *OutboxRelay) fail(ctx context.Context, ev Event) error {
	var attempts int
	err := r.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, r.outbox.TenantScope, ev.TenantID); err != nil {
			return err
		}
		rows, err := tx.QueryContext(ctx, r.outbox.Fail, ev.TenantID, ev.ID)
		if err != nil {
			return err
		}
		defer func() { _ = rows.Close() }()
		if rows.Next() {
			if err := rows.Scan(&attempts); err != nil {
				return err
			}
		}
		return rows.Err()
	})
	if err == nil && relaySettings.MaxAttempts > 0 && attempts >= relaySettings.MaxAttempts {
		instrument.Log(ctx, observability.LogLevelError, "outbox event set aside after max attempts",
			observability.String("relay", r.Name()), observability.String("event_id", ev.ID), observability.String("attempts", strconv.Itoa(attempts)))
	}
	return err
}

func (r *OutboxRelay) update(ctx context.Context, statement string, ev Event) error {
	return r.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, r.outbox.TenantScope, ev.TenantID); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, statement, ev.TenantID, ev.ID)
		return err
	})
}

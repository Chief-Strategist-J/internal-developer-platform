/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SERVER LOG STORE (V.3 role 07)

 1. Role:
    - Keeps the temporary copy of server logs; every read and write but the server walk is scoped to one tenant.
*/
package adapters

import (
	"context"
	"database/sql"
	"time"

	"internal-developer-platform/src/features/server-deployment/internal/contracts"
	"internal-developer-platform/src/features/server-deployment/internal/infrastructure/queries"
)

func (p *PostgresStore) LogServers(ctx context.Context, afterKey string, limit int) ([]contracts.LogServer, error) {
	tx, err := p.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, storeError(err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err = tx.ExecContext(ctx, queries.PlatformReadScope); err != nil {
		return nil, storeError(err)
	}
	rows, err := tx.QueryContext(ctx, queries.SelectLogServers, afterKey, limit)
	if err != nil {
		return nil, storeError(err)
	}
	defer func() { _ = rows.Close() }()
	out := []contracts.LogServer{}
	for rows.Next() {
		var s contracts.LogServer
		if err = rows.Scan(&s.TenantID, &s.ID); err != nil {
			return nil, storeError(err)
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (p *PostgresStore) LastLogTimes(ctx context.Context, t, serverID string) (map[contracts.LogStream]time.Time, error) {
	out := map[contracts.LogStream]time.Time{}
	err := p.tx(ctx, t, "last_log_times", func(ctx context.Context, tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, queries.SelectLastLogs, t, serverID)
		if err != nil {
			return err
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var stream contracts.LogStream
			var at time.Time
			if err = rows.Scan(&stream.Source, &stream.Stderr, &at); err != nil {
				return err
			}
			out[stream] = at
		}
		return rows.Err()
	})
	return out, err
}

func (p *PostgresStore) InsertLogs(ctx context.Context, t, serverID string, lines []contracts.LogLine) error {
	return p.tx(ctx, t, "insert_logs", func(ctx context.Context, tx *sql.Tx) error {
		stmt, err := tx.PrepareContext(ctx, queries.InsertLog)
		if err != nil {
			return err
		}
		defer func() { _ = stmt.Close() }()
		for _, l := range lines {
			if _, err = stmt.ExecContext(ctx, t, serverID, l.Source, l.At, l.Line, l.Stderr); err != nil {
				return err
			}
		}
		return nil
	})
}

func (p *PostgresStore) PurgeLogs(ctx context.Context, t, serverID string, before time.Time) error {
	return p.tx(ctx, t, "purge_logs", func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, queries.PurgeLogs, t, serverID, before)
		return err
	})
}

func (p *PostgresStore) Logs(ctx context.Context, t, serverID string, q contracts.LogQuery) ([]contracts.LogLine, error) {
	return list(ctx, p, t, "list_logs", scanLog, queries.SelectLogs, t, serverID, q.Since, q.Source, q.Text, q.Before, q.Limit)
}

func scanLog(row scanner) (l contracts.LogLine, err error) {
	err = row.Scan(&l.ID, &l.Source, &l.At, &l.Line)
	return l, err
}

func (p *PostgresStore) LogHours(ctx context.Context, t, serverID string, since time.Time) ([]contracts.LogHour, error) {
	return list(ctx, p, t, "list_log_hours", scanLogHour, queries.SelectLogHours, t, serverID, since, contracts.LogErrorPattern)
}

func (p *PostgresStore) LogErrors(ctx context.Context, t, serverID string, q contracts.LogSummaryQuery) ([]contracts.LogError, error) {
	return list(ctx, p, t, "list_log_errors", scanLogError, queries.SelectLogErrors, t, serverID, q.Since, contracts.LogErrorPattern, q.Limit)
}

func scanLogHour(row scanner) (h contracts.LogHour, err error) {
	err = row.Scan(&h.Source, &h.Hour, &h.Lines, &h.Errors)
	return h, err
}

func scanLogError(row scanner) (e contracts.LogError, err error) {
	err = row.Scan(&e.Source, &e.Pattern, &e.Count, &e.FirstSeen, &e.LastSeen, &e.Groups)
	return e, err
}

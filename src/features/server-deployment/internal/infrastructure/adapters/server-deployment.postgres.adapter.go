/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SERVER DEPLOYMENT POSTGRES ADAPTER (V.3 role 11)

 1. Role:
    - Implements ports.Store in tenant scoped transactions; a state change and its audit event commit together.
*/
package adapters

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/lib/pq"

	"internal-developer-platform/src/features/server-deployment/internal/contracts"
	"internal-developer-platform/src/features/server-deployment/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/effect"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

const (
	pgUniqueViolation     = "23505"
	pgForeignKeyViolation = "23503"
)

type PostgresStore struct{ db *sql.DB }

func NewPostgresStore(conn *sql.DB) *PostgresStore { return &PostgresStore{db: conn} }

type scanner interface{ Scan(...any) error }

func (p *PostgresStore) tx(ctx context.Context, tenantID, op string, fn func(context.Context, *sql.Tx) error) error {
	return instrument.ClientSpan(ctx, contracts.FeatureName+".store."+op, func(ctx context.Context) error {
		tx, err := db.BeginFeatureTx(ctx, p.db, db.FeatureTxScope{Schema: contracts.DBSchema, Role: contracts.DBRole, TenantID: tenantID})
		if err != nil {
			return sharedErrors.NewDownstreamUnavailableError("server deployment store is unavailable")
		}
		defer func() { _ = tx.Rollback() }()
		if err = fn(ctx, tx); err != nil {
			return storeError(err)
		}
		if err = effect.Commit(ctx, tx); err != nil {
			return sharedErrors.NewDownstreamUnavailableError("server deployment store could not be written")
		}
		return nil
	})
}

func storeError(err error) error {
	if _, ok := sharedErrors.AsApplicationError(err); ok {
		return err
	}
	if errors.Is(err, sql.ErrNoRows) {
		return sharedErrors.NewNotFoundError("resource not found")
	}
	var pqErr *pq.Error
	if errors.As(err, &pqErr) {
		switch pqErr.Code {
		case pgUniqueViolation:
			return sharedErrors.NewConflictError("the name or hostname is already used on this server, or a deployment is already running")
		case pgForeignKeyViolation:
			return sharedErrors.NewConflictError("remove the applications of this server first")
		}
	}
	return sharedErrors.NewDownstreamUnavailableError("server deployment store is unavailable")
}

func outbox(ctx context.Context, tx *sql.Tx, tenantID string, e contracts.Event) error {
	id, err := contracts.NewID("evt_")
	if err != nil {
		return err
	}
	payload, err := json.Marshal(map[string]string{"actorId": e.ActorID, "aggregateId": e.AggregateID})
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, queries.InsertOutbox, tenantID, id, e.AggregateType, e.AggregateID, e.Type, string(payload))
	return err
}

func (p *PostgresStore) change(ctx context.Context, tenantID, op string, e contracts.Event, query string, args ...any) error {
	return p.tx(ctx, tenantID, op, func(ctx context.Context, tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, query, args...)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			return sharedErrors.NewConflictError("the resource is missing or a deployment is running")
		}
		return outbox(ctx, tx, tenantID, e)
	})
}

func list[T any](ctx context.Context, p *PostgresStore, tenantID, op string, scan func(scanner) (T, error), query string, args ...any) ([]T, error) {
	out := []T{}
	err := p.tx(ctx, tenantID, op, func(ctx context.Context, tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, query, args...)
		if err != nil {
			return err
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			v, err := scan(rows)
			if err != nil {
				return err
			}
			out = append(out, v)
		}
		return rows.Err()
	})
	return out, err
}

func one[T any](ctx context.Context, p *PostgresStore, tenantID, op string, scan func(scanner) (T, error), query string, args ...any) (T, error) {
	var out T
	err := p.tx(ctx, tenantID, op, func(ctx context.Context, tx *sql.Tx) (err error) {
		out, err = scan(tx.QueryRowContext(ctx, query, args...))
		return err
	})
	return out, err
}

func scanServer(row scanner) (s contracts.Server, err error) {
	err = row.Scan(&s.TenantID, &s.ID, &s.Name, &s.Host, &s.Port, &s.User, &s.HostKey, &s.Fingerprint, &s.Trusted, &s.CreatedAt, &s.WebServer, &s.ActiveWeb, &s.Kubernetes)
	return s, err
}

func scanApp(row scanner) (a contracts.App, err error) {
	err = row.Scan(&a.TenantID, &a.ID, &a.ServerID, &a.Name, &a.RepositoryID, &a.Dockerfile, &a.ContainerPort, &a.Hostname, &a.CreatedAt,
		&a.CertExpiresAt, &a.CertError, &a.DNS.Provider, &a.DNS.Zone, &a.DNS.ConnectionID, &a.DNS.Type, &a.DNS.Value, &a.Status, &a.LiveCommit, &a.ServerHost, &a.ActiveWeb, &a.LivePort, &a.Runtime)
	return a, err
}

func scanRelease(row scanner) (r contracts.Release, err error) {
	err = row.Scan(&r.TenantID, &r.ID, &r.AppID, &r.CommitSHA, &r.Image, &r.Reuse, &r.HostPort, &r.Status, &r.Failure, &r.CreatedAt, &r.Source, &r.RunID, &r.Runtime, &r.ImageRef, &r.Log)
	return r, err
}

func (p *PostgresStore) Servers(ctx context.Context, t string, limit int) ([]contracts.Server, error) {
	return list(ctx, p, t, "list_servers", scanServer, queries.SelectServers, t, limit)
}

func (p *PostgresStore) Server(ctx context.Context, t, id string) (contracts.Server, error) {
	return one(ctx, p, t, "get_server", scanServer, queries.SelectServer, t, id)
}

func (p *PostgresStore) InsertServer(ctx context.Context, s contracts.Server, e contracts.Event) error {
	return p.change(ctx, s.TenantID, "insert_server", e, queries.InsertServer, s.TenantID, s.ID, s.Name, s.Host, s.Port, s.User, s.HostKey, s.Fingerprint, s.Trusted, s.CreatedAt, s.WebServer, s.ActiveWeb, s.Kubernetes)
}

func (p *PostgresStore) TrustServer(ctx context.Context, t, id string, e contracts.Event) error {
	return p.change(ctx, t, "trust_server", e, queries.TrustServer, t, id)
}

func (p *PostgresStore) DeleteServer(ctx context.Context, t, id string, e contracts.Event) error {
	return p.change(ctx, t, "delete_server", e, queries.DeleteServer, t, id)
}

func (p *PostgresStore) Apps(ctx context.Context, t string, limit int) ([]contracts.App, error) {
	return list(ctx, p, t, "list_apps", scanApp, queries.SelectApps, t, limit)
}

func (p *PostgresStore) App(ctx context.Context, t, id string) (contracts.App, error) {
	return one(ctx, p, t, "get_app", scanApp, queries.SelectApp, t, id)
}

func insertRelease(ctx context.Context, tx *sql.Tx, r contracts.Release) error {
	_, err := tx.ExecContext(ctx, queries.InsertRelease, r.TenantID, r.ID, r.AppID, r.CommitSHA, r.Image, r.Reuse, r.HostPort, r.Status, r.Failure, r.CreatedAt, r.Source, r.RunID, r.Runtime, r.ImageRef)
	return err
}

func (p *PostgresStore) InsertApp(ctx context.Context, a contracts.App, r contracts.Release, e contracts.Event) error {
	return p.tx(ctx, a.TenantID, "insert_app", func(ctx context.Context, tx *sql.Tx) error {
		if err := idleServer(ctx, tx, queries.LockServer, a.TenantID, a.ServerID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, queries.InsertApp, a.TenantID, a.ID, a.ServerID, a.Name, a.RepositoryID, a.Dockerfile, a.ContainerPort, a.Hostname, a.CreatedAt); err != nil {
			return err
		}
		if err := insertRelease(ctx, tx, r); err != nil {
			return err
		}
		return outbox(ctx, tx, a.TenantID, e)
	})
}

func (p *PostgresStore) DeleteApp(ctx context.Context, t, id string, e contracts.Event) error {
	return p.change(ctx, t, "delete_app", e, queries.DeleteApp, t, id)
}

func (p *PostgresStore) Releases(ctx context.Context, t, appID string, limit int) ([]contracts.Release, error) {
	return list(ctx, p, t, "list_releases", scanRelease, queries.SelectReleases, t, appID, limit)
}

func (p *PostgresStore) Release(ctx context.Context, t, id string) (contracts.Release, error) {
	return one(ctx, p, t, "get_release", scanRelease, queries.SelectRelease, t, id)
}

func (p *PostgresStore) InsertRelease(ctx context.Context, r contracts.Release, e contracts.Event) error {
	return p.tx(ctx, r.TenantID, "insert_release", func(ctx context.Context, tx *sql.Tx) error {
		if err := idleServer(ctx, tx, queries.LockAppServer, r.TenantID, r.AppID); err != nil {
			return err
		}
		if err := insertRelease(ctx, tx, r); err != nil {
			return err
		}
		return outbox(ctx, tx, r.TenantID, e)
	})
}

func (p *PostgresStore) AppendLog(ctx context.Context, t, releaseID, chunk string, maxBytes int) error {
	return p.tx(ctx, t, "append_log", func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, queries.AppendLog, t, releaseID, chunk, maxBytes)
		return err
	})
}

func (p *PostgresStore) Promote(ctx context.Context, r contracts.Release, e contracts.Event) error {
	return p.tx(ctx, r.TenantID, "promote_release", func(ctx context.Context, tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, queries.SupersedeLive, r.TenantID, r.AppID); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, queries.PromoteRelease, r.TenantID, r.ID, r.HostPort, r.Runtime)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			return sharedErrors.NewConflictError("the deployment is no longer running")
		}
		return outbox(ctx, tx, r.TenantID, e)
	})
}

func (p *PostgresStore) Fail(ctx context.Context, r contracts.Release, e contracts.Event) error {
	return p.change(ctx, r.TenantID, "fail_release", e, queries.FailRelease, r.TenantID, r.ID, r.Failure)
}

func (p *PostgresStore) ExpireStale(ctx context.Context, t string, olderThan time.Duration) error {
	return p.tx(ctx, t, "expire_stale", func(ctx context.Context, tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, queries.ExpireStale, t, olderThan.Seconds()); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, queries.ExpireStaleSetups, t, olderThan.Seconds())
		return err
	})
}

func (p *PostgresStore) SetWebServer(ctx context.Context, t, id, web string, e contracts.Event) error {
	return p.change(ctx, t, "set_web_server", e, queries.SetWebServer, t, id, web)
}

func scanSetupRun(row scanner) (r contracts.SetupRun, err error) {
	err = row.Scan(&r.TenantID, &r.ID, &r.ServerID, &r.WebServer, &r.Status, &r.Failure, &r.CreatedAt, &r.InstallKubernetes, &r.Log)
	return r, err
}

func (p *PostgresStore) SetupRuns(ctx context.Context, t, serverID string, limit int) ([]contracts.SetupRun, error) {
	return list(ctx, p, t, "list_setup_runs", scanSetupRun, queries.SelectSetupRuns, t, serverID, limit)
}

func (p *PostgresStore) SetupRun(ctx context.Context, t, serverID, id string) (contracts.SetupRun, error) {
	return one(ctx, p, t, "get_setup_run", scanSetupRun, queries.SelectSetupRun, t, serverID, id)
}

func (p *PostgresStore) InsertSetupRun(ctx context.Context, r contracts.SetupRun, e contracts.Event) error {
	return p.tx(ctx, r.TenantID, "insert_setup_run", func(ctx context.Context, tx *sql.Tx) error {
		if err := idleServer(ctx, tx, queries.LockServer, r.TenantID, r.ServerID); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, queries.InsertSetupRun, r.TenantID, r.ID, r.ServerID, r.WebServer, r.Status, r.Failure, r.CreatedAt, r.InstallKubernetes)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			return sharedErrors.NewConflictError("wait for the running deployment to finish")
		}
		return outbox(ctx, tx, r.TenantID, e)
	})
}

func (p *PostgresStore) AppendSetupLog(ctx context.Context, t, runID, chunk string, maxBytes int) error {
	return p.tx(ctx, t, "append_setup_log", func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, queries.AppendSetupLog, t, runID, chunk, maxBytes)
		return err
	})
}

// FinishSetupRun records the outcome and, on success, the web server that now serves.
func (p *PostgresStore) FinishSetupRun(ctx context.Context, r contracts.SetupRun, e contracts.Event) error {
	return p.tx(ctx, r.TenantID, "finish_setup_run", func(ctx context.Context, tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, queries.FinishSetupRun, r.TenantID, r.ID, r.Status, r.Failure)
		if err != nil {
			return err
		}
		// An expired run must not activate a web server or publish an outcome.
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			return sharedErrors.NewConflictError("the setup run is no longer running")
		}
		if r.Status == contracts.SetupSucceeded {
			if _, err := tx.ExecContext(ctx, queries.SetActiveWeb, r.TenantID, r.ServerID, r.WebServer, r.InstallKubernetes); err != nil {
				return err
			}
		}
		return outbox(ctx, tx, r.TenantID, e)
	})
}

// LockSites serialises config changes of one server across replicas until release is called.
// shortcut: holds one pooled connection while SSH runs; size the pool above the number of concurrent setups.
func (p *PostgresStore) LockSites(ctx context.Context, t, serverID string) (func(), error) {
	tx, err := p.db.BeginTx(context.WithoutCancel(ctx), nil)
	if err != nil {
		return nil, sharedErrors.NewDownstreamUnavailableError("server deployment store is unavailable")
	}
	if _, err = tx.ExecContext(ctx, queries.LockSites, t, serverID); err != nil {
		_ = tx.Rollback()
		return nil, sharedErrors.NewConflictError("another change is writing this server's web server configuration")
	}
	return func() { _ = tx.Rollback() }, nil
}

func (p *PostgresStore) HasCertificates(ctx context.Context, t string) (bool, error) {
	return one(ctx, p, t, "has_certificates", func(row scanner) (found bool, err error) {
		err = row.Scan(&found)
		return found, err
	}, queries.HasCertificates, t)
}

func (p *PostgresStore) LiveSites(ctx context.Context, t, serverID string) ([]contracts.LiveSite, error) {
	return list(ctx, p, t, "list_live_sites", func(row scanner) (l contracts.LiveSite, err error) {
		err = row.Scan(&l.AppID, &l.Hostname, &l.HostPort, &l.HasCert)
		return l, err
	}, queries.SelectLiveSites, t, serverID)
}

func (p *PostgresStore) SetCertificate(ctx context.Context, t, appID string, expires *time.Time, lastError string) error {
	return p.tx(ctx, t, "set_certificate", func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, queries.SetCertificate, t, appID, expires, lastError)
		return err
	})
}

func (p *PostgresStore) SetDNS(ctx context.Context, t, appID string, r contracts.DNSRecord, e contracts.Event) error {
	return p.change(ctx, t, "set_dns", e, queries.SetDNS, t, appID, r.Provider, r.Zone, r.ConnectionID, r.Type, r.Value)
}

// Audit records an intent before an effect on the server that changes no platform row.
func (p *PostgresStore) Audit(ctx context.Context, t string, e contracts.Event) error {
	return p.tx(ctx, t, "audit", func(ctx context.Context, tx *sql.Tx) error { return outbox(ctx, tx, t, e) })
}

func (p *PostgresStore) Settings(ctx context.Context, tenantID string) (o contracts.SettingOverrides, version int64, err error) {
	err = p.tx(ctx, tenantID, "settings", func(ctx context.Context, tx *sql.Tx) error {
		var raw []byte
		if e := tx.QueryRowContext(ctx, queries.SelectSettings, tenantID).Scan(&raw, &version); e != nil {
			if errors.Is(e, sql.ErrNoRows) {
				return nil
			}
			return e
		}
		return json.Unmarshal(raw, &o)
	})
	return o, version, err
}

// SaveSettings compares the version the caller read; version 0 means nothing was stored yet.
func (p *PostgresStore) SaveSettings(ctx context.Context, tenantID string, o contracts.SettingOverrides, version int64, e contracts.Event) error {
	raw, err := json.Marshal(o)
	if err != nil {
		return err
	}
	// lib/pq sends []byte as bytea, so jsonb takes a string.
	query, args := queries.InsertSettings, []any{tenantID, string(raw)}
	if version != 0 {
		query, args = queries.UpdateSettings, append(args, version)
	}
	return p.tx(ctx, tenantID, "save_settings", func(ctx context.Context, tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, query, args...)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			return sharedErrors.NewConflictError("the settings changed since they were loaded; reload and save again")
		}
		return outbox(ctx, tx, tenantID, e)
	})
}

// idleServer locks the server row and refuses while a setup run owns the server.
func idleServer(ctx context.Context, tx *sql.Tx, lock, tenantID, id string) error {
	var serverID string
	if err := tx.QueryRowContext(ctx, lock, tenantID, id).Scan(&serverID); err != nil {
		return err
	}
	var busy bool
	if err := tx.QueryRowContext(ctx, queries.SelectInSetup, tenantID, serverID).Scan(&busy); err != nil {
		return err
	}
	if busy {
		return sharedErrors.NewConflictError("wait for the running server setup to finish")
	}
	return nil
}

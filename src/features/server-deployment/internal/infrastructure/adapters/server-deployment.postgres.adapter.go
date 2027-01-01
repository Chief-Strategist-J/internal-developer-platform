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
	fields := map[string]string{"actorId": e.ActorID, "aggregateId": e.AggregateID}
	if e.Subject != "" {
		fields["subjectId"] = e.Subject
	}
	payload, err := json.Marshal(fields)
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
	err = row.Scan(&s.TenantID, &s.ID, &s.Name, &s.Host, &s.Port, &s.User, &s.HostKey, &s.Fingerprint, &s.Trusted, &s.CreatedAt, &s.WebServer, &s.ActiveWeb, &s.Kubernetes, &s.CollectLogs, &s.DiscoverOnTrust, &s.SetUpOnTrust)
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

func (p *PostgresStore) Servers(ctx context.Context, t, after string, limit int) ([]contracts.Server, error) {
	return list(ctx, p, t, "list_servers", scanServer, queries.SelectServers, t, after, limit)
}

func (p *PostgresStore) Server(ctx context.Context, t, id string) (contracts.Server, error) {
	return one(ctx, p, t, "get_server", scanServer, queries.SelectServer, t, id)
}

func (p *PostgresStore) InsertServer(ctx context.Context, s contracts.Server, e contracts.Event) error {
	return p.change(ctx, s.TenantID, "insert_server", e, queries.InsertServer, s.TenantID, s.ID, s.Name, s.Host, s.Port, s.User, s.HostKey, s.Fingerprint, s.Trusted, s.CreatedAt, s.WebServer, s.ActiveWeb, s.Kubernetes, s.CollectLogs, s.DiscoverOnTrust, s.SetUpOnTrust)
}

func (p *PostgresStore) TrustServer(ctx context.Context, t, id string, e contracts.Event) error {
	return p.change(ctx, t, "trust_server", e, queries.TrustServer, t, id)
}

func (p *PostgresStore) DeleteServer(ctx context.Context, t, id string, e contracts.Event) error {
	return p.change(ctx, t, "delete_server", e, queries.DeleteServer, t, id)
}

func (p *PostgresStore) Apps(ctx context.Context, t, after string, limit int) ([]contracts.App, error) {
	return list(ctx, p, t, "list_apps", scanApp, queries.SelectApps, t, after, limit)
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

func (p *PostgresStore) Releases(ctx context.Context, t, appID, after string, limit int) ([]contracts.Release, error) {
	return list(ctx, p, t, "list_releases", scanRelease, queries.SelectReleases, t, appID, after, limit)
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
		if _, err := tx.ExecContext(ctx, queries.ExpireStaleSetups, t, olderThan.Seconds()); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, queries.ExpireStaleDiscoveries, t, olderThan.Seconds()); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, queries.ExpireStalePlans, t, olderThan.Seconds())
		return err
	})
}

func (p *PostgresStore) UpdateServer(ctx context.Context, t, id, name, web string, collectLogs *bool, e contracts.Event) error {
	return p.change(ctx, t, "update_server", e, queries.RenameServer, t, id, name, web, collectLogs)
}

func scanSetupRun(row scanner) (r contracts.SetupRun, err error) {
	err = row.Scan(&r.TenantID, &r.ID, &r.ServerID, &r.WebServer, &r.Status, &r.Failure, &r.CreatedAt, &r.InstallKubernetes, &r.Log)
	return r, err
}

func (p *PostgresStore) SetupRuns(ctx context.Context, t, serverID, after string, limit int) ([]contracts.SetupRun, error) {
	return list(ctx, p, t, "list_setup_runs", scanSetupRun, queries.SelectSetupRuns, t, serverID, after, limit)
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

func (p *PostgresStore) InsertDiscovery(ctx context.Context, j contracts.DiscoveryJob, e contracts.Event) error {
	return p.tx(ctx, j.TenantID, "insert_discovery", func(ctx context.Context, tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, queries.InsertDiscovery, j.TenantID, j.ID, j.ServerID, j.Status, j.Failure, j.CreatedAt)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			return sharedErrors.NewConflictError("a discovery of this server is already running")
		}
		return outbox(ctx, tx, j.TenantID, e)
	})
}

func (p *PostgresStore) FinishDiscovery(ctx context.Context, j contracts.DiscoveryJob, e contracts.Event) error {
	sections, err := json.Marshal(j.Sections)
	if err != nil {
		return err
	}
	return p.tx(ctx, j.TenantID, "finish_discovery", func(ctx context.Context, tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, queries.FinishDiscovery, j.TenantID, j.ID, j.Status, j.Failure, string(sections))
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			return sharedErrors.NewConflictError("the discovery is no longer running")
		}
		return outbox(ctx, tx, j.TenantID, e)
	})
}

func (p *PostgresStore) Discovery(ctx context.Context, tenantID, serverID, id string) (contracts.DiscoveryJob, error) {
	return one(ctx, p, tenantID, "get_discovery", scanDiscovery, queries.SelectDiscovery, tenantID, serverID, id)
}

func (p *PostgresStore) LatestDiscovery(ctx context.Context, tenantID, serverID string) (contracts.DiscoveryJob, error) {
	return one(ctx, p, tenantID, "get_latest_discovery", scanDiscovery, queries.LatestDiscovery, tenantID, serverID)
}

func (p *PostgresStore) Discoveries(ctx context.Context, tenantID, serverID, after string, limit int) ([]contracts.DiscoveryJob, error) {
	return list(ctx, p, tenantID, "list_discoveries", scanDiscovery, queries.SelectDiscovered, tenantID, serverID, after, limit)
}

func scanDiscovery(row scanner) (j contracts.DiscoveryJob, err error) {
	var sections []byte
	if err = row.Scan(&j.TenantID, &j.ID, &j.ServerID, &j.Status, &j.Failure, &j.CreatedAt, &sections); err != nil {
		return j, err
	}
	j.CreatedAt = j.CreatedAt.UTC()
	err = json.Unmarshal(sections, &j.Sections)
	return j, err
}

func (p *PostgresStore) Activity(ctx context.Context, tenantID, serverID, after string, limit int) ([]contracts.Activity, error) {
	return list(ctx, p, tenantID, "list_activity", func(row scanner) (a contracts.Activity, err error) {
		err = row.Scan(&a.ID, &a.Type, &a.ActorID, &a.OccurredAt)
		a.OccurredAt = a.OccurredAt.UTC()
		return a, err
	}, queries.SelectActivity, tenantID, serverID, after, limit)
}

func (p *PostgresStore) Jobs(ctx context.Context, tenantID, after string, limit int) ([]contracts.Job, error) {
	return list(ctx, p, tenantID, "list_jobs", scanJob, queries.SelectJobs, tenantID, after, limit)
}

func (p *PostgresStore) Job(ctx context.Context, tenantID, id string) (contracts.Job, error) {
	return one(ctx, p, tenantID, "get_job", scanJob, queries.SelectJob, tenantID, id)
}

func (p *PostgresStore) JobLog(ctx context.Context, tenantID, id string) (contracts.RuntimeLog, error) {
	return one(ctx, p, tenantID, "get_job_log", func(row scanner) (l contracts.RuntimeLog, err error) {
		return l, row.Scan(&l.Log)
	}, queries.SelectJobLog, tenantID, id)
}

func scanJob(row scanner) (j contracts.Job, err error) {
	err = row.Scan(&j.ID, &j.Kind, &j.ResourceID, &j.Status, &j.Failure, &j.CreatedAt)
	j.CreatedAt = j.CreatedAt.UTC()
	return j, err
}

// guarded commits a conditional write with its event; no row means refused.
func (p *PostgresStore) guarded(ctx context.Context, tenantID, op string, refused error, e contracts.Event, query string, args ...any) error {
	return p.tx(ctx, tenantID, op, func(ctx context.Context, tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, query, args...)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			return refused
		}
		return outbox(ctx, tx, tenantID, e)
	})
}

func stale() error {
	return sharedErrors.NewPreconditionFailedError("the resource changed since it was read")
}

func scanIntegration(row scanner) (i contracts.Integration, err error) {
	var spec []byte
	if err = row.Scan(&i.Name, &i.Kind, &i.Monitors, &spec, &i.Version); err != nil {
		return i, err
	}
	return i, json.Unmarshal(spec, &i.Spec)
}

func (p *PostgresStore) Integrations(ctx context.Context, t, after string, limit int) ([]contracts.Integration, error) {
	return list(ctx, p, t, "list_integrations", scanIntegration, queries.SelectIntegrations, t, after, limit)
}

func (p *PostgresStore) Integration(ctx context.Context, t, name string) (contracts.Integration, error) {
	return one(ctx, p, t, "get_integration", scanIntegration, queries.SelectIntegration, t, name)
}

// SaveIntegration creates when the version is zero and otherwise updates that version.
func (p *PostgresStore) SaveIntegration(ctx context.Context, t string, i contracts.Integration, e contracts.Event) error {
	spec, err := json.Marshal(i.Spec)
	if err != nil {
		return err
	}
	if i.Version == 0 {
		return p.guarded(ctx, t, "create_integration", stale(), e, queries.InsertIntegration, t, i.Name, i.Kind, i.Monitors, string(spec))
	}
	return p.guarded(ctx, t, "update_integration", stale(), e, queries.UpdateIntegration, t, i.Name, i.Kind, i.Monitors, string(spec), i.Version)
}

func (p *PostgresStore) DeleteIntegration(ctx context.Context, t, name string, version int64, e contracts.Event) error {
	return p.guarded(ctx, t, "delete_integration", stale(), e, queries.DeleteIntegration, t, name, version)
}

func scanPlan(row scanner) (pl contracts.Plan, err error) {
	var items, warnings []byte
	if err = row.Scan(&pl.ID, &pl.ServerID, &pl.DiscoveryID, &pl.Status, &items, &warnings, &pl.Failure, &pl.ApprovedBy, &pl.Version, &pl.CreatedAt); err != nil {
		return pl, err
	}
	pl.CreatedAt = pl.CreatedAt.UTC()
	if err = json.Unmarshal(items, &pl.Items); err != nil {
		return pl, err
	}
	return pl, json.Unmarshal(warnings, &pl.Warnings)
}

func (p *PostgresStore) InsertPlan(ctx context.Context, t string, pl contracts.Plan, e contracts.Event) error {
	items, err := json.Marshal(pl.Items)
	if err != nil {
		return err
	}
	warnings, err := json.Marshal(pl.Warnings)
	if err != nil {
		return err
	}
	return p.change(ctx, t, "insert_plan", e, queries.InsertPlan, t, pl.ID, pl.ServerID, pl.DiscoveryID, pl.Status, string(items), string(warnings))
}

func (p *PostgresStore) Plan(ctx context.Context, t, id string) (contracts.Plan, error) {
	return one(ctx, p, t, "get_plan", scanPlan, queries.SelectPlan, t, id)
}

func (p *PostgresStore) Plans(ctx context.Context, t, after string, limit int) ([]contracts.Plan, error) {
	return list(ctx, p, t, "list_plans", scanPlan, queries.SelectPlans, t, after, limit)
}

func (p *PostgresStore) UpdatePlan(ctx context.Context, t string, pl contracts.Plan, e contracts.Event) error {
	items, err := json.Marshal(pl.Items)
	if err != nil {
		return err
	}
	return p.guarded(ctx, t, "update_plan", stale(), e, queries.UpdatePlan, t, pl.ID, pl.Status, string(items), pl.Failure, pl.ApprovedBy, pl.Version)
}

func scanComponent(row scanner) (c contracts.Component, err error) {
	var spec []byte
	if err = row.Scan(&c.ID, &c.ServerID, &c.PlanID, &c.Name, &c.Kind, &spec, &c.CreatedAt); err != nil {
		return c, err
	}
	c.CreatedAt = c.CreatedAt.UTC()
	return c, json.Unmarshal(spec, &c.Spec)
}

func (p *PostgresStore) Components(ctx context.Context, t, kind, after string, limit int) ([]contracts.Component, error) {
	return list(ctx, p, t, "list_components", scanComponent, queries.SelectComponents, t, kind, after, limit)
}

func (p *PostgresStore) Component(ctx context.Context, t, kind, id string) (contracts.Component, error) {
	return one(ctx, p, t, "get_component", scanComponent, queries.SelectComponent, t, kind, id)
}

func (p *PostgresStore) ServerComponents(ctx context.Context, t, serverID string) ([]contracts.Component, error) {
	return list(ctx, p, t, "list_server_components", scanComponent, queries.ServerComponents, t, serverID)
}

// SaveComponent records the outcome of a finished plan item.
func (p *PostgresStore) SaveComponent(ctx context.Context, t string, c contracts.Component, removed bool) error {
	spec, err := json.Marshal(c.Spec)
	if err != nil {
		return err
	}
	return p.tx(ctx, t, "save_component", func(ctx context.Context, tx *sql.Tx) error {
		if removed {
			_, err = tx.ExecContext(ctx, queries.DeleteComponent, t, c.ServerID, c.Name)
		} else {
			_, err = tx.ExecContext(ctx, queries.UpsertComponent, t, c.ID, c.ServerID, c.PlanID, c.Name, c.Kind, string(spec))
		}
		return err
	})
}

// AdoptComponent records an existing container, spending the enrollment token when one is given.
func (p *PostgresStore) AdoptComponent(ctx context.Context, t string, c contracts.Component, tokenHash string, e contracts.Event) error {
	spec, err := json.Marshal(c.Spec)
	if err != nil {
		return err
	}
	return p.tx(ctx, t, "adopt_component", func(ctx context.Context, tx *sql.Tx) error {
		if tokenHash != "" {
			res, err := tx.ExecContext(ctx, queries.ConsumeToken, t, tokenHash)
			if err != nil {
				return err
			}
			if n, err := res.RowsAffected(); err != nil || n == 0 {
				return sharedErrors.NewRuleViolationError("ENROLLMENT_TOKEN", "the token is unknown, used or expired")
			}
		}
		res, err := tx.ExecContext(ctx, queries.InsertComponent, t, c.ID, c.ServerID, c.PlanID, c.Name, c.Kind, string(spec))
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			return sharedErrors.NewConflictError("a component of this name is already on the server")
		}
		return outbox(ctx, tx, t, e)
	})
}

func (p *PostgresStore) RevokeComponent(ctx context.Context, t string, c contracts.Component, e contracts.Event) error {
	return p.change(ctx, t, "revoke_component", e, queries.DeleteComponent, t, c.ServerID, c.Name)
}

func (p *PostgresStore) InsertToken(ctx context.Context, t, id, serverID, hash string, expires time.Time, e contracts.Event) error {
	return p.change(ctx, t, "insert_token", e, queries.InsertToken, t, id, serverID, hash, expires)
}

// TokenServer names the server an unspent token was issued for.
func (p *PostgresStore) TokenServer(ctx context.Context, t, hash string) (serverID string, err error) {
	err = p.tx(ctx, t, "token_server", func(ctx context.Context, tx *sql.Tx) error {
		scanErr := tx.QueryRowContext(ctx, queries.SelectToken, t, hash).Scan(&serverID)
		if errors.Is(scanErr, sql.ErrNoRows) {
			return sharedErrors.NewRuleViolationError("ENROLLMENT_TOKEN", "the token is unknown, used or expired")
		}
		return scanErr
	})
	return serverID, err
}

func (p *PostgresStore) Checks(ctx context.Context, t, serverID, appID, after string, limit int) ([]contracts.HealthCheck, error) {
	return list(ctx, p, t, "list_checks", func(row scanner) (c contracts.HealthCheck, err error) {
		err = row.Scan(&c.ID, &c.ServerID, &c.ApplicationID, &c.Type, &c.Target, &c.PeriodSeconds, &c.TimeoutSeconds, &c.FailureThreshold, &c.SuccessThreshold, &c.CreatedAt)
		c.CreatedAt = c.CreatedAt.UTC()
		return c, err
	}, queries.SelectChecks, t, serverID, appID, after, limit)
}

func (p *PostgresStore) Disconnect(ctx context.Context, t, serverID string, e contracts.Event) error {
	return p.change(ctx, t, "disconnect", e, queries.UntrustServer, t, serverID)
}

func (p *PostgresStore) InsertCommand(ctx context.Context, t string, c contracts.RemoteCommand) error {
	return p.tx(ctx, t, "insert_command", func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, queries.InsertCommand, t, c.ID, c.ServerID, c.PlanID, c.Target, c.ActorID, c.Command, c.Succeeded, c.CreatedAt)
		return err
	})
}

func (p *PostgresStore) Commands(ctx context.Context, t, serverID, target, after string, limit int) ([]contracts.RemoteCommand, error) {
	return list(ctx, p, t, "list_commands", func(row scanner) (c contracts.RemoteCommand, err error) {
		err = row.Scan(&c.ID, &c.ServerID, &c.PlanID, &c.Target, &c.ActorID, &c.Command, &c.Succeeded, &c.CreatedAt)
		c.CreatedAt = c.CreatedAt.UTC()
		return c, err
	}, queries.SelectCommands, t, serverID, target, after, limit)
}

// Events reads audit events by aggregate type, subject or both.
func (p *PostgresStore) Events(ctx context.Context, t, aggregate, subject, after string, limit int) ([]contracts.Activity, error) {
	return list(ctx, p, t, "list_events", func(row scanner) (a contracts.Activity, err error) {
		err = row.Scan(&a.ID, &a.Type, &a.ActorID, &a.OccurredAt)
		a.OccurredAt = a.OccurredAt.UTC()
		return a, err
	}, queries.SelectEvents, t, aggregate, subject, after, limit)
}

func scanTenantCheck(row scanner) (c contracts.HealthCheck, err error) {
	err = row.Scan(&c.TenantID, &c.ID, &c.ServerID, &c.ApplicationID, &c.Type, &c.Target, &c.PeriodSeconds, &c.TimeoutSeconds, &c.FailureThreshold, &c.SuccessThreshold, &c.CreatedAt)
	c.CreatedAt = c.CreatedAt.UTC()
	return c, err
}

func (p *PostgresStore) InsertCheck(ctx context.Context, t string, c contracts.HealthCheck, e contracts.Event) error {
	return p.change(ctx, t, "insert_check", e, queries.InsertCheck, t, c.ID, c.ServerID, c.ApplicationID, c.Type, c.Target, c.PeriodSeconds, c.TimeoutSeconds, c.FailureThreshold, c.SuccessThreshold, c.CreatedAt)
}

func (p *PostgresStore) DeleteCheck(ctx context.Context, t, serverID, appID, id string, e contracts.Event) error {
	return p.guarded(ctx, t, "delete_check", sharedErrors.NewNotFoundError("health check not found"), e, queries.DeleteCheck, t, serverID, appID, id)
}

func (p *PostgresStore) Check(ctx context.Context, t, id string) (c contracts.HealthCheck, err error) {
	err = p.tx(ctx, t, "get_check", func(ctx context.Context, tx *sql.Tx) (e error) {
		c, e = scanTenantCheck(tx.QueryRowContext(ctx, queries.SelectCheck, t, id))
		return e
	})
	return c, err
}

func (p *PostgresStore) AllChecks(ctx context.Context, afterKey string, limit int) ([]contracts.HealthCheck, error) {
	out := []contracts.HealthCheck{}
	err := instrument.ClientSpan(ctx, contracts.FeatureName+".store.all_checks", func(ctx context.Context) error {
		tx, err := p.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
		if err != nil {
			return storeError(err)
		}
		defer func() { _ = tx.Rollback() }()
		if _, err = tx.ExecContext(ctx, queries.PlatformReadScope); err != nil {
			return storeError(err)
		}
		rows, err := tx.QueryContext(ctx, queries.SelectAllChecks, afterKey, limit)
		if err != nil {
			return storeError(err)
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			c, err := scanTenantCheck(rows)
			if err != nil {
				return storeError(err)
			}
			out = append(out, c)
		}
		return rows.Err()
	})
	return out, err
}

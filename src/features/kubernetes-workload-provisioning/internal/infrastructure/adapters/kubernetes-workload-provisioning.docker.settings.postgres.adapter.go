/*
ALGORITHM & ARCHITECTURE BLUEPRINT: POSTGRESQL DOCKER SETTINGS ADAPTER (V.3 role 11)

 1. Role:
    - Implements DockerSettingsStorePort over kubernetes_workload_provisioning.docker_settings (FORCE row level security, tenant GUC set by BeginFeatureTx).
 2. Invariants:
    - One row per tenant; NULL columns mean the server default applies.
    - Save and Delete are compare-and-swap on the stored version; zero affected rows is a stale If-Match (412); a concurrent first insert is also a 412.
    - Zero inline comments below this header.
*/
package adapters

import (
	"context"
	"database/sql"
	"errors"
	"internal-developer-platform/src/infra/effect"

	"github.com/lib/pq"
	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

type PostgresDockerSettingsAdapter struct {
	db *sql.DB
}

func NewPostgresDockerSettingsAdapter(conn *sql.DB) *PostgresDockerSettingsAdapter {
	return &PostgresDockerSettingsAdapter{db: conn}
}

func (a *PostgresDockerSettingsAdapter) begin(ctx context.Context, tenantID string) (*sql.Tx, error) {
	if tenantID == "" {
		return nil, sharedErrors.NewUnauthorizedError("tenant scope is required")
	}
	tx, err := db.BeginFeatureTx(ctx, a.db, db.FeatureTxScope{Schema: clusterDBSchema, Role: clusterDBRole, TenantID: tenantID})
	if err != nil {
		return nil, sharedErrors.NewDownstreamUnavailableError("docker settings store is unavailable")
	}
	return tx, nil
}

func dockerSettingsAttrs(op, tenantID string) []attribute.KeyValue {
	return []attribute.KeyValue{
		attribute.String(contracts.AttrDBSystem, contracts.DBSystemPostgres),
		attribute.String(contracts.AttrDBOperation, op),
		attribute.String("tenant.id", tenantID),
	}
}

func (a *PostgresDockerSettingsAdapter) Get(ctx context.Context, tenantID string) (*contracts.DockerSettingsRow, error) {
	return instrument.ClientSpanResult(ctx, contracts.SpanDockerSettingsGet, func(c context.Context) (*contracts.DockerSettingsRow, error) {
		tx, err := a.begin(c, tenantID)
		if err != nil {
			return nil, err
		}
		defer func() { _ = tx.Rollback() }()
		row, err := scanDockerSettings(tx.QueryRowContext(c, queries.FLOW_SELECT_DOCKER_SETTINGS, tenantID))
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		if err != nil {
			return nil, sharedErrors.NewDownstreamUnavailableError("docker settings could not be read")
		}
		return &row, nil
	}, dockerSettingsAttrs(contracts.DBOpSelect, tenantID)...)
}

func (a *PostgresDockerSettingsAdapter) Create(ctx context.Context, row contracts.DockerSettingsRow) (contracts.DockerSettingsRow, error) {
	return instrument.ClientSpanResult(ctx, contracts.SpanDockerSettingsSave, func(c context.Context) (contracts.DockerSettingsRow, error) {
		tx, err := a.begin(c, row.TenantID)
		if err != nil {
			return contracts.DockerSettingsRow{}, err
		}
		defer func() { _ = tx.Rollback() }()
		o := row.Overrides
		saved, err := scanDockerSettings(tx.QueryRowContext(c, queries.FLOW_INSERT_DOCKER_SETTINGS, row.TenantID, o.RequestTimeoutSeconds, o.PullTimeoutSeconds,
			o.DefaultLogTail, o.MaxLogTail, o.AppIDLabelKey, o.DeploymentIDLabelKey, row.Version, row.CreatedAt.UTC(), row.UpdatedAt.UTC()))
		if err != nil {
			return contracts.DockerSettingsRow{}, dockerSettingsWriteError(err)
		}
		return saved, commitDockerSettings(c, tx)
	}, dockerSettingsAttrs(contracts.DBOpInsert, row.TenantID)...)
}

func (a *PostgresDockerSettingsAdapter) Save(ctx context.Context, row contracts.DockerSettingsRow, expectedVersion int64) (contracts.DockerSettingsRow, error) {
	return instrument.ClientSpanResult(ctx, contracts.SpanDockerSettingsSave, func(c context.Context) (contracts.DockerSettingsRow, error) {
		tx, err := a.begin(c, row.TenantID)
		if err != nil {
			return contracts.DockerSettingsRow{}, err
		}
		defer func() { _ = tx.Rollback() }()
		o := row.Overrides
		saved, err := scanDockerSettings(tx.QueryRowContext(c, queries.FLOW_UPDATE_DOCKER_SETTINGS, row.TenantID, o.RequestTimeoutSeconds, o.PullTimeoutSeconds,
			o.DefaultLogTail, o.MaxLogTail, o.AppIDLabelKey, o.DeploymentIDLabelKey, row.Version, row.UpdatedAt.UTC(), expectedVersion))
		if errors.Is(err, sql.ErrNoRows) {
			return contracts.DockerSettingsRow{}, sharedErrors.NewPreconditionFailedError("docker settings were modified concurrently")
		}
		if err != nil {
			return contracts.DockerSettingsRow{}, dockerSettingsWriteError(err)
		}
		return saved, commitDockerSettings(c, tx)
	}, dockerSettingsAttrs(contracts.DBOpUpsert, row.TenantID)...)
}

func (a *PostgresDockerSettingsAdapter) Delete(ctx context.Context, tenantID string, expectedVersion int64) error {
	return instrument.ClientSpan(ctx, contracts.SpanDockerSettingsSave, func(c context.Context) error {
		tx, err := a.begin(c, tenantID)
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback() }()
		res, err := tx.ExecContext(c, queries.FLOW_DELETE_DOCKER_SETTINGS, tenantID, expectedVersion)
		if err != nil {
			return dockerSettingsWriteError(err)
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return sharedErrors.NewPreconditionFailedError("docker settings were modified concurrently")
		}
		return commitDockerSettings(c, tx)
	}, dockerSettingsAttrs(contracts.DBOpDelete, tenantID)...)
}

func commitDockerSettings(ctx context.Context, tx *sql.Tx) error {
	if err := effect.Commit(ctx, tx); err != nil {
		return sharedErrors.NewDownstreamUnavailableError("docker settings could not be written")
	}
	return nil
}

func dockerSettingsWriteError(err error) error {
	var pqErr *pq.Error
	if errors.As(err, &pqErr) && pqErr.Code == pgUniqueViolation {
		return sharedErrors.NewPreconditionFailedError("docker settings were created concurrently")
	}
	return storeWriteError(err, "docker settings could not be written")
}

func nullableInt(n sql.NullInt64) *int {
	if !n.Valid {
		return nil
	}
	v := int(n.Int64)
	return &v
}

func nullableString(n sql.NullString) *string {
	if !n.Valid {
		return nil
	}
	return &n.String
}

func scanDockerSettings(row interface{ Scan(dest ...any) error }) (contracts.DockerSettingsRow, error) {
	var r contracts.DockerSettingsRow
	var reqT, pullT, defTail, maxTail sql.NullInt64
	var appKey, depKey sql.NullString
	if err := row.Scan(&r.TenantID, &reqT, &pullT, &defTail, &maxTail, &appKey, &depKey, &r.Version, &r.CreatedAt, &r.UpdatedAt); err != nil {
		return contracts.DockerSettingsRow{}, err
	}
	r.Overrides = contracts.DockerSettingsOverrides{
		RequestTimeoutSeconds: nullableInt(reqT), PullTimeoutSeconds: nullableInt(pullT), DefaultLogTail: nullableInt(defTail), MaxLogTail: nullableInt(maxTail),
		AppIDLabelKey: nullableString(appKey), DeploymentIDLabelKey: nullableString(depKey),
	}
	r.CreatedAt, r.UpdatedAt = r.CreatedAt.UTC(), r.UpdatedAt.UTC()
	return r, nil
}

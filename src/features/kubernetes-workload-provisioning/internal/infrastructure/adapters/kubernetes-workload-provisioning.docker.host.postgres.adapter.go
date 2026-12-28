/*
ALGORITHM & ARCHITECTURE BLUEPRINT: POSTGRESQL DOCKER HOST REGISTRY ADAPTER (V.3 role 11)

 1. Role:
    - Implements DockerHostStorePort over kubernetes_workload_provisioning.docker_hosts (FORCE row level security, tenant GUC set by BeginFeatureTx).
 2. Invariants:
    - Every statement runs in a tenant-scoped transaction; a host of another tenant is indistinguishable from a missing one.
    - Save and Delete are compare-and-swap on the stored version; zero affected rows is a stale If-Match (412).
    - A registry change and its domain event commit in one transaction (cluster outbox table). Zero inline comments below this header.
*/
package adapters

import (
	"context"
	"database/sql"
	"encoding/json"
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

const pgUniqueViolation = "23505"

type PostgresDockerHostAdapter struct {
	db *sql.DB
}

func NewPostgresDockerHostAdapter(conn *sql.DB) *PostgresDockerHostAdapter {
	return &PostgresDockerHostAdapter{db: conn}
}

func dockerStoreAttrs(op, tenantID, hostID string) []attribute.KeyValue {
	return []attribute.KeyValue{
		attribute.String(contracts.AttrDBSystem, contracts.DBSystemPostgres),
		attribute.String(contracts.AttrDBOperation, op),
		attribute.String("tenant.id", tenantID),
		attribute.String(contracts.AttrDockerHostID, hostID),
	}
}

func (a *PostgresDockerHostAdapter) begin(ctx context.Context, tenantID string) (*sql.Tx, error) {
	if tenantID == "" {
		return nil, sharedErrors.NewUnauthorizedError("tenant scope is required")
	}
	tx, err := db.BeginFeatureTx(ctx, a.db, db.FeatureTxScope{Schema: clusterDBSchema, Role: clusterDBRole, TenantID: tenantID})
	if err != nil {
		return nil, sharedErrors.NewDownstreamUnavailableError("docker host registry is unavailable")
	}
	return tx, nil
}

func (a *PostgresDockerHostAdapter) Get(ctx context.Context, tenantID, hostID string) (*contracts.DockerHost, error) {
	return instrument.ClientSpanResult(ctx, contracts.SpanDockerStoreGet, func(c context.Context) (*contracts.DockerHost, error) {
		tx, err := a.begin(c, tenantID)
		if err != nil {
			return nil, err
		}
		defer func() { _ = tx.Rollback() }()
		h, err := scanDockerHost(tx.QueryRowContext(c, queries.FLOW_SELECT_DOCKER_HOST, tenantID, hostID))
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		if err != nil {
			return nil, sharedErrors.NewDownstreamUnavailableError("docker host registry could not be read")
		}
		return &h, nil
	}, dockerStoreAttrs(contracts.DBOpSelect, tenantID, hostID)...)
}

type dockerHostListResult struct {
	items     []contracts.DockerHost
	truncated bool
}

func (a *PostgresDockerHostAdapter) List(ctx context.Context, tenantID string, filter contracts.DockerHostFilter, limit int) ([]contracts.DockerHost, bool, error) {
	labelKey, labelValue := splitLabelFilter(filter.Label)
	out, err := instrument.ClientSpanResult(ctx, contracts.SpanDockerStoreList, func(c context.Context) (dockerHostListResult, error) {
		tx, err := a.begin(c, tenantID)
		if err != nil {
			return dockerHostListResult{}, err
		}
		defer func() { _ = tx.Rollback() }()
		rows, err := tx.QueryContext(c, queries.FLOW_LIST_DOCKER_HOSTS, tenantID, filter.Status, labelKey, labelValue, limit+1)
		if err != nil {
			return dockerHostListResult{}, sharedErrors.NewDownstreamUnavailableError("docker host registry could not be read")
		}
		defer rows.Close()
		return scanDockerHostList(rows, limit)
	}, dockerStoreAttrs(contracts.DBOpSelect, tenantID, "")...)
	return out.items, out.truncated, err
}

func scanDockerHostList(rows *sql.Rows, limit int) (dockerHostListResult, error) {
	var res dockerHostListResult
	for rows.Next() {
		h, sErr := scanDockerHost(rows)
		if sErr != nil {
			return dockerHostListResult{}, sharedErrors.NewDownstreamUnavailableError("docker host registry could not be read")
		}
		res.items = append(res.items, h)
	}
	if rows.Err() != nil {
		return dockerHostListResult{}, sharedErrors.NewDownstreamUnavailableError("docker host registry could not be read")
	}
	if len(res.items) > limit {
		res.items, res.truncated = res.items[:limit], true
	}
	return res, nil
}

func splitLabelFilter(raw string) (string, string) {
	for i := 0; i < len(raw); i++ {
		if raw[i] == '=' {
			return raw[:i], raw[i+1:]
		}
	}
	return "", ""
}

func (a *PostgresDockerHostAdapter) Create(ctx context.Context, host contracts.DockerHost, evt *contracts.ClusterEvent) error {
	enc, err := encodeDockerHost(host)
	if err != nil {
		return sharedErrors.NewValidationError("docker host could not be encoded")
	}
	return instrument.ClientSpan(ctx, contracts.SpanDockerStoreSave, func(c context.Context) error {
		tx, bErr := a.begin(c, host.TenantID)
		if bErr != nil {
			return bErr
		}
		defer func() { _ = tx.Rollback() }()
		_, xErr := tx.ExecContext(c, queries.FLOW_INSERT_DOCKER_HOST, host.TenantID, host.ID, host.Name, host.Endpoint.Type, host.Endpoint.Address,
			enc.credential, host.Status, enc.engine, enc.labels, enc.lastConnected, host.Version, host.CreatedAt.UTC(), host.UpdatedAt.UTC())
		if xErr != nil {
			return dockerWriteError(xErr)
		}
		return commitWithEvent(c, tx, evt)
	}, dockerStoreAttrs(contracts.DBOpInsert, host.TenantID, host.ID)...)
}

func (a *PostgresDockerHostAdapter) Save(ctx context.Context, host contracts.DockerHost, expectedVersion int64, evt *contracts.ClusterEvent) (contracts.DockerHost, error) {
	enc, err := encodeDockerHost(host)
	if err != nil {
		return contracts.DockerHost{}, sharedErrors.NewValidationError("docker host could not be encoded")
	}
	return instrument.ClientSpanResult(ctx, contracts.SpanDockerStoreSave, func(c context.Context) (contracts.DockerHost, error) {
		tx, bErr := a.begin(c, host.TenantID)
		if bErr != nil {
			return contracts.DockerHost{}, bErr
		}
		defer func() { _ = tx.Rollback() }()
		saved, sErr := scanDockerHost(tx.QueryRowContext(c, queries.FLOW_UPDATE_DOCKER_HOST, host.TenantID, host.ID, host.Name, host.Endpoint.Type,
			host.Endpoint.Address, enc.credential, host.Status, enc.engine, enc.labels, enc.lastConnected, host.Version, host.UpdatedAt.UTC(), expectedVersion))
		if errors.Is(sErr, sql.ErrNoRows) {
			return contracts.DockerHost{}, sharedErrors.NewPreconditionFailedError("docker host was modified concurrently or does not exist")
		}
		if sErr != nil {
			return contracts.DockerHost{}, dockerWriteError(sErr)
		}
		return saved, commitWithEvent(c, tx, evt)
	}, dockerStoreAttrs(contracts.DBOpUpsert, host.TenantID, host.ID)...)
}

func (a *PostgresDockerHostAdapter) Delete(ctx context.Context, tenantID, hostID string, expectedVersion int64, evt *contracts.ClusterEvent) error {
	return instrument.ClientSpan(ctx, contracts.SpanDockerStoreSave, func(c context.Context) error {
		tx, bErr := a.begin(c, tenantID)
		if bErr != nil {
			return bErr
		}
		defer func() { _ = tx.Rollback() }()
		res, xErr := tx.ExecContext(c, queries.FLOW_DELETE_DOCKER_HOST, tenantID, hostID, expectedVersion)
		if xErr != nil {
			return dockerWriteError(xErr)
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return sharedErrors.NewPreconditionFailedError("docker host was modified concurrently or does not exist")
		}
		return commitWithEvent(c, tx, evt)
	}, dockerStoreAttrs(contracts.DBOpDelete, tenantID, hostID)...)
}

func commitWithEvent(ctx context.Context, tx *sql.Tx, evt *contracts.ClusterEvent) error {
	if evt != nil {
		if err := insertClusterEvent(ctx, tx, *evt); err != nil {
			return err
		}
	}
	if err := effect.Commit(ctx, tx); err != nil {
		return sharedErrors.NewDownstreamUnavailableError("docker host registry could not be written")
	}
	return nil
}

func dockerWriteError(err error) error {
	var pqErr *pq.Error
	if errors.As(err, &pqErr) && pqErr.Code == pgUniqueViolation {
		return sharedErrors.NewDuplicateResourceError("a docker host with this name already exists", "")
	}
	return storeWriteError(err, "docker host registry could not be written")
}

type dockerHostEncoded struct {
	credential    any
	engine        any
	labels        string
	lastConnected any
}

func encodeDockerHost(h contracts.DockerHost) (dockerHostEncoded, error) {
	var enc dockerHostEncoded
	if h.CredentialRef != nil {
		raw, err := json.Marshal(h.CredentialRef)
		if err != nil {
			return enc, err
		}
		enc.credential = string(raw)
	}
	if h.Engine != nil {
		raw, err := json.Marshal(h.Engine)
		if err != nil {
			return enc, err
		}
		enc.engine = string(raw)
	}
	labels, err := json.Marshal(nonNilMap(h.Labels))
	if err != nil {
		return enc, err
	}
	enc.labels = string(labels)
	if h.LastConnectedAt != nil {
		enc.lastConnected = h.LastConnectedAt.UTC()
	}
	return enc, nil
}

func scanDockerHost(row interface{ Scan(dest ...any) error }) (contracts.DockerHost, error) {
	var h contracts.DockerHost
	var cred, engine, labels []byte
	var last sql.NullTime
	if err := row.Scan(&h.TenantID, &h.ID, &h.Name, &h.Endpoint.Type, &h.Endpoint.Address, &cred, &h.Status, &engine, &labels, &last, &h.Version, &h.CreatedAt, &h.UpdatedAt); err != nil {
		return contracts.DockerHost{}, err
	}
	h.CreatedAt, h.UpdatedAt = h.CreatedAt.UTC(), h.UpdatedAt.UTC()
	if last.Valid {
		t := last.Time.UTC()
		h.LastConnectedAt = &t
	}
	if len(cred) > 0 {
		h.CredentialRef = &contracts.SecretRef{}
		if err := json.Unmarshal(cred, h.CredentialRef); err != nil {
			return contracts.DockerHost{}, err
		}
	}
	if len(engine) > 0 {
		h.Engine = &contracts.DockerEngineSummary{}
		if err := json.Unmarshal(engine, h.Engine); err != nil {
			return contracts.DockerHost{}, err
		}
	}
	return h, json.Unmarshal(labels, &h.Labels)
}

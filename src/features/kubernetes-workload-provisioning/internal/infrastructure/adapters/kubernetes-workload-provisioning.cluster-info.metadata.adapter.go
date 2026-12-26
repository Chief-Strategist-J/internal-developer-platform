/*
ALGORITHM & ARCHITECTURE BLUEPRINT: POSTGRESQL CLUSTER METADATA AND OUTBOX ADAPTER (V.3 role 11)

 1. Role:
    - Implements ClusterMetadataPort over kubernetes_workload_provisioning.cluster_metadata and ClusterEventPort over cluster_outbox_events.
 2. Invariants:
    - Metadata is keyed by owner_id (owning project or the global scope); SQL lives in queries.FLOW_* constants.
    - Save is a single compare-and-swap upsert keyed on the expected stored version; zero rows returned means a stale If-Match version.
    - A metadata change and its domain event commit in one transaction.
    - Every call runs inside an instrument span; zero inline comments below this header.
*/
package adapters

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"internal-developer-platform/src/infra/effect"
	"maps"
	"time"

	"github.com/lib/pq"
	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

const (
	clusterDBSchema         = "kubernetes_workload_provisioning"
	clusterDBRole           = "svc_workload_provisioning"
	pgInsufficientPrivilege = "42501"
)

type PostgresClusterMetadataAdapter struct {
	db *sql.DB
}

func NewPostgresClusterMetadataAdapter(db *sql.DB) *PostgresClusterMetadataAdapter {
	return &PostgresClusterMetadataAdapter{db: db}
}

type clusterRowQuerier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

func metadataSpanAttrs(op, ownerID, clusterID string) []attribute.KeyValue {
	return []attribute.KeyValue{
		attribute.String(contracts.AttrDBSystem, contracts.DBSystemPostgres),
		attribute.String(contracts.AttrDBOperation, op),
		attribute.String(contracts.AttrClusterID, clusterID),
		attribute.String("owner.id", ownerID),
	}
}

func (a *PostgresClusterMetadataAdapter) Get(ctx context.Context, ownerID, clusterID string) (*contracts.ClusterMetadataRecord, error) {
	if ownerID == "" || clusterID == "" {
		return nil, sharedErrors.NewValidationError("ownerId and clusterId are required")
	}
	return instrument.ClientSpanResult(ctx, contracts.SpanClusterMetaGet, func(c context.Context) (*contracts.ClusterMetadataRecord, error) {
		tx, _, bErr := a.begin(c)
		if bErr != nil {
			return nil, bErr
		}
		defer func() { _ = tx.Rollback() }()
		rec, err := scanClusterMetadata(tx.QueryRowContext(c, queries.FLOW_SELECT_CLUSTER_METADATA, ownerID, clusterID))
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		if err != nil {
			return nil, sharedErrors.NewDownstreamUnavailableError("cluster metadata store could not be read")
		}
		return &rec, nil
	}, metadataSpanAttrs(contracts.DBOpSelect, ownerID, clusterID)...)
}

func (a *PostgresClusterMetadataAdapter) Save(ctx context.Context, rec contracts.ClusterMetadataRecord, expectedVersion int64, evt *contracts.ClusterEvent) (contracts.ClusterMetadataRecord, error) {
	if rec.OwnerID == "" || rec.ClusterID == "" {
		return contracts.ClusterMetadataRecord{}, sharedErrors.NewValidationError("ownerId and clusterId are required")
	}
	labels, annotations, err := encodeMetadataMaps(rec)
	if err != nil {
		return contracts.ClusterMetadataRecord{}, sharedErrors.NewValidationError("labels and annotations must be string maps")
	}
	return instrument.ClientSpanResult(ctx, contracts.SpanClusterMetaSave, func(c context.Context) (contracts.ClusterMetadataRecord, error) {
		tx, _, bErr := a.begin(c)
		if bErr != nil {
			return contracts.ClusterMetadataRecord{}, bErr
		}
		defer func() { _ = tx.Rollback() }()
		saved, sErr := upsertClusterMetadata(c, tx, metadataWrite{rec: rec, labels: labels, annotations: annotations, expectedVersion: expectedVersion})
		if sErr != nil {
			return contracts.ClusterMetadataRecord{}, sErr
		}
		if evt != nil {
			if eErr := insertClusterEvent(c, tx, *evt); eErr != nil {
				return contracts.ClusterMetadataRecord{}, eErr
			}
		}
		if cErr := effect.Commit(c, tx); cErr != nil {
			return contracts.ClusterMetadataRecord{}, sharedErrors.NewDownstreamUnavailableError("cluster metadata store could not be written")
		}
		return saved, nil
	}, metadataSpanAttrs(contracts.DBOpUpsert, rec.OwnerID, rec.ClusterID)...)
}

type metadataWrite struct {
	rec             contracts.ClusterMetadataRecord
	labels          []byte
	annotations     []byte
	expectedVersion int64
}

func upsertClusterMetadata(ctx context.Context, q clusterRowQuerier, w metadataWrite) (contracts.ClusterMetadataRecord, error) {
	rec := w.rec
	row := q.QueryRowContext(ctx, queries.FLOW_UPSERT_CLUSTER_METADATA,
		rec.OwnerID, rec.ClusterID, rec.DisplayName, rec.Description, rec.Environment,
		string(w.labels), string(w.annotations), rec.Version, rec.Deleted, rec.UpdatedAt.UTC(), w.expectedVersion)
	saved, err := scanClusterMetadata(row)
	if errors.Is(err, sql.ErrNoRows) {
		return contracts.ClusterMetadataRecord{}, sharedErrors.NewPreconditionFailedError("cluster metadata was modified concurrently")
	}
	if err != nil {
		return contracts.ClusterMetadataRecord{}, storeWriteError(err, "cluster metadata store could not be written")
	}
	return saved, nil
}

func (a *PostgresClusterMetadataAdapter) begin(ctx context.Context) (*sql.Tx, db.Scope, error) {
	sc, err := db.ScopeFromContext(ctx)
	if err != nil || sc.TenantID == "" {
		return nil, db.Scope{}, sharedErrors.NewUnauthorizedError("tenant scope is required")
	}
	tx, err := db.BeginFeatureTx(ctx, a.db, db.FeatureTxScope{Schema: clusterDBSchema, Role: clusterDBRole, TenantID: sc.TenantID, Platform: sc.Platform})
	if err != nil {
		return nil, db.Scope{}, sharedErrors.NewDownstreamUnavailableError("cluster metadata store is unavailable")
	}
	return tx, sc, nil
}

func storeWriteError(err error, msg string) error {
	var pqErr *pq.Error
	if errors.As(err, &pqErr) && pqErr.Code == pgInsufficientPrivilege {
		return sharedErrors.NewForbiddenError("cluster belongs to another tenant or to the platform")
	}
	return sharedErrors.NewDownstreamUnavailableError(msg)
}

func (a *PostgresClusterMetadataAdapter) Emit(ctx context.Context, evt contracts.ClusterEvent) error {
	return instrument.ClientSpan(ctx, contracts.SpanClusterEventEmit, func(c context.Context) error {
		if evt.TenantID == "" {
			return sharedErrors.NewUnauthorizedError("tenant scope is required")
		}
		tx, bErr := db.BeginFeatureTx(c, a.db, db.FeatureTxScope{Schema: clusterDBSchema, Role: clusterDBRole, TenantID: evt.TenantID})
		if bErr != nil {
			return sharedErrors.NewDownstreamUnavailableError("cluster event could not be stored")
		}
		defer func() { _ = tx.Rollback() }()
		if iErr := insertClusterEvent(c, tx, evt); iErr != nil {
			return iErr
		}
		if cErr := effect.Commit(c, tx); cErr != nil {
			return sharedErrors.NewDownstreamUnavailableError("cluster event could not be stored")
		}
		return nil
	}, attribute.String(contracts.AttrDBSystem, contracts.DBSystemPostgres), attribute.String(contracts.AttrDBOperation, contracts.DBOpInsert), attribute.String(contracts.AttrOperation, evt.Type))
}

func insertClusterEvent(ctx context.Context, q clusterRowQuerier, evt contracts.ClusterEvent) error {
	carrier := map[string]string{}
	instrument.InjectMap(ctx, carrier)
	payload := map[string]any{contracts.OutboxTraceKey: carrier}
	maps.Copy(payload, evt.Payload)
	body, err := json.Marshal(payload)
	if err != nil {
		return sharedErrors.NewInternalError("cluster event payload could not be encoded")
	}
	if _, err = q.ExecContext(ctx, queries.FLOW_INSERT_CLUSTER_OUTBOX_EVENT,
		evt.TenantID, evt.ID, evt.AggregateType, evt.AggregateID, evt.Type, string(body), evt.OccurredAt.UTC()); err != nil {
		return storeWriteError(err, "cluster event could not be stored")
	}
	return nil
}

func encodeMetadataMaps(rec contracts.ClusterMetadataRecord) ([]byte, []byte, error) {
	labels, err := json.Marshal(nonNilMap(rec.Labels))
	if err != nil {
		return nil, nil, err
	}
	annotations, err := json.Marshal(nonNilMap(rec.Annotations))
	return labels, annotations, err
}

func nonNilMap(in map[string]string) map[string]string {
	if in == nil {
		return map[string]string{}
	}
	return in
}

func scanClusterMetadata(row interface{ Scan(dest ...any) error }) (contracts.ClusterMetadataRecord, error) {
	var rec contracts.ClusterMetadataRecord
	var labels, annotations []byte
	var updated time.Time
	err := row.Scan(&rec.OwnerID, &rec.ClusterID, &rec.DisplayName, &rec.Description, &rec.Environment, &labels, &annotations, &rec.Version, &rec.Deleted, &updated)
	if err != nil {
		return contracts.ClusterMetadataRecord{}, err
	}
	rec.UpdatedAt = updated.UTC()
	if err = json.Unmarshal(labels, &rec.Labels); err != nil {
		return contracts.ClusterMetadataRecord{}, err
	}
	err = json.Unmarshal(annotations, &rec.Annotations)
	return rec, err
}

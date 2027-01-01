/*
ALGORITHM & ARCHITECTURE BLUEPRINT: POSTGRESQL CLUSTER REGISTRY ADAPTER (V.3 role 11)

 1. Role:
    - Implements ClusterRegistryPort: durable registered-cluster records plus the cluster.registered outbox event in one transaction.
 2. Invariants:
    - A cluster id belongs to one project; re-registering under another project is rejected.
    - The outbox row is written in the same transaction as the registry row; SQL lives in queries constants.
    - clusterDetailPayload mirrors catalog READY status for reachable and leaves serverVersion/platform empty until probe results are stored.
    - Zero inline comments below this header.
*/
package adapters

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"internal-developer-platform/src/infra/effect"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/self-service-provisioning/internal/contracts"
	"internal-developer-platform/src/features/self-service-provisioning/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/clients/cluster"
	"internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

const (
	spanOutboxAppend       = "self_service.outbox.append"
	spanRegistrySave       = "self_service.adapter.cluster_registry.save"
	spanRegistryGet        = "self_service.adapter.cluster_registry.get"
	spanRegistryUnregister = "self_service.adapter.cluster_registry.unregister"
	attrDBSystem           = "db.system"
	dbSystemPostgres       = "postgresql"
	attrClusterID          = "cluster.id"
)

type PostgresClusterRegistryAdapter struct {
	db *sql.DB
}

func NewPostgresClusterRegistryAdapter(db *sql.DB) *PostgresClusterRegistryAdapter {
	return &PostgresClusterRegistryAdapter{db: db}
}

func (a *PostgresClusterRegistryAdapter) begin(ctx context.Context) (*sql.Tx, db.Scope, error) {
	sc, err := db.ScopeFromContext(ctx)
	if err != nil || sc.TenantID == "" {
		return nil, db.Scope{}, contracts.WithCause(sharedErrors.NewUnauthorizedError("tenant scope is required"), instrument.FromExternal(err))
	}
	tx, err := db.BeginFeatureTx(ctx, a.db, db.FeatureTxScope{Schema: registrySchema, Role: registryRole, TenantID: sc.TenantID, Platform: sc.Platform})
	if err != nil {
		return nil, db.Scope{}, contracts.WithCause(sharedErrors.NewDownstreamUnavailableError("cluster registry is unavailable"), instrument.FromExternal(err))
	}
	return tx, sc, nil
}

func registryWriteError(err error) error {
	var pqErr *pq.Error
	if errors.As(err, &pqErr) && pqErr.Code == pgInsufficientPrivilege {
		return contracts.WithCause(sharedErrors.NewForbiddenError("cluster project does not belong to the caller's tenant"), instrument.FromExternal(err))
	}
	return contracts.WithCause(sharedErrors.NewDownstreamUnavailableError("cluster registry could not be written"), instrument.FromExternal(err))
}

func withTenant(meta contracts.EventMeta, tenant string) contracts.EventMeta {
	meta.TenantID = tenant
	return meta
}

func (a *PostgresClusterRegistryAdapter) SaveCluster(ctx context.Context, rec contracts.ClusterRecord) error {
	if rec.Spec.ClusterID == "" || rec.Spec.ProjectID == "" {
		return sharedErrors.NewValidationError("clusterId and projectId are required")
	}
	return instrument.ClientSpan(ctx, spanRegistrySave, func(c context.Context) error {
		return a.saveInTx(c, rec)
	}, attribute.String(attrDBSystem, dbSystemPostgres), attribute.String(attrClusterID, rec.Spec.ClusterID))
}

func (a *PostgresClusterRegistryAdapter) saveInTx(ctx context.Context, rec contracts.ClusterRecord) error {
	spec, err := json.Marshal(rec.Spec)
	if err != nil {
		return contracts.WithCause(sharedErrors.NewInternalError("cluster spec could not be encoded"), instrument.FromExternal(err))
	}
	posture, err := json.Marshal(rec.Posture)
	if err != nil {
		return contracts.WithCause(sharedErrors.NewInternalError("cluster posture could not be encoded"), instrument.FromExternal(err))
	}
	tx, sc, err := a.begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.ExecContext(ctx, queries.InsertRegisteredClusterSQL, rec.Spec.ClusterID, rec.Spec.ProjectID,
		string(spec), string(rec.Status), string(posture), rec.Version, rec.CreatedAt.UTC(), rec.UpdatedAt.UTC())
	if err != nil {
		return registryWriteError(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sharedErrors.NewConflictError("cluster id is already registered to another project")
	}
	if err = instrument.SpanWithDepth(ctx, spanOutboxAppend, instrument.D3, func(c context.Context) error { return insertClusterRegisteredEvent(c, tx, sc.TenantID, rec) }); err != nil {
		return err
	}
	if err = effect.Commit(ctx, tx); err != nil {
		return contracts.WithCause(sharedErrors.NewDownstreamUnavailableError("cluster registry could not be written"), instrument.FromExternal(err))
	}
	return nil
}

func insertClusterRegisteredEvent(ctx context.Context, tx *sql.Tx, tenant string, rec contracts.ClusterRecord) error {
	id, at := uuid.NewString(), time.Now().UTC()
	body, err := json.Marshal(buildClusterRegisteredPayload(ctx, withTenant(contracts.EventMetaFrom(ctx), tenant), id, at, rec))
	if err != nil {
		return contracts.WithCause(sharedErrors.NewInternalError("cluster event payload could not be encoded"), instrument.FromExternal(err))
	}
	if _, err = tx.ExecContext(ctx, queries.InsertClusterOutboxSQL, tenant, id, rec.Spec.ClusterID, contracts.EventTypeClusterRegistered, string(body), at); err != nil {
		return contracts.WithCause(sharedErrors.NewDownstreamUnavailableError("cluster event could not be stored"), instrument.FromExternal(err))
	}
	instrument.AddEvent(ctx, "outbox.appended", attribute.String("event.type", contracts.EventTypeClusterRegistered), attribute.String("event.id", id))
	return nil
}

func buildClusterRegisteredPayload(ctx context.Context, meta contracts.EventMeta, id string, at time.Time, rec contracts.ClusterRecord) map[string]any {
	tenant := meta.TenantID
	if tenant == "" {
		tenant = rec.Spec.ProjectID
	}
	payload := map[string]any{
		"eventId": id, "occurredAt": at.Format(time.RFC3339Nano), "tenantId": tenant, "actorId": meta.ActorID,
		"clusterId": rec.Spec.ClusterID, "traceId": firstNonEmptyString(meta.TraceID, instrument.TraceID(ctx)),
		"requestId": firstNonEmptyString(meta.RequestID, id), "correlationId": firstNonEmptyString(meta.CorrelationID, meta.RequestID, id),
		"action": contracts.EventActionClusterRegister, "cluster": clusterDetailPayload(rec),
	}
	if meta.CausationID != "" {
		payload["causationId"] = meta.CausationID
	}
	return payload
}

func clusterDetailPayload(rec contracts.ClusterRecord) map[string]any {
	return map[string]any{
		"id": rec.Spec.ClusterID, "name": rec.Spec.ClusterID, "displayName": rec.Spec.ClusterID, "description": "", "environment": "",
		"location": rec.Spec.Location, "provider": contracts.ProviderGKE, "serverVersion": "", "platform": "", "reachable": rec.Status == cluster.ClusterStatusReady,
		"status": string(rec.Status), "labels": map[string]string{}, "annotations": map[string]string{},
		"version": max(int64(1), rec.Version), "createdAt": rec.CreatedAt.UTC().Format(time.RFC3339Nano), "updatedAt": rec.UpdatedAt.UTC().Format(time.RFC3339Nano),
	}
}

func firstNonEmptyString(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

func (a *PostgresClusterRegistryAdapter) GetCluster(ctx context.Context, clusterID string) (*contracts.ClusterRecord, error) {
	if clusterID == "" {
		return nil, sharedErrors.NewValidationError("clusterId is required").At("clusterId")
	}
	return instrument.ClientSpanResult(ctx, spanRegistryGet, func(c context.Context) (*contracts.ClusterRecord, error) {
		tx, sc, err := a.begin(c)
		if err != nil {
			return nil, err
		}
		defer func() { _ = tx.Rollback() }()
		return scanRegisteredCluster(tx.QueryRowContext(c, queries.SelectRegisteredClusterSQL, clusterID, sc.TenantID, sc.Platform), clusterID)
	}, attribute.String(attrDBSystem, dbSystemPostgres), attribute.String(attrClusterID, clusterID))
}

func (a *PostgresClusterRegistryAdapter) UnregisterCluster(ctx context.Context, clusterID string) error {
	if clusterID == "" {
		return sharedErrors.NewValidationError("clusterId is required").At("clusterId")
	}
	return instrument.ClientSpan(ctx, spanRegistryUnregister, func(c context.Context) error {
		tx, sc, err := a.begin(c)
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback() }()
		res, err := tx.ExecContext(c, queries.UnregisterRegisteredClusterSQL, clusterID, sc.TenantID, sc.Platform)
		if err != nil {
			return contracts.WithCause(sharedErrors.NewDownstreamUnavailableError("cluster registry could not be written"), instrument.FromExternal(err))
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return sharedErrors.NewNotFoundError("cluster not found: " + clusterID)
		}
		if err = effect.Commit(ctx, tx); err != nil {
			return contracts.WithCause(sharedErrors.NewDownstreamUnavailableError("cluster registry could not be written"), instrument.FromExternal(err))
		}
		return nil
	}, attribute.String(attrDBSystem, dbSystemPostgres), attribute.String(attrClusterID, clusterID))
}

func scanRegisteredCluster(row *sql.Row, clusterID string) (*contracts.ClusterRecord, error) {
	rec := contracts.ClusterRecord{}
	var spec, posture []byte
	var status, project string
	err := row.Scan(&project, &spec, &status, &posture, &rec.Version, &rec.CreatedAt, &rec.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, sharedErrors.NewNotFoundError("cluster not found: " + clusterID)
	}
	if err != nil {
		return nil, contracts.WithCause(sharedErrors.NewDownstreamUnavailableError("cluster registry could not be read"), instrument.FromExternal(err))
	}
	if err = json.Unmarshal(spec, &rec.Spec); err != nil {
		return nil, contracts.WithCause(sharedErrors.NewInternalError("stored cluster spec is invalid"), instrument.FromExternal(err))
	}
	if err = json.Unmarshal(posture, &rec.Posture); err != nil {
		return nil, contracts.WithCause(sharedErrors.NewInternalError("stored cluster posture is invalid"), instrument.FromExternal(err))
	}
	rec.Status = cluster.ClusterStatus(status)
	rec.CreatedAt, rec.UpdatedAt = rec.CreatedAt.UTC(), rec.UpdatedAt.UTC()
	return &rec, nil
}

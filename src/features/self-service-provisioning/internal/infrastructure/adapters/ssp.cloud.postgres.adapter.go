/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SSP CLOUD DISCOVERY POSTGRES ADAPTER (D-01, DC-72)

 1. Role:
    - PostgreSQL implementation of CloudDiscoveryRepositoryPort under FORCE ROW LEVEL SECURITY.
 2. Invariants:
    - Every transaction runs inside db.BeginFeatureTx setting app.current_tenant_id.
    - Functions stay <= 30 non-blank lines, <= 5 parameters, zero inline comments below header.
*/
package adapters

import (
	"context"
	"database/sql"
	"encoding/json"
	stderrors "errors"
	"internal-developer-platform/src/infra/effect"
	"time"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/self-service-provisioning/internal/contracts"
	"internal-developer-platform/src/features/self-service-provisioning/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/kernel"
)

const (
	spanDBGetCloudResource         = "self_service.adapter.cloud_discovery.get_cloud_resource"
	spanDBGetClusterInfraLink      = "self_service.adapter.cloud_discovery.get_cluster_infra_link"
	spanDBListCloudResources       = "self_service.adapter.cloud_discovery.list_cloud_resources"
	spanDBMarkCloudResourceDeleted = "self_service.adapter.cloud_discovery.mark_cloud_resource_deleted"
	spanDBListCloudResourceHistory = "self_service.adapter.cloud_discovery.list_cloud_resource_history"
	spanDBCreateCloudOperation     = "self_service.adapter.cloud_discovery.create_cloud_operation"
	spanDBGetCloudOperation        = "self_service.adapter.cloud_discovery.get_cloud_operation"
	spanDBUpsertClusterInfraLink   = "self_service.adapter.cloud_discovery.upsert_cluster_infra_link"
	spanDBUpdateClusterReconnect   = "self_service.adapter.cloud_discovery.update_cluster_reconnect"
)

const (
	sspSchemaName = "self_service_provisioning"
	sspRoleName   = "svc_self_service_provisioning"
)

type PostgresCloudDiscoveryAdapter struct {
	db *sql.DB
}

func NewPostgresCloudDiscoveryAdapter(pool *sql.DB) *PostgresCloudDiscoveryAdapter {
	return &PostgresCloudDiscoveryAdapter{db: pool}
}

func decodeStored(ctx context.Context, column string, raw []byte, dst any) {
	if len(raw) == 0 {
		return
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		instrument.AddEvent(ctx, "error.recovered", attribute.String("db.column", column), attribute.String("error.type", "decode"))
		instrument.Log(ctx, observability.LogLevelWarn, "stored cloud column could not be decoded",
			observability.String("column", column), observability.String("error", err.Error()))
	}
}

func mapSSPPortError(err error) error {
	if err == nil {
		return nil
	}
	if stderrors.Is(err, sql.ErrNoRows) {
		return &kernel.PortError{Kind: kernel.PortErrorNotFound, Message: "requested cloud record not found", Cause: err}
	}
	return &kernel.PortError{Kind: kernel.PortErrorInternal, Message: "cloud discovery persistence failure", Cause: err}
}

func (a *PostgresCloudDiscoveryAdapter) ListCloudResources(ctx context.Context, tenantID string, filter contracts.CloudResourceFilter) ([]contracts.CloudResource, error) {
	return instrument.ClientSpanResult(ctx, spanDBListCloudResources, func(ctx context.Context) ([]contracts.CloudResource, error) {
		return a.listCloudResources(ctx, tenantID, filter)
	})
}

func (a *PostgresCloudDiscoveryAdapter) listCloudResources(ctx context.Context, tenantID string, filter contracts.CloudResourceFilter) ([]contracts.CloudResource, error) {
	tx, err := db.BeginFeatureTx(ctx, a.db, db.FeatureTxScope{Schema: sspSchemaName, Role: sspRoleName, TenantID: tenantID})
	if err != nil {
		return nil, mapSSPPortError(instrument.FromExternal(err))
	}
	defer func() { _ = tx.Rollback() }()
	rows, qErr := tx.QueryContext(ctx, queries.FlowSelectCloudResources, tenantID, filter.Provider, filter.Region, filter.ResourceType, filter.Environment, filter.Status)
	if qErr != nil {
		return nil, mapSSPPortError(instrument.FromExternal(qErr))
	}
	defer func() { _ = rows.Close() }()
	return scanCloudResourceList(ctx, tx, rows)
}

func scanCloudResourceList(ctx context.Context, tx *sql.Tx, rows *sql.Rows) ([]contracts.CloudResource, error) {
	out := make([]contracts.CloudResource, 0)
	for rows.Next() {
		res, sErr := scanOneResourceListRow(ctx, rows)
		if sErr != nil {
			return nil, mapSSPPortError(instrument.FromExternal(sErr))
		}
		out = append(out, res)
	}
	if err := rows.Err(); err != nil {
		return nil, mapSSPPortError(instrument.FromExternal(err))
	}
	return out, mapSSPPortError(instrument.FromExternal(effect.Commit(ctx, tx)))
}

func scanOneResourceListRow(ctx context.Context, rows *sql.Rows) (contracts.CloudResource, error) {
	var res contracts.CloudResource
	var tagsRaw, metaRaw []byte
	var provAt, discAt, syncAt time.Time
	err := rows.Scan(&res.TenantID, &res.ResourceID, &res.Provider, &res.ConnectionID, &res.Region, &res.ResourceType,
		&res.ProviderResourceID, &res.Name, &res.Environment, &res.ProjectID, &res.WorkspaceID, &res.Status,
		&res.ManagedBy, &tagsRaw, &provAt, &discAt, &syncAt, &res.Version, &metaRaw)
	if err != nil {
		return res, err
	}
	decodeStored(ctx, "tags", tagsRaw, &res.Tags)
	decodeStored(ctx, "meta", metaRaw, &res.Metadata)
	res.ProviderCreatedAt = provAt.UTC().Format(time.RFC3339)
	res.DiscoveredAt = discAt.UTC().Format(time.RFC3339)
	res.LastSyncedAt = syncAt.UTC().Format(time.RFC3339)
	return res, nil
}

func (a *PostgresCloudDiscoveryAdapter) GetCloudResource(ctx context.Context, tenantID, resourceID string) (contracts.CloudResource, []contracts.ResourceRelationship, contracts.ResourceTerraformLink, error) {
	var res contracts.CloudResource
	var rels []contracts.ResourceRelationship
	var tfLink contracts.ResourceTerraformLink
	err := instrument.ClientSpan(ctx, spanDBGetCloudResource, func(ctx context.Context) (err error) {
		res, rels, tfLink, err = a.getCloudResource(ctx, tenantID, resourceID)
		return err
	})
	return res, rels, tfLink, err
}

func (a *PostgresCloudDiscoveryAdapter) getCloudResource(ctx context.Context, tenantID, resourceID string) (contracts.CloudResource, []contracts.ResourceRelationship, contracts.ResourceTerraformLink, error) {
	tx, err := db.BeginFeatureTx(ctx, a.db, db.FeatureTxScope{Schema: sspSchemaName, Role: sspRoleName, TenantID: tenantID})
	if err != nil {
		return contracts.CloudResource{}, nil, contracts.ResourceTerraformLink{}, mapSSPPortError(instrument.FromExternal(err))
	}
	defer func() { _ = tx.Rollback() }()
	res, rels, tfLink, sErr := scanFullCloudResource(ctx, tx.QueryRowContext(ctx, queries.FlowSelectCloudResourceByID, tenantID, resourceID))
	if sErr != nil {
		return contracts.CloudResource{}, nil, contracts.ResourceTerraformLink{}, mapSSPPortError(instrument.FromExternal(sErr))
	}
	return res, rels, tfLink, mapSSPPortError(instrument.FromExternal(effect.Commit(ctx, tx)))
}

func scanFullCloudResource(ctx context.Context, row *sql.Row) (contracts.CloudResource, []contracts.ResourceRelationship, contracts.ResourceTerraformLink, error) {
	var res contracts.CloudResource
	var rels []contracts.ResourceRelationship
	var tfLink contracts.ResourceTerraformLink
	var tagsRaw, relRaw, tfRaw, metaRaw []byte
	var provAt, discAt, syncAt time.Time
	err := row.Scan(&res.TenantID, &res.ResourceID, &res.Provider, &res.ConnectionID, &res.Region, &res.ResourceType,
		&res.ProviderResourceID, &res.Name, &res.Environment, &res.ProjectID, &res.WorkspaceID, &res.Status,
		&res.ManagedBy, &tagsRaw, &relRaw, &tfRaw, &provAt, &discAt, &syncAt, &res.Version, &metaRaw)
	if err != nil {
		return res, nil, tfLink, err
	}
	decodeStored(ctx, "tags", tagsRaw, &res.Tags)
	decodeStored(ctx, "rel", relRaw, &rels)
	decodeStored(ctx, "tf", tfRaw, &tfLink)
	decodeStored(ctx, "meta", metaRaw, &res.Metadata)
	res.ProviderCreatedAt = provAt.UTC().Format(time.RFC3339)
	res.DiscoveredAt = discAt.UTC().Format(time.RFC3339)
	res.LastSyncedAt = syncAt.UTC().Format(time.RFC3339)
	tfLink.TenantID, tfLink.ResourceID = res.TenantID, res.ResourceID
	return res, rels, tfLink, nil
}

func (a *PostgresCloudDiscoveryAdapter) MarkCloudResourceDeleted(ctx context.Context, tenantID, resourceID string, version int64) error {
	return instrument.ClientSpan(ctx, spanDBMarkCloudResourceDeleted, func(ctx context.Context) error {
		return a.markCloudResourceDeleted(ctx, tenantID, resourceID, version)
	})
}

func (a *PostgresCloudDiscoveryAdapter) markCloudResourceDeleted(ctx context.Context, tenantID, resourceID string, version int64) error {
	tx, err := db.BeginFeatureTx(ctx, a.db, db.FeatureTxScope{Schema: sspSchemaName, Role: sspRoleName, TenantID: tenantID})
	if err != nil {
		return mapSSPPortError(instrument.FromExternal(err))
	}
	defer func() { _ = tx.Rollback() }()
	res, dErr := tx.ExecContext(ctx, queries.FlowSoftDeleteCloudResource, tenantID, resourceID, version)
	if dErr != nil {
		return mapSSPPortError(instrument.FromExternal(dErr))
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return &kernel.PortError{Kind: kernel.PortErrorNotFound, Message: "cloud resource not found"}
	}
	return mapSSPPortError(instrument.FromExternal(effect.Commit(ctx, tx)))
}

func (a *PostgresCloudDiscoveryAdapter) ListCloudResourceHistory(ctx context.Context, tenantID, resourceID string) ([]contracts.ResourceHistoryEntry, error) {
	return instrument.ClientSpanResult(ctx, spanDBListCloudResourceHistory, func(ctx context.Context) ([]contracts.ResourceHistoryEntry, error) {
		return a.listCloudResourceHistory(ctx, tenantID, resourceID)
	})
}

func (a *PostgresCloudDiscoveryAdapter) listCloudResourceHistory(ctx context.Context, tenantID, resourceID string) ([]contracts.ResourceHistoryEntry, error) {
	tx, err := db.BeginFeatureTx(ctx, a.db, db.FeatureTxScope{Schema: sspSchemaName, Role: sspRoleName, TenantID: tenantID})
	if err != nil {
		return nil, mapSSPPortError(instrument.FromExternal(err))
	}
	defer func() { _ = tx.Rollback() }()
	rows, qErr := tx.QueryContext(ctx, queries.FlowSelectCloudResourceHistory, tenantID, resourceID)
	if qErr != nil {
		return nil, mapSSPPortError(instrument.FromExternal(qErr))
	}
	defer func() { _ = rows.Close() }()
	return scanHistoryRows(ctx, tx, rows)
}

func scanHistoryRows(ctx context.Context, tx *sql.Tx, rows *sql.Rows) ([]contracts.ResourceHistoryEntry, error) {
	out := make([]contracts.ResourceHistoryEntry, 0)
	for rows.Next() {
		var e contracts.ResourceHistoryEntry
		var chRaw []byte
		var at time.Time
		if err := rows.Scan(&e.TenantID, &e.EntryID, &e.ResourceID, &at, &e.Kind, &e.ActorID, &e.RunID, &e.Summary, &chRaw); err != nil {
			return nil, mapSSPPortError(instrument.FromExternal(err))
		}
		decodeStored(ctx, "ch", chRaw, &e.Changes)
		e.OccurredAt = at.UTC().Format(time.RFC3339)
		out = append(out, e)
	}
	return out, mapSSPPortError(instrument.FromExternal(effect.Commit(ctx, tx)))
}

func (a *PostgresCloudDiscoveryAdapter) CreateCloudOperation(ctx context.Context, op contracts.CloudOperation) (contracts.CloudOperation, error) {
	return instrument.ClientSpanResult(ctx, spanDBCreateCloudOperation, func(ctx context.Context) (contracts.CloudOperation, error) {
		return a.createCloudOperation(ctx, op)
	})
}

func (a *PostgresCloudDiscoveryAdapter) createCloudOperation(ctx context.Context, op contracts.CloudOperation) (contracts.CloudOperation, error) {
	tx, err := db.BeginFeatureTx(ctx, a.db, db.FeatureTxScope{Schema: sspSchemaName, Role: sspRoleName, TenantID: op.TenantID})
	if err != nil {
		return contracts.CloudOperation{}, mapSSPPortError(instrument.FromExternal(err))
	}
	defer func() { _ = tx.Rollback() }()
	var reqAt time.Time
	failRaw := "null"
	if op.Failure != nil {
		b, _ := json.Marshal(op.Failure)
		failRaw = string(b)
	}
	err = tx.QueryRowContext(ctx, queries.FlowInsertCloudOperation, op.TenantID, op.OperationID, op.Kind, op.ResourceID,
		op.Provider, op.Status, op.RequestedBy, time.Now().UTC(), nil, failRaw).Scan(&reqAt)
	if err != nil {
		return contracts.CloudOperation{}, mapSSPPortError(instrument.FromExternal(err))
	}
	op.RequestedAt = reqAt.UTC().Format(time.RFC3339)
	return op, mapSSPPortError(instrument.FromExternal(effect.Commit(ctx, tx)))
}

func (a *PostgresCloudDiscoveryAdapter) GetCloudOperation(ctx context.Context, tenantID, operationID string) (contracts.CloudOperation, error) {
	return instrument.ClientSpanResult(ctx, spanDBGetCloudOperation, func(ctx context.Context) (contracts.CloudOperation, error) {
		return a.getCloudOperation(ctx, tenantID, operationID)
	})
}

func (a *PostgresCloudDiscoveryAdapter) getCloudOperation(ctx context.Context, tenantID, operationID string) (contracts.CloudOperation, error) {
	tx, err := db.BeginFeatureTx(ctx, a.db, db.FeatureTxScope{Schema: sspSchemaName, Role: sspRoleName, TenantID: tenantID})
	if err != nil {
		return contracts.CloudOperation{}, mapSSPPortError(instrument.FromExternal(err))
	}
	defer func() { _ = tx.Rollback() }()
	var op contracts.CloudOperation
	var reqAt time.Time
	var compAt sql.NullTime
	var failRaw []byte
	err = tx.QueryRowContext(ctx, queries.FlowSelectCloudOperationByID, tenantID, operationID).
		Scan(&op.TenantID, &op.OperationID, &op.Kind, &op.ResourceID, &op.Provider, &op.Status, &op.RequestedBy, &reqAt, &compAt, &failRaw)
	if err != nil {
		return contracts.CloudOperation{}, mapSSPPortError(instrument.FromExternal(err))
	}
	op.RequestedAt = reqAt.UTC().Format(time.RFC3339)
	if compAt.Valid {
		op.CompletedAt = compAt.Time.UTC().Format(time.RFC3339)
	}
	if len(failRaw) > 0 && string(failRaw) != "null" {
		var f contracts.CloudOperationFailure
		decodeStored(ctx, "fail", failRaw, &f)
		op.Failure = &f
	}
	return op, mapSSPPortError(instrument.FromExternal(effect.Commit(ctx, tx)))
}

func (a *PostgresCloudDiscoveryAdapter) UpsertClusterInfraLink(ctx context.Context, link contracts.ClusterInfrastructureLink, actor string) (contracts.ClusterInfrastructureLink, error) {
	return instrument.ClientSpanResult(ctx, spanDBUpsertClusterInfraLink, func(ctx context.Context) (contracts.ClusterInfrastructureLink, error) {
		return a.upsertClusterInfraLink(ctx, link, actor)
	})
}

func (a *PostgresCloudDiscoveryAdapter) upsertClusterInfraLink(ctx context.Context, link contracts.ClusterInfrastructureLink, _ string) (contracts.ClusterInfrastructureLink, error) {
	tx, err := db.BeginFeatureTx(ctx, a.db, db.FeatureTxScope{Schema: sspSchemaName, Role: sspRoleName, TenantID: link.TenantID})
	if err != nil {
		return contracts.ClusterInfrastructureLink{}, mapSSPPortError(instrument.FromExternal(err))
	}
	defer func() { _ = tx.Rollback() }()
	var regAt time.Time
	err = tx.QueryRowContext(ctx, queries.FlowInsertClusterInfraLink, link.TenantID, link.ClusterID, link.InfrastructureProjectID,
		link.WorkspaceID, link.Provider, link.ClusterResourceID, link.ClusterName, link.ConnectionMode, link.ConnectionStatus, link.RegisteredBy).Scan(&regAt)
	if err != nil {
		return contracts.ClusterInfrastructureLink{}, mapSSPPortError(instrument.FromExternal(err))
	}
	link.RegisteredAt = regAt.UTC().Format(time.RFC3339)
	return link, mapSSPPortError(instrument.FromExternal(effect.Commit(ctx, tx)))
}

func (a *PostgresCloudDiscoveryAdapter) GetClusterInfraLink(ctx context.Context, tenantID, clusterID string) (contracts.ClusterInfrastructureLink, contracts.ClusterConnectionStatus, error) {
	var link contracts.ClusterInfrastructureLink
	var st contracts.ClusterConnectionStatus
	err := instrument.ClientSpan(ctx, spanDBGetClusterInfraLink, func(ctx context.Context) (err error) {
		link, st, err = a.getClusterInfraLink(ctx, tenantID, clusterID)
		return err
	})
	return link, st, err
}

func (a *PostgresCloudDiscoveryAdapter) getClusterInfraLink(ctx context.Context, tenantID, clusterID string) (contracts.ClusterInfrastructureLink, contracts.ClusterConnectionStatus, error) {
	tx, err := db.BeginFeatureTx(ctx, a.db, db.FeatureTxScope{Schema: sspSchemaName, Role: sspRoleName, TenantID: tenantID})
	if err != nil {
		return contracts.ClusterInfrastructureLink{}, contracts.ClusterConnectionStatus{}, mapSSPPortError(instrument.FromExternal(err))
	}
	defer func() { _ = tx.Rollback() }()
	return scanClusterInfraRow(ctx, tx, tenantID, clusterID)
}

func scanClusterInfraRow(ctx context.Context, tx *sql.Tx, tenantID, clusterID string) (contracts.ClusterInfrastructureLink, contracts.ClusterConnectionStatus, error) {
	var link contracts.ClusterInfrastructureLink
	var st contracts.ClusterConnectionStatus
	var checked, connected, retry sql.NullTime
	var regAt time.Time
	err := tx.QueryRowContext(ctx, queries.FlowSelectClusterInfraLink, tenantID, clusterID).
		Scan(&link.TenantID, &link.ClusterID, &link.InfrastructureProjectID, &link.WorkspaceID, &link.Provider, &link.ClusterResourceID,
			&link.ClusterName, &link.ConnectionMode, &link.ConnectionStatus, &st.APIServerReachable, &checked, &connected, &st.FailureReason, &retry, &link.RegisteredBy, &regAt)
	if err != nil {
		return link, st, mapSSPPortError(instrument.FromExternal(err))
	}
	link.RegisteredAt = regAt.UTC().Format(time.RFC3339)
	st.TenantID, st.ClusterID, st.Status, st.ConnectionMode = link.TenantID, link.ClusterID, link.ConnectionStatus, link.ConnectionMode
	assignOptionalTimes(&st, checked, connected, retry)
	return link, st, mapSSPPortError(instrument.FromExternal(effect.Commit(ctx, tx)))
}

func assignOptionalTimes(st *contracts.ClusterConnectionStatus, checked, connected, retry sql.NullTime) {
	if checked.Valid {
		st.LastCheckedAt = checked.Time.UTC().Format(time.RFC3339)
	}
	if connected.Valid {
		st.LastConnectedAt = connected.Time.UTC().Format(time.RFC3339)
	}
	if retry.Valid {
		st.NextRetryAt = retry.Time.UTC().Format(time.RFC3339)
	}
}

func (a *PostgresCloudDiscoveryAdapter) UpdateClusterReconnect(ctx context.Context, tenantID, clusterID string) error {
	return instrument.ClientSpan(ctx, spanDBUpdateClusterReconnect, func(ctx context.Context) error {
		return a.updateClusterReconnect(ctx, tenantID, clusterID)
	})
}

func (a *PostgresCloudDiscoveryAdapter) updateClusterReconnect(ctx context.Context, tenantID, clusterID string) error {
	tx, err := db.BeginFeatureTx(ctx, a.db, db.FeatureTxScope{Schema: sspSchemaName, Role: sspRoleName, TenantID: tenantID})
	if err != nil {
		return mapSSPPortError(instrument.FromExternal(err))
	}
	defer func() { _ = tx.Rollback() }()
	res, uErr := tx.ExecContext(ctx, queries.FlowUpdateClusterReconnect, tenantID, clusterID)
	if uErr != nil {
		return mapSSPPortError(instrument.FromExternal(uErr))
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return &kernel.PortError{Kind: kernel.PortErrorNotFound, Message: "cluster infrastructure link not found"}
	}
	return mapSSPPortError(instrument.FromExternal(effect.Commit(ctx, tx)))
}

/*
ALGORITHM & ARCHITECTURE BLUEPRINT: Routing POSTGRES REPOSITORY ADAPTER

  - Every statement runs in a tenant-scoped transaction; resource, change and event commit together.
*/
package adapters

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"internal-developer-platform/src/features/routing/internal/contracts"
	"internal-developer-platform/src/features/routing/internal/infrastructure/ports"
	"internal-developer-platform/src/features/routing/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/db"
	sharedErrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/ids"
	"internal-developer-platform/src/shared/utils"
)

var _ ports.RoutingRepositoryPort = (*PostgresRoutingRepositoryAdapter)(nil)

const (
	schema          = "routing"
	role            = "svc_routing"
	publicIDBytes   = 13
	eventChangeType = "routing.network-change.state-changed.v1"
)

var tables = map[string]string{
	contracts.ResourceKindGateway:         "routing.gateways",
	contracts.ResourceKindVirtualService:  "routing.virtual_services",
	contracts.ResourceKindDestinationRule: "routing.destination_rules",
	contracts.ResourceKindServiceEntry:    "routing.service_entries",
	contracts.ResourceKindEgressGateway:   "routing.egress_gateways",
}

var naturalKeys = map[string]string{
	"gateways_name_uk":                 "a gateway with this name already exists",
	"virtual_services_name_uk":         "a virtual service with this name already exists",
	"destination_rules_name_uk":        "a destination rule with this name already exists",
	"service_entries_name_uk":          "a service entry with this name already exists",
	"egress_gateways_name_uk":          "an egress gateway with this name already exists",
	"network_changes_open_resource_uk": "the resource already has an open network change",
}

type PostgresRoutingRepositoryAdapter struct {
	db *sql.DB
}

func NewPostgresRoutingRepositoryAdapter(pool *sql.DB) *PostgresRoutingRepositoryAdapter {
	return &PostgresRoutingRepositoryAdapter{db: pool}
}

func (a *PostgresRoutingRepositoryAdapter) within(ctx context.Context, tenantID string, fn func(*sql.Tx) error) error {
	return a.withinScope(ctx, db.FeatureTxScope{Schema: schema, Role: role, TenantID: utils.TenantUUID(tenantID)}, fn)
}

func (a *PostgresRoutingRepositoryAdapter) withinPlatform(ctx context.Context, fn func(*sql.Tx) error) error {
	return a.withinScope(ctx, db.FeatureTxScope{Schema: schema, Role: role, Platform: true}, fn)
}

func (a *PostgresRoutingRepositoryAdapter) withinScope(ctx context.Context, scope db.FeatureTxScope, fn func(*sql.Tx) error) error {
	tx, err := db.BeginFeatureTx(ctx, a.db, scope)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := fn(tx); err != nil {
		return db.MapPostgresError(err, naturalKeys, nil)
	}
	return db.MapPostgresError(tx.Commit(), naturalKeys, nil)
}

func each(ctx context.Context, tx *sql.Tx, query string, scan func(*sql.Rows) error, args ...any) error {
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		if err := scan(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

func execAll(ctx context.Context, tx *sql.Tx, arg any, statements ...string) error {
	for _, statement := range statements {
		if _, err := tx.ExecContext(ctx, statement, arg); err != nil {
			return err
		}
	}
	return nil
}

func newRowID() (uuid.UUID, error) { return uuid.NewV7() }

func NewPublicID(prefix string) string { return prefix + "_" + ids.Hex(publicIDBytes) }

func changed(result sql.Result, err error) error {
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil || n == 0 {
		return errors.Join(err, sharedErrors.NewPreconditionFailedError("the resource changed since it was read"))
	}
	return nil
}

func (a *PostgresRoutingRepositoryAdapter) Get(ctx context.Context, query ports.ResourceQuery) (contracts.Resource, error) {
	items, err := a.load(ctx, query)
	if err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return nil, sharedErrors.NewNotFoundError("resource not found")
	}
	return items[0], nil
}

func (a *PostgresRoutingRepositoryAdapter) List(ctx context.Context, query ports.ResourceQuery) ([]contracts.Resource, error) {
	query.ID = ""
	return a.load(ctx, query)
}

func (a *PostgresRoutingRepositoryAdapter) load(ctx context.Context, query ports.ResourceQuery) ([]contracts.Resource, error) {
	out := []contracts.Resource{}
	err := a.within(ctx, query.TenantID, func(tx *sql.Tx) error {
		scan := func(rows *sql.Rows) error {
			resource := contracts.NewResource(query.Kind)
			h := resource.Base()
			out = append(out, resource)
			return rows.Scan(&h.ID, &h.ClusterID, &h.Environment, &h.Namespace, &h.Name, &h.State, &h.Version, &h.CreatedAt, &h.UpdatedAt)
		}
		if err := each(ctx, tx, fmt.Sprintf(queries.SelectHeads, tables[query.Kind]), scan, query.ClusterID, query.ID); err != nil {
			return err
		}
		for _, resource := range out {
			if err := readChildren(ctx, tx, resource); err != nil {
				return err
			}
		}
		return nil
	})
	return out, err
}

func rowID(ctx context.Context, tx *sql.Tx, resource contracts.Resource) (string, error) {
	var id string
	err := tx.QueryRowContext(ctx, fmt.Sprintf(queries.ResourceRowID, tables[resource.Kind()]), resource.Base().ID).Scan(&id)
	return id, err
}

func insertHead(ctx context.Context, tx *sql.Tx, tenantID string, resource contracts.Resource) error {
	id, err := newRowID()
	if err != nil {
		return err
	}
	h := resource.Base()
	args := []any{tenantID, id, h.ID, h.ClusterID, h.Environment, h.Namespace, h.Name, h.State, h.Version}
	query := fmt.Sprintf(queries.InsertHead, tables[resource.Kind()])
	switch r := resource.(type) {
	case *contracts.DestinationRule:
		query, args = queries.InsertDRHead, append(args, ruleColumns(r)...)
	case *contracts.ServiceEntry:
		query, args = queries.InsertSEHead, append(args, r.Location, r.Resolution)
	}
	_, err = tx.ExecContext(ctx, query, args...)
	return err
}

func ruleColumns(d *contracts.DestinationRule) []any {
	policy, outlier := contracts.ConnectionPolicy{}, contracts.Outlier{}
	if d.TrafficPolicy != nil {
		policy = *d.TrafficPolicy
	}
	if policy.Outlier != nil {
		outlier = *policy.Outlier
	}
	return []any{
		d.Host, policy.LbAlgorithm, policy.MaxConnections, outlier.ConsecutiveErrors, outlier.IntervalMs,
		outlier.BaseEjectionMs, outlier.MaxEjectionPercent,
	}
}

func updateHead(ctx context.Context, tx *sql.Tx, resource contracts.Resource) (sql.Result, error) {
	h := resource.Base()
	query, args := fmt.Sprintf(queries.UpdateHead, tables[resource.Kind()]), []any{h.ID, h.State, h.Version}
	switch r := resource.(type) {
	case *contracts.DestinationRule:
		query, args = queries.UpdateDRHead, append(args, ruleColumns(r)...)
	case *contracts.ServiceEntry:
		query, args = queries.UpdateSEHead, append(args, r.Location, r.Resolution)
	}
	return tx.ExecContext(ctx, query, args...)
}

func saveResource(ctx context.Context, tx *sql.Tx, tenantID string, write contracts.Write) error {
	if policy, ok := write.Resource.(*contracts.AppTrafficPolicy); ok {
		return savePolicy(ctx, tx, tenantID, policy)
	}
	h := write.Resource.Base()
	if h.Version == 1 {
		if err := insertHead(ctx, tx, tenantID, write.Resource); err != nil {
			return err
		}
	} else if err := changed(updateHead(ctx, tx, write.Resource)); err != nil {
		return err
	}
	if h.State != contracts.StateActive {
		return nil
	}
	return writeChildren(ctx, tx, tenantID, write.Resource)
}

func (a *PostgresRoutingRepositoryAdapter) Commit(ctx context.Context, tenantID string, write contracts.Write) error {
	tenant := utils.TenantUUID(tenantID)
	return a.within(ctx, tenant, func(tx *sql.Tx) error {
		if err := saveResource(ctx, tx, tenant, write); err != nil {
			return err
		}
		if err := insertChange(ctx, tx, tenant, write); err != nil {
			return err
		}
		if err := changed(updateChange(ctx, tx, write.Change)); err != nil {
			return err
		}
		return emit(ctx, tx, tenant, write.Change)
	})
}

func insertChange(ctx context.Context, tx *sql.Tx, tenantID string, write contracts.Write) error {
	id, err := newRowID()
	if err != nil {
		return err
	}
	c := write.Change
	_, err = tx.ExecContext(ctx, queries.InsertChange, tenantID, id, c.ID, c.ClusterID, c.Environment, c.ResourceKind, c.ResourceID,
		c.Operation, write.Diff.ManifestBefore, write.Diff.ManifestAfter, c.PlanHash, c.ExpiresAt, c.AuthorID, c.RollbackOf)
	return err
}

func updateChange(ctx context.Context, tx *sql.Tx, c contracts.NetworkChange) (sql.Result, error) {
	return tx.ExecContext(ctx, queries.UpdateChange, c.ID, c.State, c.ApproverID, c.ApprovedAt, c.GitCommit, c.FailureCode, c.Version)
}

func emit(ctx context.Context, tx *sql.Tx, tenantID string, c contracts.NetworkChange) error {
	id, err := newRowID()
	if err != nil {
		return err
	}
	payload, err := json.Marshal(map[string]string{"changeId": c.ID, "state": c.State, "resourceId": c.ResourceID})
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, queries.InsertOutbox, tenantID, id, c.ID, eventChangeType, payload)
	return err
}

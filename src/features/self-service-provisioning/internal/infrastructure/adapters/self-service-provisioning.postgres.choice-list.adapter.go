/*
ALGORITHM & ARCHITECTURE BLUEPRINT: POSTGRESQL CHOICE LIST ADAPTER

 1. Role:
    - Reads and writes tenant choice lists in a tenant transaction under FORCE RLS.
 2. Invariants:
    - Zero inline comments below this header.
*/
package adapters

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/self-service-provisioning/internal/contracts"
	"internal-developer-platform/src/features/self-service-provisioning/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/effect"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

const (
	spanChoiceListList    = "self_service.adapter.choice_list.list"
	spanChoiceListSave    = "self_service.adapter.choice_list.save"
	choiceListUnavailable = "choice list store is unavailable"
)

type PostgresChoiceListAdapter struct {
	db *sql.DB
}

func NewPostgresChoiceListAdapter(conn *sql.DB) *PostgresChoiceListAdapter {
	return &PostgresChoiceListAdapter{db: conn}
}

func choiceListStoreError(err error) error {
	return contracts.WithCause(sharedErrors.NewDownstreamUnavailableError(choiceListUnavailable), instrument.FromExternal(err))
}

func (a *PostgresChoiceListAdapter) ListChoiceLists(ctx context.Context, tenantID string) ([]contracts.ChoiceList, error) {
	return instrument.ClientSpanResult(ctx, spanChoiceListList, func(c context.Context) ([]contracts.ChoiceList, error) {
		tx, err := beginSSPFeatureTx(c, a.db, tenantID)
		if err != nil {
			return nil, choiceListStoreError(err)
		}
		defer func() { _ = tx.Rollback() }()
		rows, err := tx.QueryContext(c, queries.SelectChoiceListsSQL, tenantID)
		if err != nil {
			return nil, choiceListStoreError(err)
		}
		defer func() { _ = rows.Close() }()
		out := []contracts.ChoiceList{}
		for rows.Next() {
			var item contracts.ChoiceList
			var raw []byte
			if err = rows.Scan(&item.Key, &raw, &item.Version, &item.UpdatedAt); err != nil {
				return nil, choiceListStoreError(err)
			}
			if err = json.Unmarshal(raw, &item.Values); err != nil {
				return nil, choiceListStoreError(err)
			}
			out = append(out, item)
		}
		if err = rows.Err(); err != nil {
			return nil, choiceListStoreError(err)
		}
		return out, nil
	}, attribute.String(attrDBSystem, dbSystemPostgres))
}

func (a *PostgresChoiceListAdapter) SaveChoiceList(ctx context.Context, tenantID string, list contracts.ChoiceList) (contracts.ChoiceList, error) {
	return instrument.ClientSpanResult(ctx, spanChoiceListSave, func(c context.Context) (contracts.ChoiceList, error) {
		none := contracts.ChoiceList{}
		raw, err := json.Marshal(list.Values)
		if err != nil {
			return none, choiceListStoreError(err)
		}
		tx, err := beginSSPFeatureTx(c, a.db, tenantID)
		if err != nil {
			return none, choiceListStoreError(err)
		}
		defer func() { _ = tx.Rollback() }()
		err = tx.QueryRowContext(c, queries.UpsertChoiceListSQL, tenantID, list.Key, string(raw), list.Version).Scan(&list.Version, &list.UpdatedAt)
		if errors.Is(err, sql.ErrNoRows) && list.Version == 0 {
			return none, sharedErrors.NewPreconditionRequiredError("If-Match header is required")
		}
		if errors.Is(err, sql.ErrNoRows) {
			return none, sharedErrors.NewPreconditionFailedError("If-Match does not match the current version")
		}
		if err != nil {
			return none, choiceListStoreError(err)
		}
		if err = effect.Commit(c, tx); err != nil {
			return none, choiceListStoreError(err)
		}
		return list, nil
	}, attribute.String(attrDBSystem, dbSystemPostgres))
}

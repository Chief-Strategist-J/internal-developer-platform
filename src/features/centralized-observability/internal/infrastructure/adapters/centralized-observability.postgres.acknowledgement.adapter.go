/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ALERT ACKNOWLEDGEMENT POSTGRES ADAPTER (V.3 role 11)

  - Implements ports.AlertAckStore in the tenant scoped transactions of the connection adapter (same schema and role).
  - Zero inline comments below this header.
*/
package adapters

import (
	"context"
	"database/sql"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	"internal-developer-platform/src/features/centralized-observability/internal/infrastructure/queries"
)

type AlertAckPostgresAdapter struct{ base *ConnectionPostgresAdapter }

func NewAlertAckPostgresAdapter(pool *sql.DB) *AlertAckPostgresAdapter {
	return &AlertAckPostgresAdapter{base: NewConnectionPostgresAdapter(pool)}
}

func (a *AlertAckPostgresAdapter) ListAcknowledgements(ctx context.Context, tenantID string) ([]contracts.AlertAcknowledgement, error) {
	out := []contracts.AlertAcknowledgement{}
	err := a.base.tx(ctx, tenantID, "alert_ack_list", func(ctx context.Context, tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, queries.AlertAckList, tenantID)
		if err != nil {
			return err
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var ack contracts.AlertAcknowledgement
			if err := rows.Scan(&ack.AlertID, &ack.StartsAt, &ack.AcknowledgedBy, &ack.Comment, &ack.AcknowledgedAt); err != nil {
				return err
			}
			out = append(out, ack)
		}
		return rows.Err()
	})
	return out, err
}

func (a *AlertAckPostgresAdapter) SaveAcknowledgement(ctx context.Context, tenantID string, ack contracts.AlertAcknowledgement) error {
	return a.base.tx(ctx, tenantID, "alert_ack_insert", func(ctx context.Context, tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, queries.ConnectionEnsureTenant, tenantID); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, queries.AlertAckInsert, tenantID, ack.AlertID, ack.StartsAt, ack.AcknowledgedBy, ack.Comment)
		return err
	})
}

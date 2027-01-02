/*
ALGORITHM & ARCHITECTURE BLUEPRINT: AUDIT OUTBOX ADAPTER (V.3 role 11, DM-22, DM-30)

 1. Role:
    - Writes audit rows inside the caller's transaction and hands relayed rows to the audit trail.
 2. Invariants:
    - A change and its audit row commit together; delivery is at least once. Zero inline comments below this header.
*/
package adapters

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/google/uuid"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	"internal-developer-platform/src/features/centralized-observability/internal/infrastructure/ports"
	"internal-developer-platform/src/features/centralized-observability/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/messaging"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

func recordAudit(ctx context.Context, tx *sql.Tx, tenantID string, e contracts.AuditEntry) error {
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, queries.AuditOutboxInsert, tenantID, id.String(), e.ActorID, e.Verb, e.TargetType, e.TargetID)
	return err
}

type roomCheck struct {
	tenantID, count string
	limit           int
	message         string
}

func holdRoom(ctx context.Context, tx *sql.Tx, c roomCheck) error {
	if _, err := tx.ExecContext(ctx, queries.LimitLock, c.count+c.tenantID); err != nil {
		return err
	}
	var held int
	if err := tx.QueryRowContext(ctx, c.count, c.tenantID).Scan(&held); err != nil {
		return err
	}
	if held >= c.limit {
		return sharedErrors.NewPlanLimitReachedError("DM-30", c.message)
	}
	return nil
}

type AuditSink struct{ audit ports.ConnectionAuditor }

func NewAuditSink(audit ports.ConnectionAuditor) AuditSink { return AuditSink{audit: audit} }

func (s AuditSink) Publish(ctx context.Context, ev messaging.Event) error {
	raw, err := json.Marshal(ev.Data)
	if err != nil {
		return err
	}
	var data struct {
		ActorID    string `json:"actorId"`
		TargetType string `json:"targetType"`
	}
	if err = json.Unmarshal(raw, &data); err != nil {
		return err
	}
	return s.audit.Record(ctx, ev.TenantID, data.ActorID, ev.Type, data.TargetType, ev.Subject)
}

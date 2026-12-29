/*
ALGORITHM & ARCHITECTURE BLUEPRINT: POLICY-AS-CODE TFP POSTGRES ADAPTER (V.3 role 09)

 1. Role:
    - Queries active TFP policies (DENY, WARN, AUDIT) and stores plan check outcomes with atomic outbox.
 2. Invariants:
    - Zero inline SQL (SQL-0); enforces FORCE RLS tenant scoping via db.BeginFeatureTx.
    - Every function <= 30 non-blank lines; <= 5 parameters; zero inline comments below header.
*/
package adapters

import (
	"context"
	"database/sql"
	"encoding/json"
	"github.com/lib/pq"
	"internal-developer-platform/src/infra/effect"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/policy-as-code/internal/contracts"
	"internal-developer-platform/src/features/policy-as-code/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

func mapTFPDBError(err error) error {
	if err == nil {
		return nil
	}
	mapped := db.MapPostgresError(err, nil, nil)
	if mapped == err {
		return sharedErrors.NewInternalError("database operation failed")
	}
	return fromExternal(mapped)
}

func (a *PostgresPolicyRepositoryAdapter) ListActiveTFPPolicies(ctx context.Context, tenantID string) ([]contracts.PolicyRecord, error) {
	return instrument.ClientSpanResult(ctx, "db.select policies_tfp", func(ctx context.Context) ([]contracts.PolicyRecord, error) {
		tx, err := db.BeginFeatureTx(ctx, a.db, db.FeatureTxScope{Schema: policyDBSchema, Role: policyDBRole, TenantID: tenantID})
		if err != nil {
			return nil, mapTFPDBError(err)
		}
		defer func() { _ = tx.Rollback() }()
		rows, err := tx.QueryContext(ctx, queries.FLOW_LIST_ACTIVE_TFP_POLICIES, tenantID)
		if err != nil {
			return nil, mapTFPDBError(err)
		}
		defer func() { _ = rows.Close() }()
		items, sErr := scanTFPPolicyRows(rows)
		if sErr != nil {
			return nil, sErr
		}
		return items, fromExternal(effect.Commit(ctx, tx))
	})
}

func scanTFPPolicyRows(rows *sql.Rows) ([]contracts.PolicyRecord, error) {
	out := []contracts.PolicyRecord{}
	for rows.Next() {
		var p contracts.PolicyRecord
		var delAt sql.NullTime
		if err := rows.Scan(
			&p.ID, &p.PublicID, &p.TenantID, &p.Source, &p.ExternalID, &p.CorrelationID,
			&p.Name, &p.Description, &p.EnforcementPoint, &p.Severity, &p.LifecycleState,
			&p.RuleExpression, &p.Exceptable, &p.DetectionPair, &p.Version, &p.CreatedAt, &p.UpdatedAt, &delAt,
			(*pq.StringArray)(&p.AppliesToProviders), (*pq.StringArray)(&p.AppliesToTiers), (*[]byte)(&p.Rule),
		); err != nil {
			return nil, mapTFPDBError(err)
		}
		if delAt.Valid {
			t := delAt.Time
			p.DeletedAt = &t
		}
		out = append(out, p)
	}
	return out, fromExternal(rows.Err())
}

func (a *PostgresPolicyRepositoryAdapter) SaveTFPCheckResult(ctx context.Context, checkID string, res contracts.PolicyCheckResult) (contracts.PolicyCheckResult, error) {
	return instrument.ClientSpanResult(ctx, "db.insert terraform_plan_checks", func(ctx context.Context) (contracts.PolicyCheckResult, error) {
		tx, err := db.BeginFeatureTx(ctx, a.db, db.FeatureTxScope{Schema: policyDBSchema, Role: policyDBRole, TenantID: res.TenantID})
		if err != nil {
			return res, mapTFPDBError(err)
		}
		defer func() { _ = tx.Rollback() }()
		resJSON, err := json.Marshal(res.Results)
		if err != nil {
			return res, fromExternal(err)
		}
		if _, err := tx.ExecContext(ctx, queries.FLOW_INSERT_TFP_CHECK, res.TenantID, checkID, res.PlanID, res.Status, string(resJSON), res.EvaluatedAt); err != nil {
			return res, mapTFPDBError(err)
		}
		if err := appendTFPOutbox(ctx, tx, checkID, res); err != nil {
			return res, err
		}
		return res, fromExternal(effect.Commit(ctx, tx))
	})
}

func appendTFPOutbox(ctx context.Context, tx *sql.Tx, checkID string, res contracts.PolicyCheckResult) error {
	return instrument.SpanWithDepth(ctx, contracts.SpanOutboxAppend, instrument.D3, func(ctx context.Context) error {
		carrier := map[string]string{}
		instrument.InjectMap(ctx, carrier)
		headers, err := json.Marshal(carrier)
		if err != nil {
			return sharedErrors.NewInternalError(err.Error())
		}
		evtJSON, err := json.Marshal(map[string]any{"planId": res.PlanID, "status": res.Status})
		if err != nil {
			return fromExternal(err)
		}
		eventID := uuid.NewString()
		if _, err := tx.ExecContext(ctx, queries.FLOW_INSERT_TFP_OUTBOX, eventID, res.TenantID, checkID, "policy-as-code.tfp.checked.v1", string(evtJSON), res.EvaluatedAt, string(headers)); err != nil {
			return mapTFPDBError(err)
		}
		instrument.AddEvent(ctx, contracts.EventOutboxAppended, attribute.String("event.id", eventID))
		return nil
	})
}

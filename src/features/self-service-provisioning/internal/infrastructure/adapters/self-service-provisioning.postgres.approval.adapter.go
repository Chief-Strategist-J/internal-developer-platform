/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SELF-SERVICE PROVISIONING APPROVAL ADAPTERS (V.3 role 11)

 1. Role:
    - Persists and verifies INV-09 approvals (approver != requester, expiry, aggregate period budget) and INV-10/EC-09 plan pinning.
 2. Invariants:
    - Uses RunTracedClient / WithClientSpan (SpanKindClient); atomic APPROVED -> CONSUMED transition.
    - Zero inline comments below this header.
*/
package adapters

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	stderrors "errors"
	"fmt"
	"internal-developer-platform/src/infra/effect"
	"strings"
	"time"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/self-service-provisioning/internal/contracts"
	"internal-developer-platform/src/features/self-service-provisioning/internal/domain/rules"
	"internal-developer-platform/src/features/self-service-provisioning/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/errors"
)

type PostgresProvisioningApprovalAdapter struct {
	db *sql.DB
}

func NewPostgresProvisioningApprovalAdapter(db *sql.DB) *PostgresProvisioningApprovalAdapter {
	return &PostgresProvisioningApprovalAdapter{db: db}
}

func (a *PostgresProvisioningApprovalAdapter) RecordApproval(ctx context.Context, approval contracts.ApprovalRecord) error {
	return observability.WithClientSpan(ctx, "self_service.approval.postgres.record", func(ctx context.Context) error {
		if a.db == nil {
			return errors.NewInternalError("provisioning approval database connection is nil")
		}
		if strings.TrimSpace(approval.RequesterID) == "" || strings.TrimSpace(approval.ApproverID) == "" || strings.EqualFold(strings.TrimSpace(approval.RequesterID), strings.TrimSpace(approval.ApproverID)) {
			return errors.NewForbiddenError("self-approval is forbidden: approver must differ from requester")
		}
		return a.insertApproval(ctx, normalizeApproval(approval))
	}, attribute.String("db.system", "postgresql"), attribute.String("approval.id", approval.ID))
}

func normalizeApproval(a contracts.ApprovalRecord) contracts.ApprovalRecord {
	if a.PublicID == "" {
		sum := sha256.Sum256([]byte(a.ID + ":" + a.TenantID + ":" + a.PlanHash))
		a.PublicID = "sspa_" + hex.EncodeToString(sum[:13])
	}
	if a.BudgetUnits <= 0 {
		a.BudgetUnits = 1
	}
	if a.Status == "" {
		a.Status = "APPROVED"
	}
	return a
}

func (a *PostgresProvisioningApprovalAdapter) insertApproval(ctx context.Context, approval contracts.ApprovalRecord) error {
	tx, err := beginSSPFeatureTx(ctx, a.db, approval.TenantID)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, queries.InsertProvisioningApprovalSQL, approval.ID, approval.PublicID, approval.TenantID, approval.RequesterID, approval.ApproverID, approval.PlanHash, approval.TemplateSHA, approval.PolicySHA, approval.BudgetUnits, approval.Status, approval.ExpiresAt); err != nil {
		return contracts.WithCause(err, instrument.FromExternal(err))
	}
	if cErr := effect.Commit(ctx, tx); cErr != nil {
		return contracts.WithCause(cErr, instrument.FromExternal(cErr))
	}
	return nil
}

func (a *PostgresProvisioningApprovalAdapter) VerifyAndConsumeApproval(ctx context.Context, approvalID string, expectedPlan contracts.PinnedPlan, maxPeriodBudget int) error {
	return observability.WithClientSpan(ctx, "self_service.approval.postgres.verify_consume", func(ctx context.Context) error {
		if a.db == nil {
			return errors.NewInternalError("provisioning approval database connection is nil")
		}
		return a.consumeApprovalTx(ctx, approvalID, expectedPlan, maxPeriodBudget)
	}, attribute.String("db.system", "postgresql"), attribute.String("approval.id", approvalID))
}

func (a *PostgresProvisioningApprovalAdapter) consumeApprovalTx(ctx context.Context, approvalID string, expectedPlan contracts.PinnedPlan, maxPeriodBudget int) error {
	tx, err := beginSSPFeatureTx(ctx, a.db, "")
	if err != nil {
		return fmt.Errorf("failed to begin approval transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	rec, err := loadApprovalForUpdate(ctx, tx, approvalID)
	if err != nil {
		return err
	}
	var periodUsed int
	if err := tx.QueryRowContext(ctx, queries.SumConsumedApprovalBudget30dSQL, rec.TenantID).Scan(&periodUsed); err != nil {
		return contracts.WithCause(err, instrument.FromExternal(err))
	}
	if err := instrument.SpanWithDepth(ctx, "self_service.rules.approval_and_pin", instrument.D3, func(context.Context) error {
		return rules.ValidateApprovalAndPin(rec, expectedPlan, periodUsed, maxPeriodBudget, time.Now())
	}); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, queries.ConsumeProvisioningApprovalSQL, approvalID, rec.TenantID); err != nil {
		return contracts.WithCause(err, instrument.FromExternal(err))
	}
	if cErr := effect.Commit(ctx, tx); cErr != nil {
		return contracts.WithCause(cErr, instrument.FromExternal(cErr))
	}
	return nil
}

func loadApprovalForUpdate(ctx context.Context, tx *sql.Tx, approvalID string) (contracts.ApprovalRecord, error) {
	var rec contracts.ApprovalRecord
	err := tx.QueryRowContext(ctx, queries.SelectApprovalForUpdateSQL, approvalID).Scan(
		&rec.ID, &rec.PublicID, &rec.TenantID, &rec.RequesterID, &rec.ApproverID,
		&rec.PlanHash, &rec.TemplateSHA, &rec.PolicySHA, &rec.BudgetUnits, &rec.Status, &rec.ExpiresAt,
	)
	if err == nil {
		return rec, nil
	}
	if stderrors.Is(err, sql.ErrNoRows) {
		return rec, errors.NewNotFoundError("approval record not found")
	}
	return rec, contracts.WithCause(err, instrument.FromExternal(err))
}

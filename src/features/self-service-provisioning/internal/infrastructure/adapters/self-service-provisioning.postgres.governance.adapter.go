/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SELF-SERVICE PROVISIONING GOVERNANCE ADAPTERS (V.3 role 11)

 1. Role:
    - Persists INV-02 operation IDs, INV-06 retention decisions, INV-07 DNS cooldowns, EC-13 saga locks, and Section C sweeper queries.
 2. Invariants:
    - Uses RunTracedClient / WithClientSpan (SpanKindClient); zero inline comments below this header.
*/
package adapters

import (
	"context"
	"database/sql"
	"fmt"
	"internal-developer-platform/src/infra/effect"
	"time"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/self-service-provisioning/internal/contracts"
	"internal-developer-platform/src/features/self-service-provisioning/internal/domain/rules"
	"internal-developer-platform/src/features/self-service-provisioning/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/errors"
)

type PostgresProvisioningGovernanceAdapter struct {
	db *sql.DB
}

func NewPostgresProvisioningGovernanceAdapter(db *sql.DB) *PostgresProvisioningGovernanceAdapter {
	return &PostgresProvisioningGovernanceAdapter{db: db}
}

func (a *PostgresProvisioningGovernanceAdapter) RecordOperationID(ctx context.Context, intentID string, operationID string) error {
	return observability.WithClientSpan(ctx, "self_service.governance.postgres.record_op", func(ctx context.Context) error {
		if a.db == nil {
			return errors.NewInternalError("governance db is nil")
		}
		tx, err := beginSSPFeatureTx(ctx, a.db, "")
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback() }()
		if _, err := tx.ExecContext(ctx, queries.UpdateIntentOperationIDSQL, intentID, operationID); err != nil {
			return contracts.WithCause(err, instrument.FromExternal(err))
		}
		if cErr := effect.Commit(ctx, tx); cErr != nil {
			return contracts.WithCause(cErr, instrument.FromExternal(cErr))
		}
		return nil
	}, attribute.String("db.system", "postgresql"), attribute.String("intent.id", intentID))
}

func (a *PostgresProvisioningGovernanceAdapter) RecordRetentionDecision(ctx context.Context, d contracts.RetentionDecision) error {
	return observability.WithClientSpan(ctx, "self_service.governance.postgres.record_retention", func(ctx context.Context) error {
		if a.db == nil {
			return errors.NewInternalError("governance db is nil")
		}
		tx, err := beginSSPFeatureTx(ctx, a.db, d.TenantID)
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback() }()
		if _, err := tx.ExecContext(ctx, queries.InsertRetentionDecisionSQL, d.ID, d.TenantID, d.ResourceID, d.ResourceClass, d.Decision, d.DecidedBy); err != nil {
			return contracts.WithCause(err, instrument.FromExternal(err))
		}
		if cErr := effect.Commit(ctx, tx); cErr != nil {
			return contracts.WithCause(cErr, instrument.FromExternal(cErr))
		}
		return nil
	}, attribute.String("db.system", "postgresql"), attribute.String("resource.id", d.ResourceID))
}

func (a *PostgresProvisioningGovernanceAdapter) HasRetentionDecision(ctx context.Context, tenantID string, resourceID string) (bool, error) {
	return observability.RunTracedClient(ctx, "self_service.governance.postgres.has_retention", func(ctx context.Context) (bool, error) {
		if a.db == nil {
			return false, errors.NewInternalError("governance db is nil")
		}
		tx, err := beginSSPFeatureTx(ctx, a.db, tenantID)
		if err != nil {
			return false, err
		}
		defer func() { _ = tx.Rollback() }()
		var count int
		if err := tx.QueryRowContext(ctx, queries.CountRetentionDecisionSQL, tenantID, resourceID).Scan(&count); err != nil {
			return false, contracts.WithCause(err, instrument.FromExternal(err))
		}
		if cErr := effect.Commit(ctx, tx); cErr != nil {
			return false, contracts.WithCause(cErr, instrument.FromExternal(cErr))
		}
		return count > 0, nil
	}, attribute.String("db.system", "postgresql"), attribute.String("resource.id", resourceID))
}

func (a *PostgresProvisioningGovernanceAdapter) EnterDNSCooldown(ctx context.Context, tenantID string, dnsName string, cooldown time.Duration) error {
	return observability.WithClientSpan(ctx, "self_service.governance.postgres.dns_cooldown", func(ctx context.Context) error {
		if a.db == nil {
			return errors.NewInternalError("governance db is nil")
		}
		tx, err := beginSSPFeatureTx(ctx, a.db, tenantID)
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback() }()
		norm := rules.NormalizeResourceName(dnsName)
		until := time.Now().Add(cooldown)
		if _, err := tx.ExecContext(ctx, queries.UpsertDNSCooldownSQL, norm, tenantID, until); err != nil {
			return contracts.WithCause(err, instrument.FromExternal(err))
		}
		if cErr := effect.Commit(ctx, tx); cErr != nil {
			return contracts.WithCause(cErr, instrument.FromExternal(cErr))
		}
		return nil
	}, attribute.String("db.system", "postgresql"), attribute.String("dns.name", dnsName))
}

func (a *PostgresProvisioningGovernanceAdapter) IsDNSInCooldown(ctx context.Context, dnsName string) (bool, error) {
	return observability.RunTracedClient(ctx, "self_service.governance.postgres.check_dns_cooldown", func(ctx context.Context) (bool, error) {
		if a.db == nil {
			return false, errors.NewInternalError("governance db is nil")
		}
		tx, err := beginSSPFeatureTx(ctx, a.db, "")
		if err != nil {
			return false, err
		}
		defer func() { _ = tx.Rollback() }()
		norm := rules.NormalizeResourceName(dnsName)
		var count int
		if err := tx.QueryRowContext(ctx, queries.CountActiveDNSCooldownSQL, norm).Scan(&count); err != nil {
			return false, contracts.WithCause(err, instrument.FromExternal(err))
		}
		if cErr := effect.Commit(ctx, tx); cErr != nil {
			return false, contracts.WithCause(cErr, instrument.FromExternal(cErr))
		}
		return count > 0, nil
	}, attribute.String("db.system", "postgresql"), attribute.String("dns.name", dnsName))
}

func (a *PostgresProvisioningGovernanceAdapter) AcquireSagaLock(ctx context.Context, serviceKey string, tenantID string, operation string) error {
	return observability.WithClientSpan(ctx, "self_service.governance.postgres.acquire_saga_lock", func(ctx context.Context) error {
		if a.db == nil {
			return errors.NewInternalError("governance db is nil")
		}
		tx, err := beginSSPFeatureTx(ctx, a.db, tenantID)
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback() }()
		res, err := tx.ExecContext(ctx, queries.AcquireSagaLockSQL, serviceKey, tenantID, operation)
		if err != nil {
			return contracts.WithCause(err, instrument.FromExternal(err))
		}
		if rows, _ := res.RowsAffected(); rows == 0 {
			return errors.NewConflictError(fmt.Sprintf("EC-13: service %s already has an active saga lock", serviceKey))
		}
		if cErr := effect.Commit(ctx, tx); cErr != nil {
			return contracts.WithCause(cErr, instrument.FromExternal(cErr))
		}
		return nil
	}, attribute.String("db.system", "postgresql"), attribute.String("service.key", serviceKey))
}

func (a *PostgresProvisioningGovernanceAdapter) ReleaseSagaLock(ctx context.Context, serviceKey string, finalState string) error {
	return observability.WithClientSpan(ctx, "self_service.governance.postgres.release_saga_lock", func(ctx context.Context) error {
		if a.db == nil {
			return errors.NewInternalError("governance db is nil")
		}
		tx, err := beginSSPFeatureTx(ctx, a.db, "")
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback() }()
		if _, err := tx.ExecContext(ctx, queries.ReleaseSagaLockSQL, serviceKey, finalState); err != nil {
			return contracts.WithCause(err, instrument.FromExternal(err))
		}
		if cErr := effect.Commit(ctx, tx); cErr != nil {
			return contracts.WithCause(cErr, instrument.FromExternal(cErr))
		}
		return nil
	}, attribute.String("db.system", "postgresql"), attribute.String("service.key", serviceKey))
}

func (a *PostgresProvisioningGovernanceAdapter) RunSweeper(ctx context.Context) (*contracts.SweeperReport, error) {
	return observability.RunTracedClient(ctx, "self_service.governance.postgres.sweeper", func(ctx context.Context) (*contracts.SweeperReport, error) {
		if a.db == nil {
			return nil, errors.NewInternalError("governance db is nil")
		}
		tx, err := beginSSPFeatureTx(ctx, a.db, "")
		if err != nil {
			return nil, err
		}
		defer func() { _ = tx.Rollback() }()
		untracked, err := collectSingleColumnStrings(ctx, tx, queries.SweepUntrackedIntentsSQL)
		if err != nil {
			return nil, contracts.WithCause(err, instrument.FromExternal(err))
		}
		dups, err := collectSingleColumnStrings(ctx, tx, queries.SweepDuplicateReadyTargetsSQL)
		if err != nil {
			return nil, contracts.WithCause(err, instrument.FromExternal(err))
		}
		if err := effect.Commit(ctx, tx); err != nil {
			return nil, contracts.WithCause(err, instrument.FromExternal(err))
		}
		return &contracts.SweeperReport{UntrackedIntents: untracked, DuplicateTargets: dups}, nil
	}, attribute.String("db.system", "postgresql"))
}

func collectSingleColumnStrings(ctx context.Context, tx *sql.Tx, query string) ([]string, error) {
	rows, err := tx.QueryContext(ctx, query)
	if err != nil {
		return nil, contracts.WithCause(err, instrument.FromExternal(err))
	}
	defer func() { _ = rows.Close() }()
	out := make([]string, 0)
	for rows.Next() {
		var val string
		if scanErr := rows.Scan(&val); scanErr != nil {
			return nil, contracts.WithCause(scanErr, instrument.FromExternal(scanErr))
		}
		out = append(out, val)
	}
	rowsErr := rows.Err()
	return out, contracts.WithCause(rowsErr, instrument.FromExternal(rowsErr))
}

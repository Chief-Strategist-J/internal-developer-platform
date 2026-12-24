/*
ALGORITHM & ARCHITECTURE BLUEPRINT: PLATFORM REGIME POSTGRES REPOSITORY ADAPTER

1. Database Adapter:
  - Implements PlatformRegimeRepositoryPort against PostgreSQL with connection pool safety.
  - Enforces transactional supersede on new active policies.
  - Zero comments inside method bodies.
*/
package adapters

import (
	"context"
	"database/sql"
	"encoding/json"
	"internal-developer-platform/src/infra/effect"
	"time"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/platform-regime/internal/contracts"
	"internal-developer-platform/src/features/platform-regime/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/errors"
)

type PostgresPlatformRegimeRepositoryAdapter struct {
	db *sql.DB
}

func NewPostgresPlatformRegimeRepositoryAdapter(db *sql.DB) *PostgresPlatformRegimeRepositoryAdapter {
	return &PostgresPlatformRegimeRepositoryAdapter{db: db}
}

func (p *PostgresPlatformRegimeRepositoryAdapter) Save(ctx context.Context, record contracts.PlatformRegimePolicyRecord) error {
	start := time.Now()
	err := instrument.ClientSpan(ctx, "db.insert platform_regime_policies", func(ctx context.Context) error {
		if err := p.ensureReady(ctx, "INSERT", record.TenantID); err != nil {
			return err
		}
		regionsJSON, err := marshalResidencyRegions(record.DataResidencyRegions)
		if err != nil {
			return err
		}
		return p.saveInTx(ctx, record, regionsJSON)
	})
	recordDBTelemetry("save", start, err)
	return err
}

func (p *PostgresPlatformRegimeRepositoryAdapter) GetActive(ctx context.Context, tenantID string) (*contracts.PlatformRegimePolicyRecord, error) {
	start := time.Now()
	rec, err := instrument.ClientSpanResult(ctx, "db.select platform_regime_policies.active", func(ctx context.Context) (*contracts.PlatformRegimePolicyRecord, error) {
		if err := p.ensureReady(ctx, "SELECT", tenantID); err != nil {
			return nil, err
		}
		rec, err := p.queryOneInTx(ctx, tenantID, queries.FlowSelectActiveRegime, tenantID)
		if errors.IsNotFoundError(err) {
			return nil, nil
		}
		return rec, err
	})
	recordDBTelemetry("get_active", start, err)
	if rec == nil && err == nil {
		return nil, mapRegimeScanError(sql.ErrNoRows)
	}
	return rec, err
}

func (p *PostgresPlatformRegimeRepositoryAdapter) GetByID(ctx context.Context, tenantID string, id string) (*contracts.PlatformRegimePolicyRecord, error) {
	start := time.Now()
	rec, err := instrument.ClientSpanResult(ctx, "db.select platform_regime_policies.by_id", func(ctx context.Context) (*contracts.PlatformRegimePolicyRecord, error) {
		if err := p.ensureReady(ctx, "SELECT", tenantID); err != nil {
			return nil, err
		}
		return p.queryOneInTx(ctx, tenantID, queries.FlowSelectRegimeByID, tenantID, id)
	})
	recordDBTelemetry("get_by_id", start, err)
	return rec, err
}

func (p *PostgresPlatformRegimeRepositoryAdapter) queryOneInTx(ctx context.Context, tenantID, query string, args ...any) (*contracts.PlatformRegimePolicyRecord, error) {
	tx, err := db.BeginFeatureTx(ctx, p.db, db.FeatureTxScope{Schema: "platform_regime", Role: "svc_platform_regime", TenantID: tenantID})
	if err != nil {
		return nil, instrument.Originate("internal", errors.NewInternalError("failed to begin transaction", err))
	}
	defer func() { _ = tx.Rollback() }()
	rec, err := scanRegimeRecord(tx.QueryRowContext(ctx, query, args...))
	if err != nil {
		return nil, err
	}
	return rec, instrument.FromExternal(effect.Commit(ctx, tx))
}

func (p *PostgresPlatformRegimeRepositoryAdapter) ensureReady(ctx context.Context, op string, tenantID string) error {
	instrument.SetAttrs(ctx,
		attribute.String("db.system", "postgresql"),
		attribute.String("db.operation", op),
		attribute.String("db.sql.table", "platform_regime.platform_regime_policies"),
		attribute.String("tenant.id", tenantID),
	)
	if p == nil || p.db == nil {
		return instrument.Originate("unavailable", errors.NewDownstreamUnavailableError("postgres regime repository unavailable: fail-closed"))
	}
	return instrument.Originate("unavailable", resilience.ValidateDeadlineBudget(ctx, 50*time.Millisecond, 0))
}

func recordDBTelemetry(op string, start time.Time, err error) {
	if err != nil && !errors.IsNotFoundError(err) {
		observability.RecordIntegrationCall("platform-regime.postgres", op, "error", "unavailable", time.Since(start))
		return
	}
	observability.RecordIntegrationCall("platform-regime.postgres", op, "success", "", time.Since(start))
}

func marshalResidencyRegions(regions []string) ([]byte, error) {
	regionsJSON, err := json.Marshal(regions)
	if err != nil {
		return nil, instrument.Originate("internal", errors.NewInternalError("failed to serialize data residency regions", err))
	}
	return regionsJSON, nil
}

func (p *PostgresPlatformRegimeRepositoryAdapter) saveInTx(ctx context.Context, record contracts.PlatformRegimePolicyRecord, regionsJSON []byte) error {
	tx, err := db.BeginFeatureTx(ctx, p.db, db.FeatureTxScope{Schema: "platform_regime", Role: "svc_platform_regime", TenantID: record.TenantID})
	if err != nil {
		return instrument.Originate("internal", errors.NewInternalError("failed to begin transaction", err))
	}
	defer func() { _ = tx.Rollback() }()
	if err := execInsertRegimePolicy(ctx, tx, record, regionsJSON); err != nil {
		return err
	}
	if err := supersedePreviousActive(ctx, tx, record); err != nil {
		return err
	}
	if err := effect.Commit(ctx, tx); err != nil {
		return instrument.Originate("internal", errors.NewInternalError("failed to commit transaction", err))
	}
	return nil
}

func execInsertRegimePolicy(ctx context.Context, tx *sql.Tx, record contracts.PlatformRegimePolicyRecord, regionsJSON []byte) error {
	_, err := tx.ExecContext(ctx, queries.FlowInsertRegimePolicy,
		record.ID, record.PublicID, record.TenantID, record.Source, record.ExternalID, record.CorrelationID,
		record.Jurisdiction, record.AuditRetentionDays, regionsJSON, record.KMSKeyCustodyMode,
		record.RTOMinutesTier0, record.RPOMinutesTier0, record.RTOMinutesTier1, record.RPOMinutesTier1,
		record.ClusterMode, record.PrimaryRegionCount, record.StandbyRegionCount, record.TenantIsolationMode,
		record.Status, record.Version, record.CreatedAt, record.UpdatedAt,
	)
	if err != nil {
		return instrument.Originate("conflict", errors.NewConflictError("failed to insert platform regime record: "+err.Error()))
	}
	return nil
}

func supersedePreviousActive(ctx context.Context, tx *sql.Tx, record contracts.PlatformRegimePolicyRecord) error {
	if record.Status != contracts.RegimeStatusActive {
		return nil
	}
	return instrument.ClientSpan(ctx, "db.update platform_regime_policies.supersede", func(ctx context.Context) error {
		if _, err := tx.ExecContext(ctx, queries.FlowSupersedePreviousActive, record.TenantID, record.ID); err != nil {
			return instrument.Originate("internal", errors.NewInternalError("failed to supersede previous active regime", err))
		}
		return nil
	},
		attribute.String("db.system", "postgresql"),
		attribute.String("db.operation", "UPDATE"),
		attribute.String("db.sql.table", "platform_regime.platform_regime_policies"),
		attribute.String("tenant.id", record.TenantID),
	)
}

func scanRegimeRecord(row *sql.Row) (*contracts.PlatformRegimePolicyRecord, error) {
	var rec contracts.PlatformRegimePolicyRecord
	var regionsRaw []byte
	err := row.Scan(
		&rec.ID, &rec.PublicID, &rec.TenantID, &rec.Source, &rec.ExternalID, &rec.CorrelationID,
		&rec.Jurisdiction, &rec.AuditRetentionDays, &regionsRaw, &rec.KMSKeyCustodyMode,
		&rec.RTOMinutesTier0, &rec.RPOMinutesTier0, &rec.RTOMinutesTier1, &rec.RPOMinutesTier1,
		&rec.ClusterMode, &rec.PrimaryRegionCount, &rec.StandbyRegionCount, &rec.TenantIsolationMode,
		&rec.Status, &rec.Version, &rec.CreatedAt, &rec.UpdatedAt,
	)
	if err != nil {
		return nil, mapRegimeScanError(err)
	}
	rec.DataResidencyRegions, err = decodeResidencyRegions(regionsRaw)
	if err != nil {
		return nil, err
	}
	return &rec, nil
}

func mapRegimeScanError(err error) error {
	if err == sql.ErrNoRows {
		return instrument.Originate("not_found", errors.NewNotFoundError("platform regime policy not found"))
	}
	return instrument.Originate("internal", errors.NewInternalError("failed to scan regime policy row", err))
}

func decodeResidencyRegions(regionsRaw []byte) ([]string, error) {
	if len(regionsRaw) == 0 {
		return nil, nil
	}
	var regions []string
	if err := json.Unmarshal(regionsRaw, &regions); err != nil {
		return nil, instrument.Originate("internal", errors.NewInternalError("failed to deserialize data residency regions", err))
	}
	return regions, nil
}

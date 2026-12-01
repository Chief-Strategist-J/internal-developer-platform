/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IMAGE SECURITY POSTGRES ADAPTER (V.3 role 09, D-01, D-02, OB v4.0)

 1. Role:
    - Concrete PostgreSQL persistence adapter for image_scans, image_scan_transitions,
      security_waivers, and runtime_digest_inventory with tenant RLS context.
 2. Invariants:
    - Every public method wraps its DB operation in a CLIENT span named "db.{operation} {table}" (OB-10).
    - Sets app.current_tenant in transaction before every query.
    - Maps SQLSTATE violations (23505, 23514) to typed domain errors.
    - Zero inline comments below this header.
*/
package adapters

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"time"

	"github.com/lib/pq"
	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/image-security/internal/contracts"
	"internal-developer-platform/src/features/image-security/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

type PostgresRepositoryAdapter struct {
	db *sql.DB
}

func NewPostgresRepositoryAdapter(db *sql.DB) *PostgresRepositoryAdapter {
	return &PostgresRepositoryAdapter{db: db}
}

func generatePublicID(prefix string) string {
	b := make([]byte, 13)
	_, _ = rand.Read(b)
	return prefix + "_" + hex.EncodeToString(b)
}

func mapPGError(err error) error {
	var pqErr *pq.Error
	if errors.As(err, &pqErr) {
		if pqErr.Code == "23505" {
			return sharedErrors.NewConflictError(pqErr.Message)
		}
		if pqErr.Code == "23514" || pqErr.Code == "23502" {
			return sharedErrors.NewValidationError(pqErr.Message)
		}
	}
	return sharedErrors.NewInternalError(err.Error())
}

func (a *PostgresRepositoryAdapter) withTenantTx(ctx context.Context, tenantID string, fn func(tx *sql.Tx) error) error {
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return sharedErrors.NewInternalError(err.Error())
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, "SELECT set_config('app.current_tenant', $1, true)", tenantID); err != nil {
		return sharedErrors.NewInternalError(err.Error())
	}
	if err := fn(tx); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return sharedErrors.NewInternalError(err.Error())
	}
	return nil
}

func (a *PostgresRepositoryAdapter) GetActiveWaiver(ctx context.Context, tenantID string, imageDigest string, cveID string) (*contracts.SecurityExceptionWaiver, error) {
	return instrument.ClientSpanResult(ctx, "db.select security_waivers", func(ctx context.Context) (*contracts.SecurityExceptionWaiver, error) {
		instrument.SetAttrs(ctx,
			attribute.String("db.system", "postgresql"),
			attribute.String("db.operation", "SELECT"),
			attribute.String("db.sql.table", "image_security.security_waivers"),
			attribute.String("tenant.id", tenantID),
		)
		var waiver contracts.SecurityExceptionWaiver
		err := a.withTenantTx(ctx, tenantID, func(tx *sql.Tx) error {
			row := tx.QueryRowContext(ctx, `
				SELECT id, cve_id, approved_by, reason, compensating_controls, expires_at
				FROM image_security.security_waivers
				WHERE tenant_id = $1 AND image_digest = $2 AND cve_id = $3 AND expires_at > NOW()
				LIMIT 1`, tenantID, imageDigest, cveID)
			scanErr := row.Scan(&waiver.ExceptionID, &waiver.CVEID, &waiver.ApprovedBy, &waiver.Reason, &waiver.Compensating, &waiver.ExpiresAt)
			if errors.Is(scanErr, sql.ErrNoRows) {
				return nil
			}
			if scanErr != nil {
				return mapPGError(scanErr)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
		if waiver.ExceptionID == "" {
			return nil, nil
		}
		return &waiver, nil
	})
}

func (a *PostgresRepositoryAdapter) SaveWaiver(ctx context.Context, tenantID string, imageDigest string, waiver contracts.SecurityExceptionWaiver) error {
	return instrument.ClientSpan(ctx, "db.upsert security_waivers", func(ctx context.Context) error {
		instrument.SetAttrs(ctx,
			attribute.String("db.system", "postgresql"),
			attribute.String("db.operation", "INSERT ON CONFLICT DO UPDATE"),
			attribute.String("db.sql.table", "image_security.security_waivers"),
			attribute.String("tenant.id", tenantID),
		)
		pubID := generatePublicID("iwaiv")
		return a.withTenantTx(ctx, tenantID, func(tx *sql.Tx) error {
			_, err := tx.ExecContext(ctx, `
				INSERT INTO image_security.security_waivers (
					id, public_id, tenant_id, image_digest, cve_id, approved_by, reason, compensating_controls, expires_at
				) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
				ON CONFLICT (tenant_id, image_digest, cve_id)
				DO UPDATE SET approved_by = EXCLUDED.approved_by,
				              reason = EXCLUDED.reason,
				              compensating_controls = EXCLUDED.compensating_controls,
				              expires_at = EXCLUDED.expires_at,
				              version = image_security.security_waivers.version + 1,
				              updated_at = NOW()`,
				waiver.ExceptionID, pubID, tenantID, imageDigest, waiver.CVEID, waiver.ApprovedBy, waiver.Reason, waiver.Compensating, waiver.ExpiresAt.UTC())
			if err != nil {
				return mapPGError(err)
			}
			return nil
		})
	})
}

func (a *PostgresRepositoryAdapter) SaveScanRecord(ctx context.Context, record contracts.StoredScanRecord) error {
	return instrument.ClientSpan(ctx, "db.insert image_scans", func(ctx context.Context) error {
		if record.PublicID == "" {
			record.PublicID = generatePublicID("iscan")
		}
		instrument.SetAttrs(ctx,
			attribute.String("db.system", "postgresql"),
			attribute.String("db.operation", "INSERT"),
			attribute.String("db.sql.table", "image_security.image_scans"),
			attribute.String("tenant.id", record.TenantID),
		)
		return a.withTenantTx(ctx, record.TenantID, func(tx *sql.Tx) error {
			_, err := tx.ExecContext(ctx, `
				INSERT INTO image_security.image_scans (
					id, public_id, tenant_id, namespace, image_repository, image_digest,
					status, admitted, block_reason, highest_priority,
					prio0_count, prio1_count, prio2_count, prio_u_count,
					secrets_count, has_valid_sbom, waiver_applied
				) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17)`,
				record.ID, record.PublicID, record.TenantID, record.Namespace, record.ImageRepository, record.ImageDigest,
				string(record.Status), record.Admitted, record.BlockReason, string(record.HighestPriority),
				record.Prio0Count, record.Prio1Count, record.Prio2Count, record.PrioUCount,
				record.SecretsCount, record.HasValidSBOM, record.WaiverApplied)
			if err != nil {
				return mapPGError(err)
			}
			_, err = tx.ExecContext(ctx, `
				INSERT INTO image_security.image_scan_transitions (
					id, tenant_id, scan_id, from_status, to_status, reason
				) VALUES ($1, $2, $3, $4, $5, $6)`,
				generatePublicID("itran"), record.TenantID, record.ID, string(contracts.ScanStatusScanning), string(record.Status), record.BlockReason)
			if err != nil {
				return mapPGError(err)
			}
			instrument.AddEvent(ctx, "snapshot.repository",
				attribute.String("db.statement", "INSERT image_scans + image_scan_transitions"),
				attribute.Int("db.rows_affected", 2),
			)
			return nil
		})
	})
}

func (a *PostgresRepositoryAdapter) GetLatestScanByDigest(ctx context.Context, tenantID string, imageDigest string) (*contracts.StoredScanRecord, error) {
	return instrument.ClientSpanResult(ctx, "db.select image_scans", func(ctx context.Context) (*contracts.StoredScanRecord, error) {
		instrument.SetAttrs(ctx,
			attribute.String("db.system", "postgresql"),
			attribute.String("db.operation", "SELECT"),
			attribute.String("db.sql.table", "image_security.image_scans"),
			attribute.String("tenant.id", tenantID),
		)
		var rec contracts.StoredScanRecord
		err := a.withTenantTx(ctx, tenantID, func(tx *sql.Tx) error {
			row := tx.QueryRowContext(ctx, `
				SELECT id, public_id, tenant_id, namespace, image_repository, image_digest,
				       status, admitted, block_reason, highest_priority,
				       prio0_count, prio1_count, prio2_count, prio_u_count,
				       secrets_count, has_valid_sbom, waiver_applied, created_at
				FROM image_security.image_scans
				WHERE tenant_id = $1 AND image_digest = $2
				ORDER BY created_at DESC LIMIT 1`, tenantID, imageDigest)
			var statusStr, prioStr string
			scanErr := row.Scan(
				&rec.ID, &rec.PublicID, &rec.TenantID, &rec.Namespace, &rec.ImageRepository, &rec.ImageDigest,
				&statusStr, &rec.Admitted, &rec.BlockReason, &prioStr,
				&rec.Prio0Count, &rec.Prio1Count, &rec.Prio2Count, &rec.PrioUCount,
				&rec.SecretsCount, &rec.HasValidSBOM, &rec.WaiverApplied, &rec.CreatedAt)
			if errors.Is(scanErr, sql.ErrNoRows) {
				return nil
			}
			if scanErr != nil {
				return mapPGError(scanErr)
			}
			rec.Status = contracts.ScanStatus(statusStr)
			rec.HighestPriority = contracts.PriorityClass(prioStr)
			return nil
		})
		if err != nil {
			return nil, err
		}
		if rec.ID == "" {
			return nil, nil
		}
		return &rec, nil
	})
}

func (a *PostgresRepositoryAdapter) UpsertRuntimeInventory(ctx context.Context, entry contracts.RuntimeDigestInventoryEntry) error {
	return instrument.ClientSpan(ctx, "db.upsert runtime_digest_inventory", func(ctx context.Context) error {
		if entry.LastScannedAt.IsZero() {
			entry.LastScannedAt = time.Now().UTC()
		}
		instrument.SetAttrs(ctx,
			attribute.String("db.system", "postgresql"),
			attribute.String("db.operation", "INSERT ON CONFLICT DO UPDATE"),
			attribute.String("db.sql.table", "image_security.runtime_digest_inventory"),
			attribute.String("tenant.id", entry.TenantID),
		)
		return a.withTenantTx(ctx, entry.TenantID, func(tx *sql.Tx) error {
			_, err := tx.ExecContext(ctx, `
				INSERT INTO image_security.runtime_digest_inventory (
					id, tenant_id, cluster_id, namespace, workload_name, slot, image_digest, last_scanned_at
				) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
				ON CONFLICT (tenant_id, cluster_id, namespace, workload_name, slot)
				DO UPDATE SET image_digest = EXCLUDED.image_digest,
				              last_scanned_at = EXCLUDED.last_scanned_at,
				              updated_at = NOW()`,
				entry.ID, entry.TenantID, entry.ClusterID, entry.Namespace, entry.WorkloadName,
				string(entry.Slot), entry.ImageDigest, entry.LastScannedAt.UTC())
			if err != nil {
				return mapPGError(err)
			}
			return nil
		})
	})
}

func (a *PostgresRepositoryAdapter) ListRuntimeInventory(ctx context.Context, tenantID string) ([]contracts.RuntimeDigestInventoryEntry, error) {
	return instrument.ClientSpanResult(ctx, "db.select runtime_digest_inventory", func(ctx context.Context) ([]contracts.RuntimeDigestInventoryEntry, error) {
		instrument.SetAttrs(ctx,
			attribute.String("db.system", "postgresql"),
			attribute.String("db.operation", "SELECT"),
			attribute.String("db.sql.table", "image_security.runtime_digest_inventory"),
			attribute.String("tenant.id", tenantID),
		)
		entries := make([]contracts.RuntimeDigestInventoryEntry, 0)
		err := a.withTenantTx(ctx, tenantID, func(tx *sql.Tx) error {
			rows, queryErr := tx.QueryContext(ctx, `
				SELECT id, tenant_id, cluster_id, namespace, workload_name, slot, image_digest, last_scanned_at
				FROM image_security.runtime_digest_inventory
				WHERE tenant_id = $1
				ORDER BY updated_at DESC`, tenantID)
			if queryErr != nil {
				return mapPGError(queryErr)
			}
			defer func() { _ = rows.Close() }()
			for rows.Next() {
				var e contracts.RuntimeDigestInventoryEntry
				var slotStr string
				if scanErr := rows.Scan(&e.ID, &e.TenantID, &e.ClusterID, &e.Namespace, &e.WorkloadName, &slotStr, &e.ImageDigest, &e.LastScannedAt); scanErr != nil {
					return mapPGError(scanErr)
				}
				e.Slot = contracts.PodContainerSlot(slotStr)
				entries = append(entries, e)
			}
			return rows.Err()
		})
		if err != nil {
			return nil, err
		}
		instrument.SetAttrs(ctx, attribute.Int("result.count", len(entries)))
		return entries, nil
	})
}

func (a *PostgresRepositoryAdapter) FindWorkloadsByDigest(ctx context.Context, tenantID string, digest string) ([]contracts.RuntimeDigestInventoryEntry, error) {
	return instrument.ClientSpanResult(ctx, "db.select runtime_digest_inventory by_digest", func(ctx context.Context) ([]contracts.RuntimeDigestInventoryEntry, error) {
		instrument.SetAttrs(ctx,
			attribute.String("db.system", "postgresql"),
			attribute.String("db.operation", "SELECT"),
			attribute.String("db.sql.table", "image_security.runtime_digest_inventory"),
			attribute.String("tenant.id", tenantID),
		)
		entries := make([]contracts.RuntimeDigestInventoryEntry, 0)
		err := a.withTenantTx(ctx, tenantID, func(tx *sql.Tx) error {
			rows, queryErr := tx.QueryContext(ctx, `
				SELECT id, tenant_id, cluster_id, namespace, workload_name, slot, image_digest, last_scanned_at
				FROM image_security.runtime_digest_inventory
				WHERE tenant_id = $1 AND image_digest = $2
				ORDER BY updated_at DESC`, tenantID, digest)
			if queryErr != nil {
				return mapPGError(queryErr)
			}
			defer func() { _ = rows.Close() }()
			for rows.Next() {
				var e contracts.RuntimeDigestInventoryEntry
				var slotStr string
				if scanErr := rows.Scan(&e.ID, &e.TenantID, &e.ClusterID, &e.Namespace, &e.WorkloadName, &slotStr, &e.ImageDigest, &e.LastScannedAt); scanErr != nil {
					return mapPGError(scanErr)
				}
				e.Slot = contracts.PodContainerSlot(slotStr)
				entries = append(entries, e)
			}
			return rows.Err()
		})
		if err != nil {
			return nil, err
		}
		instrument.SetAttrs(ctx, attribute.Int("result.count", len(entries)))
		return entries, nil
	})
}

func (a *PostgresRepositoryAdapter) RunIntegrityChecks(ctx context.Context, staleInterval string) (int, int, error) {
	var orphanScans, staleDigests int
	err := instrument.ClientSpan(ctx, "db.select flow_check_integrity", func(ctx context.Context) error {
		instrument.SetAttrs(ctx,
			attribute.String("db.system", "postgresql"),
			attribute.String("db.operation", "SELECT"),
			attribute.String("db.sql.table", "image_security.image_scans,image_security.runtime_digest_inventory"),
		)
		rows1, qErr1 := a.db.QueryContext(ctx, queries.FlowCheckImageSecurityScansWithoutTransitions)
		if qErr1 != nil {
			return mapPGError(qErr1)
		}
		for rows1.Next() {
			orphanScans++
		}
		_ = rows1.Close()

		rows2, qErr2 := a.db.QueryContext(ctx, queries.FlowCheckImageSecurityStaleRuntimeDigests, staleInterval)
		if qErr2 != nil {
			return mapPGError(qErr2)
		}
		for rows2.Next() {
			staleDigests++
		}
		_ = rows2.Close()

		instrument.SetAttrs(ctx,
			attribute.Int("flow_check.orphan_scans", orphanScans),
			attribute.Int("flow_check.stale_digests", staleDigests),
		)
		return nil
	})
	return orphanScans, staleDigests, err
}

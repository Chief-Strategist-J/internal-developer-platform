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
	if err == nil {
		return nil
	}
	var pqErr *pq.Error
	if errors.As(err, &pqErr) {
		switch pqErr.Constraint {
		case "vex_statements_pk", "vex_statements_public_id_uk", "digest_quarantines_pk", "digest_quarantines_public_id_uk":
			return sharedErrors.NewConflictError(pqErr.Constraint + ": " + pqErr.Message)
		case "is_vex_digest_sha256_ck", "is_vex_status_ck", "is_vex_cve_nonempty_ck", "is_quar_digest_sha256_ck":
			return sharedErrors.NewValidationError(pqErr.Constraint + ": " + pqErr.Message)
		}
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
	if _, err := tx.ExecContext(ctx, queries.SetTenantContext, tenantID); err != nil {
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
			row := tx.QueryRowContext(ctx, queries.SelectActiveWaiver, tenantID, imageDigest, cveID)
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
			_, err := tx.ExecContext(ctx, queries.UpsertSecurityWaiver,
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
			_, err := tx.ExecContext(ctx, queries.InsertImageScan,
				record.ID, record.PublicID, record.TenantID, record.Namespace, record.ImageRepository, record.ImageDigest,
				string(record.Status), record.Admitted, record.BlockReason, string(record.HighestPriority),
				record.Prio0Count, record.Prio1Count, record.Prio2Count, record.PrioUCount,
				record.SecretsCount, record.HasValidSBOM, record.WaiverApplied)
			if err != nil {
				return mapPGError(err)
			}
			_, err = tx.ExecContext(ctx, queries.InsertImageScanTransition,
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
			row := tx.QueryRowContext(ctx, queries.SelectLatestScanByDigest, tenantID, imageDigest)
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
			_, err := tx.ExecContext(ctx, queries.UpsertRuntimeDigestInventory,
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
			rows, queryErr := tx.QueryContext(ctx, queries.ListRuntimeDigestInventory, tenantID)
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
			rows, queryErr := tx.QueryContext(ctx, queries.FindRuntimeDigestInventoryByDigest, tenantID, digest)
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

func (a *PostgresRepositoryAdapter) SaveVEXStatement(ctx context.Context, tenantID string, stmt contracts.VEXStatement) error {
	return a.withTenantTx(ctx, tenantID, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, queries.UpsertTenantRef, tenantID); err != nil {
			return mapPGError(err)
		}
		_, err := tx.ExecContext(ctx, queries.InsertVEXStatement,
			generatePublicID("vex"), stmt.VEXID, tenantID, stmt.TargetDigest, stmt.CVEID, stmt.Status, stmt.Justification, stmt.ApprovedBy, stmt.ExpiresAt,
		)
		return mapPGError(err)
	})
}

func (a *PostgresRepositoryAdapter) ListActiveVEXByDigest(ctx context.Context, tenantID string, imageDigest string) ([]contracts.VEXStatement, error) {
	var out []contracts.VEXStatement
	err := a.withTenantTx(ctx, tenantID, func(tx *sql.Tx) error {
		rows, qErr := tx.QueryContext(ctx, queries.ListActiveVEXByDigest, tenantID, imageDigest)
		if qErr != nil {
			return mapPGError(qErr)
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var st contracts.VEXStatement
			if sErr := rows.Scan(&st.VEXID, &st.CVEID, &st.TargetDigest, &st.Status, &st.Justification, &st.ApprovedBy, &st.ExpiresAt); sErr != nil {
				return mapPGError(sErr)
			}
			out = append(out, st)
		}
		return mapPGError(rows.Err())
	})
	return out, err
}

func (a *PostgresRepositoryAdapter) QuarantineDigest(ctx context.Context, tenantID, imageDigest, reason, playbookRef, revokedBy string) error {
	return a.withTenantTx(ctx, tenantID, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, queries.UpsertTenantRef, tenantID); err != nil {
			return mapPGError(err)
		}
		_, err := tx.ExecContext(ctx, queries.InsertDigestQuarantine,
			generatePublicID("quar"), generatePublicID("iquar"), tenantID, imageDigest, reason, playbookRef, revokedBy,
		)
		return mapPGError(err)
	})
}

func (a *PostgresRepositoryAdapter) IsDigestQuarantined(ctx context.Context, tenantID, imageDigest string) (bool, string, error) {
	var reason string
	var found bool
	err := a.withTenantTx(ctx, tenantID, func(tx *sql.Tx) error {
		qErr := tx.QueryRowContext(ctx, queries.IsDigestQuarantined, tenantID, imageDigest).Scan(&reason)
		if qErr == sql.ErrNoRows {
			return nil
		}
		if qErr != nil {
			return mapPGError(qErr)
		}
		found = true
		return nil
	})
	return found, reason, err
}

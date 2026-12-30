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
	"encoding/json"
	"errors"
	"internal-developer-platform/src/infra/effect"
	"time"

	"github.com/lib/pq"
	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/image-security/internal/contracts"
	"internal-developer-platform/src/features/image-security/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/db"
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
			return sharedErrors.NewConflictError("resource already exists")
		case "is_vex_digest_sha256_ck", "is_vex_status_ck", "is_vex_cve_nonempty_ck", "is_quar_digest_sha256_ck":
			return sharedErrors.NewValidationError("database constraint violation")
		}
		if pqErr.Code == "23505" {
			return sharedErrors.NewConflictError("resource already exists")
		}
		if pqErr.Code == "23514" || pqErr.Code == "23P01" || pqErr.Code == "23502" || pqErr.Code == "23503" {
			return sharedErrors.NewValidationError("database constraint violation")
		}
	}
	return sharedErrors.NewInternalError("database operation failed")
}

func (a *PostgresRepositoryAdapter) withTenantTx(ctx context.Context, tenantID string, fn func(tx *sql.Tx) error) error {
	tx, err := db.BeginFeatureTx(ctx, a.db, db.FeatureTxScope{
		Schema:   "image_security",
		Role:     "svc_image_security",
		TenantID: tenantID,
	})
	if err != nil {
		return instrument.FromExternal(mapPGError(err))
	}
	defer func() { _ = tx.Rollback() }()
	if err := fn(tx); err != nil {
		return err
	}
	if err := effect.Commit(ctx, tx); err != nil {
		return instrument.FromExternal(mapPGError(err))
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
				return instrument.FromExternal(mapPGError(scanErr))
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
				return instrument.FromExternal(mapPGError(err))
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
		instrument.SetAttrs(ctx, attribute.String("db.system", "postgresql"), attribute.String("db.operation", "INSERT"), attribute.String("db.sql.table", "image_security.image_scans"), attribute.String("tenant.id", record.TenantID))
		return a.withTenantTx(ctx, record.TenantID, func(tx *sql.Tx) error {
			return insertScanAndTransitionTx(ctx, tx, record)
		})
	})
}

func insertScanAndTransitionTx(ctx context.Context, tx *sql.Tx, rec contracts.StoredScanRecord) error {
	if _, err := tx.ExecContext(ctx, queries.UpsertTenantRef, rec.TenantID); err != nil {
		return instrument.FromExternal(mapPGError(err))
	}
	_, err := tx.ExecContext(ctx, queries.InsertImageScan,
		rec.ID, rec.PublicID, rec.TenantID, rec.Namespace, rec.ImageRepository, rec.ImageDigest,
		string(rec.Status), rec.Admitted, rec.BlockReason, string(rec.HighestPriority),
		rec.Prio0Count, rec.Prio1Count, rec.Prio2Count, rec.PrioUCount, rec.SecretsCount, rec.HasValidSBOM, rec.WaiverApplied)
	if err != nil {
		return instrument.FromExternal(mapPGError(err))
	}
	if _, err = tx.ExecContext(ctx, queries.InsertImageScanTransition, generatePublicID("itran"), rec.TenantID, rec.ID, string(contracts.ScanStatusScanning), string(rec.Status), rec.BlockReason); err != nil {
		return instrument.FromExternal(mapPGError(err))
	}
	if err := insertOutboxTx(ctx, tx, imageOutboxRow{
		tenantID: rec.TenantID, aggType: "image_scan", aggID: rec.ID, eventType: "image-security.scan.assessed.v1",
		payload: map[string]any{"scanId": rec.ID, "imageDigest": rec.ImageDigest, "status": string(rec.Status), "admitted": rec.Admitted},
	}); err != nil {
		return err
	}
	instrument.AddEvent(ctx, "snapshot.repository", attribute.String("db.statement", "INSERT image_scans + image_scan_transitions + outbox"), attribute.Int("db.rows_affected", 3))
	return nil
}

type imageOutboxRow struct {
	tenantID, aggType, aggID, eventType string
	payload                             any
}

func insertOutboxTx(ctx context.Context, tx *sql.Tx, row imageOutboxRow) error {
	raw, err := json.Marshal(row.payload)
	if err != nil {
		return instrument.FromExternal(sharedErrors.NewInternalError(err.Error()))
	}
	id := generatePublicID("iout")
	return instrument.SpanWithDepth(ctx, "image-security.outbox.append", instrument.D3, func(ctx context.Context) error {
		_, err := tx.ExecContext(ctx, queries.InsertImageSecurityOutbox, row.tenantID, id, row.aggType, row.aggID, row.eventType, string(raw))
		return instrument.FromExternal(mapPGError(err))
	}, attribute.String("event.type", row.eventType), attribute.String("event.id", id))
}

func (a *PostgresRepositoryAdapter) GetLatestScanByDigest(ctx context.Context, tenantID string, imageDigest string) (*contracts.StoredScanRecord, error) {
	return instrument.ClientSpanResult(ctx, "db.select image_scans", func(ctx context.Context) (*contracts.StoredScanRecord, error) {
		instrument.SetAttrs(ctx, attribute.String("db.system", "postgresql"), attribute.String("db.operation", "SELECT"), attribute.String("db.sql.table", "image_security.image_scans"), attribute.String("tenant.id", tenantID))
		var rec contracts.StoredScanRecord
		err := a.withTenantTx(ctx, tenantID, func(tx *sql.Tx) error {
			return scanLatestScanRow(ctx, tx, tenantID, imageDigest, &rec)
		})
		if err != nil || rec.ID == "" {
			return nil, err
		}
		return &rec, nil
	})
}

func scanLatestScanRow(ctx context.Context, tx *sql.Tx, tenantID, imageDigest string, rec *contracts.StoredScanRecord) error {
	row := tx.QueryRowContext(ctx, queries.SelectLatestScanByDigest, tenantID, imageDigest)
	var statusStr, prioStr string
	err := row.Scan(
		&rec.ID, &rec.PublicID, &rec.TenantID, &rec.Namespace, &rec.ImageRepository, &rec.ImageDigest,
		&statusStr, &rec.Admitted, &rec.BlockReason, &prioStr,
		&rec.Prio0Count, &rec.Prio1Count, &rec.Prio2Count, &rec.PrioUCount,
		&rec.SecretsCount, &rec.HasValidSBOM, &rec.WaiverApplied, &rec.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return instrument.FromExternal(mapPGError(err))
	}
	rec.Status = contracts.ScanStatus(statusStr)
	rec.HighestPriority = contracts.PriorityClass(prioStr)
	return nil
}

func (a *PostgresRepositoryAdapter) UpsertRuntimeInventory(ctx context.Context, entry contracts.RuntimeDigestInventoryEntry) error {
	return instrument.ClientSpan(ctx, "db.upsert runtime_digest_inventory", func(ctx context.Context) error {
		if entry.LastScannedAt.IsZero() {
			entry.LastScannedAt = time.Unix(0, 0)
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
				string(entry.Slot), entry.ImageDigest, entry.LastScannedAt.UTC(), entry.ImageRepository)
			if err != nil {
				return instrument.FromExternal(mapPGError(err))
			}
			return nil
		})
	})
}

func (a *PostgresRepositoryAdapter) ListRuntimeInventory(ctx context.Context, tenantID string) ([]contracts.RuntimeDigestInventoryEntry, error) {
	return a.queryInventoryEntries(ctx, "db.select runtime_digest_inventory", tenantID, func(tx *sql.Tx) (*sql.Rows, error) {
		return tx.QueryContext(ctx, queries.ListRuntimeDigestInventory, tenantID)
	})
}

func (a *PostgresRepositoryAdapter) PageRuntimeInventory(ctx context.Context, tenantID, lastID string, limit int) ([]contracts.RuntimeDigestInventoryEntry, error) {
	return a.queryInventoryEntries(ctx, "db.select runtime_digest_inventory", tenantID, func(tx *sql.Tx) (*sql.Rows, error) {
		return tx.QueryContext(ctx, queries.PageRuntimeDigestInventory, tenantID, lastID, limit)
	})
}

func (a *PostgresRepositoryAdapter) ListAllRuntimeInventory(ctx context.Context) ([]contracts.RuntimeDigestInventoryEntry, error) {
	return instrument.ClientSpanResult(ctx, "db.select runtime_digest_inventory all", func(ctx context.Context) ([]contracts.RuntimeDigestInventoryEntry, error) {
		tx, err := db.BeginFeatureTx(ctx, a.db, db.FeatureTxScope{Schema: "image_security", Role: "svc_platform_worker", Platform: true})
		if err != nil {
			return nil, instrument.FromExternal(sharedErrors.NewInternalError(err.Error()))
		}
		defer func() { _ = tx.Rollback() }()
		rows, err := tx.QueryContext(ctx, queries.ListAllRuntimeDigestInventory)
		if err != nil {
			return nil, instrument.FromExternal(mapPGError(err))
		}
		entries := make([]contracts.RuntimeDigestInventoryEntry, 0)
		if err := scanInventoryRows(rows, &entries); err != nil {
			return nil, err
		}
		return entries, instrument.FromExternal(effect.Commit(ctx, tx))
	})
}

func (a *PostgresRepositoryAdapter) FindWorkloadsByDigest(ctx context.Context, tenantID string, digest string) ([]contracts.RuntimeDigestInventoryEntry, error) {
	return a.queryInventoryEntries(ctx, "db.select runtime_digest_inventory by_digest", tenantID, func(tx *sql.Tx) (*sql.Rows, error) {
		return tx.QueryContext(ctx, queries.FindRuntimeDigestInventoryByDigest, tenantID, digest)
	})
}

func (a *PostgresRepositoryAdapter) queryInventoryEntries(ctx context.Context, spanName, tenantID string, exec func(*sql.Tx) (*sql.Rows, error)) ([]contracts.RuntimeDigestInventoryEntry, error) {
	return instrument.ClientSpanResult(ctx, spanName, func(ctx context.Context) ([]contracts.RuntimeDigestInventoryEntry, error) {
		instrument.SetAttrs(ctx, attribute.String("db.system", "postgresql"), attribute.String("db.operation", "SELECT"), attribute.String("db.sql.table", "image_security.runtime_digest_inventory"), attribute.String("tenant.id", tenantID))
		entries := make([]contracts.RuntimeDigestInventoryEntry, 0)
		err := a.withTenantTx(ctx, tenantID, func(tx *sql.Tx) error {
			rows, queryErr := exec(tx)
			if queryErr != nil {
				return instrument.FromExternal(mapPGError(queryErr))
			}
			return scanInventoryRows(rows, &entries)
		})
		if err != nil {
			return nil, err
		}
		instrument.SetAttrs(ctx, attribute.Int("result.count", len(entries)))
		return entries, nil
	})
}

func scanInventoryRows(rows *sql.Rows, out *[]contracts.RuntimeDigestInventoryEntry) error {
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var e contracts.RuntimeDigestInventoryEntry
		var slotStr string
		if scanErr := rows.Scan(&e.ID, &e.TenantID, &e.ClusterID, &e.Namespace, &e.WorkloadName, &slotStr, &e.ImageDigest, &e.LastScannedAt, &e.ImageRepository); scanErr != nil {
			return instrument.FromExternal(mapPGError(scanErr))
		}
		e.Slot = contracts.PodContainerSlot(slotStr)
		*out = append(*out, e)
	}
	return instrument.FromExternal(rows.Err())
}

func (a *PostgresRepositoryAdapter) RunIntegrityChecks(ctx context.Context, staleInterval string) (int, int, error) {
	var orphanScans, staleDigests int
	err := instrument.ClientSpan(ctx, "db.select flow_check_integrity", func(ctx context.Context) error {
		instrument.SetAttrs(ctx, attribute.String("db.system", "postgresql"), attribute.String("db.operation", "SELECT"), attribute.String("db.sql.table", "image_security.image_scans,image_security.runtime_digest_inventory"))
		tx, err := db.BeginFeatureTx(ctx, a.db, db.FeatureTxScope{Schema: "image_security", Role: "svc_image_security", Platform: true})
		if err != nil {
			return instrument.FromExternal(mapPGError(err))
		}
		defer func() { _ = tx.Rollback() }()
		if orphanScans, err = countQueryRows(ctx, tx, queries.FlowCheckImageSecurityScansWithoutTransitions); err != nil {
			return err
		}
		if staleDigests, err = countQueryRows(ctx, tx, queries.FlowCheckImageSecurityStaleRuntimeDigests, staleInterval); err != nil {
			return err
		}
		instrument.SetAttrs(ctx, attribute.Int("flow_check.orphan_scans", orphanScans), attribute.Int("flow_check.stale_digests", staleDigests))
		return instrument.FromExternal(effect.Commit(ctx, tx))
	})
	return orphanScans, staleDigests, err
}

func countQueryRows(ctx context.Context, tx *sql.Tx, query string, args ...string) (int, error) {
	var rows *sql.Rows
	var err error
	if len(args) > 0 {
		rows, err = tx.QueryContext(ctx, query, args[0])
	} else {
		rows, err = tx.QueryContext(ctx, query)
	}
	if err != nil {
		return 0, instrument.FromExternal(mapPGError(err))
	}
	defer func() { _ = rows.Close() }()
	count := 0
	for rows.Next() {
		count++
	}
	return count, instrument.FromExternal(rows.Err())
}

func (a *PostgresRepositoryAdapter) SaveVEXStatement(ctx context.Context, tenantID string, stmt contracts.VEXStatement) error {
	return instrument.ClientSpan(ctx, "db.insert vex_statements", func(ctx context.Context) error {
		return a.withTenantTx(ctx, tenantID, func(tx *sql.Tx) error {
			if _, err := tx.ExecContext(ctx, queries.UpsertTenantRef, tenantID); err != nil {
				return instrument.FromExternal(mapPGError(err))
			}
			vexID := generatePublicID("vex")
			if _, err := tx.ExecContext(ctx, queries.InsertVEXStatement,
				vexID, stmt.VEXID, tenantID, stmt.TargetDigest, stmt.CVEID, stmt.Status, stmt.Justification, stmt.ApprovedBy, stmt.ExpiresAt,
			); err != nil {
				return instrument.FromExternal(mapPGError(err))
			}
			return insertOutboxTx(ctx, tx, imageOutboxRow{
				tenantID: tenantID, aggType: "vex_statement", aggID: vexID, eventType: "image-security.vex.recorded.v1",
				payload: map[string]any{"vexId": stmt.VEXID, "imageDigest": stmt.TargetDigest, "cveId": stmt.CVEID, "status": stmt.Status},
			})
		})
	}, attribute.String("db.system", "postgresql"), attribute.String("tenant.id", tenantID))
}

func (a *PostgresRepositoryAdapter) ListActiveVEXByDigest(ctx context.Context, tenantID string, imageDigest string) ([]contracts.VEXStatement, error) {
	var out []contracts.VEXStatement
	err := instrument.ClientSpan(ctx, "db.select vex_statements", func(ctx context.Context) error {
		return a.withTenantTx(ctx, tenantID, func(tx *sql.Tx) error {
			rows, qErr := tx.QueryContext(ctx, queries.ListActiveVEXByDigest, tenantID, imageDigest)
			if qErr != nil {
				return instrument.FromExternal(mapPGError(qErr))
			}
			defer func() { _ = rows.Close() }()
			for rows.Next() {
				var st contracts.VEXStatement
				if sErr := rows.Scan(&st.VEXID, &st.CVEID, &st.TargetDigest, &st.Status, &st.Justification, &st.ApprovedBy, &st.ExpiresAt); sErr != nil {
					return instrument.FromExternal(mapPGError(sErr))
				}
				out = append(out, st)
			}
			return instrument.FromExternal(mapPGError(rows.Err()))
		})
	}, attribute.String("db.system", "postgresql"), attribute.String("tenant.id", tenantID))
	return out, err
}

func (a *PostgresRepositoryAdapter) QuarantineDigest(ctx context.Context, req contracts.QuarantineRequest) error {
	return instrument.ClientSpan(ctx, "db.insert digest_quarantines", func(ctx context.Context) error {
		return a.withTenantTx(ctx, req.TenantID, func(tx *sql.Tx) error {
			if _, err := tx.ExecContext(ctx, queries.UpsertTenantRef, req.TenantID); err != nil {
				return instrument.FromExternal(mapPGError(err))
			}
			qID := generatePublicID("quar")
			if _, err := tx.ExecContext(ctx, queries.InsertDigestQuarantine,
				qID, generatePublicID("iquar"), req.TenantID, req.ImageDigest, req.Reason, req.PlaybookRef, req.RevokedBy,
			); err != nil {
				return instrument.FromExternal(mapPGError(err))
			}
			return insertOutboxTx(ctx, tx, imageOutboxRow{
				tenantID: req.TenantID, aggType: "digest_quarantine", aggID: qID, eventType: "image-security.digest.quarantined.v1",
				payload: map[string]any{"imageDigest": req.ImageDigest, "playbookRef": req.PlaybookRef, "revokedBy": req.RevokedBy},
			})
		})
	}, attribute.String("db.system", "postgresql"), attribute.String("tenant.id", req.TenantID))
}

func (a *PostgresRepositoryAdapter) IsDigestQuarantined(ctx context.Context, tenantID, imageDigest string) (bool, string, error) {
	var reason string
	var found bool
	err := instrument.ClientSpan(ctx, "db.select digest_quarantines", func(ctx context.Context) error {
		return a.withTenantTx(ctx, tenantID, func(tx *sql.Tx) error {
			qErr := tx.QueryRowContext(ctx, queries.IsDigestQuarantined, tenantID, imageDigest).Scan(&reason)
			if qErr == sql.ErrNoRows {
				return nil
			}
			if qErr != nil {
				return instrument.FromExternal(mapPGError(qErr))
			}
			found = true
			return nil
		})
	}, attribute.String("db.system", "postgresql"), attribute.String("tenant.id", tenantID))
	return found, reason, err
}

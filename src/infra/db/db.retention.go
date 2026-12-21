/*
ALGORITHM & ARCHITECTURE BLUEPRINT: PLATFORM RETENTION & TENANT OFFBOARDING (DC-131, DC-134)

 1. Role:
    - Executes idempotent throttled retention pruning under a PostgreSQL advisory lock.
    - Executes legal-hold-checked tenant offboarding through platform.offboard_tenant.
 2. Invariants:
    - Zero inline SQL strings; zero inline comments below header (C-01).
*/
package db

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"internal-developer-platform/src/infra/db/queries"
)

const retentionAdvisoryLockKey = "platform.retention.prune"

type RetentionResult struct {
	TableName    string
	DeletedCount int64
}

func PruneExpiredRecords(ctx context.Context, conn *sql.DB, batchLimit int) ([]RetentionResult, error) {
	if conn == nil {
		return nil, fmt.Errorf("database connection is required")
	}
	scConn, err := conn.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = scConn.Close() }()
	var held bool
	if err := scConn.QueryRowContext(ctx, queries.TryAdvisoryLockSQL, retentionAdvisoryLockKey).Scan(&held); err != nil {
		return nil, err
	}
	if !held {
		return nil, nil
	}
	defer func() {
		_, _ = scConn.ExecContext(context.WithoutCancel(ctx), queries.AdvisoryUnlockSQL, retentionAdvisoryLockKey)
	}()
	return scanRetentionResults(ctx, scConn, batchLimit)
}

func scanRetentionResults(ctx context.Context, conn *sql.Conn, batchLimit int) ([]RetentionResult, error) {
	rows, err := conn.QueryContext(ctx, queries.PruneExpiredRecordsSQL, batchLimit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []RetentionResult
	for rows.Next() {
		var item RetentionResult
		if err := rows.Scan(&item.TableName, &item.DeletedCount); err != nil {
			return out, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func OffboardTenant(ctx context.Context, conn *sql.DB, tenantID string, batchLimit int) (string, error) {
	if conn == nil || strings.TrimSpace(tenantID) == "" {
		return "", fmt.Errorf("database connection and tenantID are required")
	}
	var status string
	err := conn.QueryRowContext(ctx, queries.OffboardTenantSQL, strings.TrimSpace(tenantID), batchLimit).Scan(&status)
	return status, err
}

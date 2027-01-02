/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SHARED POOL & FEATURE ROLE ISOLATION (VII.1, II.3)

 1. Role:
    - Enforces per-transaction SET LOCAL ROLE <svc_feature>, search_path isolation, and RLS tenant binding
    on a single shared *sql.DB connection pool (D-01, D-02).
    - Job lock transactions use one separate lock-only pool, so held locks cannot starve the jobs.
 2. Invariants:
    - Zero per-feature connection pools (VII.1); zero inline comments inside function bodies (C-01).
*/
package db

import (
	"context"
	"database/sql"
	"fmt"
	"internal-developer-platform/src/infra/observability/instrument"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"

	"go.opentelemetry.io/otel/trace"

	"internal-developer-platform/src/infra/db/queries"
	"internal-developer-platform/src/infra/observability"
)

type Exclusive func(ctx context.Context, fn func(context.Context))

func (e Exclusive) Run(ctx context.Context, fn func(context.Context)) {
	if e == nil {
		fn(ctx)
		return
	}
	e(ctx, fn)
}

// Lock transactions stay open for a whole job, so they must not hold connections the jobs need.
var lockPool atomic.Pointer[sql.DB]

func SetLockPool(pool *sql.DB) { lockPool.Store(pool) }

func CloseLockPool() error {
	if pool := lockPool.Swap(nil); pool != nil {
		return pool.Close()
	}
	return nil
}

func NewExclusive(pool *sql.DB, name string) Exclusive {
	if pool == nil {
		return nil
	}
	return func(ctx context.Context, fn func(context.Context)) {
		locks := lockPool.Load()
		if locks == nil {
			locks = pool
		}
		tx, err := locks.BeginTx(context.WithoutCancel(ctx), nil)
		if err != nil {
			reportExclusive(ctx, name, err)
			return
		}
		defer func() { reportExclusive(ctx, name, tx.Rollback()) }()
		var held bool
		if err := tx.QueryRowContext(ctx, queries.TryAdvisoryXactLockSQL, name).Scan(&held); err != nil || !held {
			reportExclusive(ctx, name, err)
			return
		}
		fn(ctx)
	}
}

func reportExclusive(ctx context.Context, name string, err error) {
	if err == nil {
		return
	}
	err = instrument.FromExternal(err)
	observability.RecordError(trace.SpanFromContext(ctx), err)
	instrument.Log(ctx, observability.LogLevelWarn, "exclusive lock failed",
		observability.String("lock", name), observability.String("error", err.Error()))
}

var (
	validSQLIdentifier = regexp.MustCompile(`^[a-z][a-z0-9_]{1,62}$`)
	validTimeoutSpec   = regexp.MustCompile(`^[0-9]{1,5}(ms|s|min)$`)
	timeoutCfgMu       sync.RWMutex
	cfgLockTimeout     = "3s"
	cfgStmtTimeout     = "30s"
)

type FeatureTxScope struct {
	Schema           string
	Role             string
	TenantID         string
	Platform         bool
	LockTimeout      string
	StatementTimeout string
}

func ConfigureSessionTimeouts(lockTimeout, statementTimeout string) error {
	if lockTimeout != "" && !validTimeoutSpec.MatchString(lockTimeout) {
		return fmt.Errorf("invalid lock_timeout %q", lockTimeout)
	}
	if statementTimeout != "" && !validTimeoutSpec.MatchString(statementTimeout) {
		return fmt.Errorf("invalid statement_timeout %q", statementTimeout)
	}
	timeoutCfgMu.Lock()
	defer timeoutCfgMu.Unlock()
	if lockTimeout != "" {
		cfgLockTimeout = lockTimeout
	}
	if statementTimeout != "" {
		cfgStmtTimeout = statementTimeout
	}
	return nil
}

func resolveSessionTimeouts(scope FeatureTxScope) (string, string, error) {
	timeoutCfgMu.RLock()
	lockT, stmtT := cfgLockTimeout, cfgStmtTimeout
	timeoutCfgMu.RUnlock()
	if scope.LockTimeout != "" {
		lockT = scope.LockTimeout
	}
	if scope.StatementTimeout != "" {
		stmtT = scope.StatementTimeout
	}
	if !validTimeoutSpec.MatchString(lockT) || !validTimeoutSpec.MatchString(stmtT) {
		return "", "", fmt.Errorf("invalid session timeout setting")
	}
	return lockT, stmtT, nil
}

func ValidateIdentifier(ident string) error {
	if !validSQLIdentifier.MatchString(ident) {
		return fmt.Errorf("invalid postgres identifier %q", ident)
	}
	return nil
}

func SessionTimeoutStatements() ([]string, error) {
	lockT, stmtT, err := resolveSessionTimeouts(FeatureTxScope{})
	if err != nil {
		return nil, err
	}
	return []string{
		fmt.Sprintf("SET LOCAL lock_timeout = '%s'", lockT),
		fmt.Sprintf("SET LOCAL statement_timeout = '%s'", stmtT),
	}, nil
}

func BuildSessionPreludeStatements(scope FeatureTxScope) ([]string, error) {
	if err := ValidateIdentifier(scope.Schema); err != nil {
		return nil, fmt.Errorf("invalid schema: %w", err)
	}
	role := resolveScopeRole(scope)
	if err := ValidateIdentifier(role); err != nil {
		return nil, fmt.Errorf("invalid role: %w", err)
	}
	lockT, stmtT, err := resolveSessionTimeouts(scope)
	if err != nil {
		return nil, err
	}
	return []string{
		fmt.Sprintf("SET LOCAL lock_timeout = '%s'", lockT),
		fmt.Sprintf("SET LOCAL statement_timeout = '%s'", stmtT),
		fmt.Sprintf("SET LOCAL ROLE %s", role),
		fmt.Sprintf("SET LOCAL search_path TO %s, idp_shared, pg_catalog", scope.Schema),
	}, nil
}

func resolveScopeRole(scope FeatureTxScope) string {
	if scope.Platform && !strings.HasSuffix(scope.Role, "_relay") && !strings.HasSuffix(scope.Role, "_worker") {
		return "svc_platform_worker"
	}
	return scope.Role
}

func BeginFeatureTx(ctx context.Context, db *sql.DB, scope FeatureTxScope) (*sql.Tx, error) {
	if db == nil {
		return nil, fmt.Errorf("database pool is required")
	}
	scope.TenantID = strings.TrimSpace(scope.TenantID)
	if !scope.Platform && scope.TenantID == "" {
		return nil, ErrScopeRequired
	}
	stmts, err := BuildSessionPreludeStatements(scope)
	if err != nil {
		return nil, err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	for _, stmt := range stmts {
		if _, execErr := tx.ExecContext(ctx, stmt); execErr != nil {
			_ = tx.Rollback()
			return nil, execErr
		}
	}
	if err := applyScopeSettings(ctx, tx, scope); err != nil {
		_ = tx.Rollback()
		return nil, err
	}
	return tx, nil
}

func applyScopeSettings(ctx context.Context, tx *sql.Tx, scope FeatureTxScope) error {
	if err := applyTraceparent(ctx, tx); err != nil {
		return err
	}
	if scope.TenantID != "" || scope.Platform {
		for _, setting := range []string{queries.SetTenantIDSessionSQL, queries.SetCurrentTenantSessionSQL} {
			if _, err := tx.ExecContext(ctx, setting, scope.TenantID); err != nil {
				return err
			}
		}
	}
	if scope.Platform {
		if _, err := tx.ExecContext(ctx, queries.SetPlatformScopeSessionSQL); err != nil {
			return err
		}
	}
	return nil
}

// Outbox tables default their headers from this setting, so events keep the trace that wrote them.
func applyTraceparent(ctx context.Context, tx *sql.Tx) error {
	carrier := map[string]string{}
	instrument.InjectMap(ctx, carrier)
	if carrier["traceparent"] == "" {
		return nil
	}
	_, err := tx.ExecContext(ctx, queries.SetTraceparentSessionSQL, carrier["traceparent"])
	return err
}

/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL POSTGRES ADAPTER CORE (V.3 role 11, DM-102, DC-105)

 1. Role:
    - UnitOfWork (RunTenant / RunRelay via db.BeginFeatureTx) and pq.Error mapping for schema source_control_integration.
 2. Invariants:
    - Every query runs inside a unit of work; driver text is never surfaced to callers.
    - Zero inline comments below this header.
*/
package adapters

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"internal-developer-platform/src/infra/effect"
	"strings"

	"github.com/lib/pq"

	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
	"internal-developer-platform/src/features/source-control-integration/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/kernel"
)

const (
	pgSchemaName      = "source_control_integration"
	pgTenantRole      = "svc_source_control_integration"
	pgRelayRole       = "svc_source_control_integration_relay"
	pgCodeUnique      = "23505"
	pgCodeFK          = "23503"
	pgCodeCheck       = "23514"
	pgCodeNotNull     = "23502"
	pgCodeExclusion   = "23P01"
	pgCodeSerial      = "40001"
	pgCodeDeadlock    = "40P01"
	pgCodePrivilege   = "42501"
	pgCodeTrigger     = "P0001"
	pgDefaultListSize = 100
)

type pgTxKey struct{}

type PostgresAdapter struct {
	db *sql.DB
}

func NewPostgresAdapter(pool *sql.DB) *PostgresAdapter { return &PostgresAdapter{db: pool} }

func (a *PostgresAdapter) run(ctx context.Context, name string, scope db.FeatureTxScope, fn func(context.Context) error) error {
	scope.Schema = pgSchemaName
	return instrument.HelperSpan(ctx, name, func(ctx context.Context) error {
		tx, err := db.BeginFeatureTx(ctx, a.db, scope)
		if err != nil {
			return pgOriginate(fmt.Errorf("begin source control unit of work: %w", err))
		}
		if err = fn(context.WithValue(ctx, pgTxKey{}, tx)); err != nil {
			if rbErr := tx.Rollback(); rbErr != nil {
				err = errors.Join(err, rbErr)
			}
			return pgOriginate(err)
		}
		return pgOriginate(effect.Commit(ctx, tx))
	})
}

func (a *PostgresAdapter) EnsureTenantRef(ctx context.Context, tenantID string) error {
	return a.RunTenant(ctx, tenantID, func(ctx context.Context) error {
		_, err := pgExec(ctx, "db.insert tenant_ref", queries.FlowEnsureTenantRef, tenantID)
		return err
	})
}

func (a *PostgresAdapter) RunTenant(ctx context.Context, tenantID string, fn func(context.Context) error) error {
	if tenantID == "" {
		return contracts.ErrInvalid
	}
	return a.run(ctx, "db.tx source_control tenant", db.FeatureTxScope{Role: pgTenantRole, TenantID: tenantID}, fn)
}

func (a *PostgresAdapter) RunRelay(ctx context.Context, fn func(context.Context) error) error {
	return a.run(ctx, "db.tx source_control relay", db.FeatureTxScope{Role: pgRelayRole, Platform: true}, fn)
}

func pgTxFrom(ctx context.Context) (*sql.Tx, error) {
	tx, ok := ctx.Value(pgTxKey{}).(*sql.Tx)
	if !ok {
		return nil, instrument.NewError(contracts.ErrorType(nil), "source control repository requires a unit of work")
	}
	return tx, nil
}

func pgMapError(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("%w: %w", contracts.ErrNotFound, err)
	}
	var pqErr *pq.Error
	if !errors.As(err, &pqErr) {
		return err
	}
	if mapped := pgMapConstraint(pqErr); mapped != nil {
		return mapped
	}
	return pgMapSQLState(pqErr, err)
}

func pgMapConstraint(pqErr *pq.Error) error {
	switch pqErr.Constraint {
	case "connections_tenant_fk", "repositories_connection_fk", "ci_bindings_repo_fk", "ci_runs_binding_fk", "ci_runs_repo_fk", "operation_ledger_tenant_fk", "external_id_map_tenant_fk", "webhook_inbox_tenant_fk", "local_workspaces_repo_fk", "execution_jobs_ws_fk", "execution_jobs_repo_fk", "execution_logs_job_fk":
		return fmt.Errorf("%w: %s", contracts.ErrNotFound, pqErr.Constraint)
	case "connections_public_id_uk", "connections_tenant_name_uk", "repositories_public_id_uk", "repositories_active_fullname_uk", "ci_bindings_public_id_uk", "ci_bindings_natural_uk", "ci_runs_public_id_uk", "ci_runs_key_uk", "operation_ledger_key_uk", "external_id_map_key_uk", "external_id_map_owner_uk", "webhook_inbox_delivery_uk", "local_workspaces_public_id_uk", "local_workspaces_owner_repo_uk", "execution_jobs_public_id_uk", "execution_jobs_idemp_uk", "execution_logs_public_id_uk", "execution_logs_job_seq_uk":
		return fmt.Errorf("%w: %s", contracts.ErrDuplicate, pqErr.Constraint)
	}
	return nil
}

func pgMapSQLState(pqErr *pq.Error, err error) error {
	switch string(pqErr.Code) {
	case pgCodeUnique:
		return fmt.Errorf("%w: %w", contracts.ErrDuplicate, err)
	case pgCodeFK:
		return fmt.Errorf("%w: %w", contracts.ErrNotFound, err)
	case pgCodeCheck, pgCodeNotNull:
		return fmt.Errorf("%w: %w", contracts.ErrInvalid, err)
	case pgCodeExclusion, pgCodeSerial, pgCodeDeadlock:
		return fmt.Errorf("%w: %w", contracts.ErrVersionConflict, err)
	case pgCodePrivilege:
		return kernel.NewPortError(kernel.PortErrorRejected, "database privilege denied", err)
	case pgCodeTrigger:
		if strings.Contains(pqErr.Message, "optimistic version") {
			return fmt.Errorf("%w: %w", contracts.ErrVersionConflict, err)
		}
		return fmt.Errorf("%w: %w", contracts.ErrIllegalTransition, err)
	}
	return err
}

func pgOriginate(err error) error { return instrument.Originate(contracts.ErrorType(err), err) }

func pgExec(ctx context.Context, name, query string, args ...any) (int64, error) {
	tx, err := pgTxFrom(ctx)
	if err != nil {
		return 0, err
	}
	var affected int64
	err = instrument.HelperSpan(ctx, name, func(ctx context.Context) error {
		res, execErr := tx.ExecContext(ctx, query, args...)
		if execErr != nil {
			return pgOriginate(pgMapError(execErr))
		}
		var rErr error
		affected, rErr = res.RowsAffected()
		return pgOriginate(rErr)
	})
	return affected, err
}

func pgQueryRows[T any](ctx context.Context, name, query string, scan func(*sql.Rows) (T, error), args ...any) ([]T, error) {
	tx, err := pgTxFrom(ctx)
	if err != nil {
		return nil, err
	}
	var out []T
	err = instrument.HelperSpan(ctx, name, func(ctx context.Context) error {
		rows, qErr := tx.QueryContext(ctx, query, args...)
		if qErr != nil {
			return pgOriginate(pgMapError(qErr))
		}
		defer rows.Close()
		for rows.Next() {
			item, sErr := scan(rows)
			if sErr != nil {
				return pgOriginate(sErr)
			}
			out = append(out, item)
		}
		return pgOriginate(rows.Err())
	})
	return out, err
}

func pgFirst[T any](items []T, err error) (T, error) {
	var zero T
	if err != nil {
		return zero, err
	}
	if len(items) == 0 {
		return zero, contracts.ErrNotFound
	}
	return items[0], nil
}

func pgLimit(limit int) int {
	if limit <= 0 {
		return pgDefaultListSize
	}
	return limit
}

func pgCount(ctx context.Context, name, query string, args ...any) (int, error) {
	tx, err := pgTxFrom(ctx)
	if err != nil {
		return 0, err
	}
	var count int
	err = instrument.HelperSpan(ctx, name, func(ctx context.Context) error {
		return pgOriginate(pgMapError(tx.QueryRowContext(ctx, query, args...).Scan(&count)))
	})
	return count, err
}

func pgMarshalMap(v map[string]string) (string, error) {
	if v == nil {
		v = map[string]string{}
	}
	raw, err := json.Marshal(v)
	return string(raw), err
}

func pgMarshalStrings(v []string) (string, error) {
	raw, err := json.Marshal(append([]string{}, v...))
	return string(raw), err
}

func pgMarshalPayload(v contracts.AuditPayload) (string, error) {
	raw, err := json.Marshal(v)
	return string(raw), err
}

func pgMarshalHeaders(v contracts.EventHeaders) (string, error) {
	raw, err := json.Marshal(v)
	return string(raw), err
}

/*
ALGORITHM & ARCHITECTURE BLUEPRINT: Routing POSTGRES TRAFFIC POLICY

  - One policy per app and environment; unset values stay NULL so the mesh default applies.
*/
package adapters

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"internal-developer-platform/src/features/routing/internal/contracts"
	"internal-developer-platform/src/features/routing/internal/infrastructure/queries"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

func sprintTable(query, table string) string { return fmt.Sprintf(query, table) }

type policyRow struct {
	rowID    string
	policy   contracts.AppTrafficPolicy
	attempts sql.NullInt64
	perTry   int
	breaker  contracts.CircuitBreaker
	outlier  contracts.Outlier
}

func (p *policyRow) targets() []any {
	v, b, o := &p.policy, &p.breaker, &p.outlier
	return []any{
		&p.rowID, &v.ID, &v.AppID, &v.Environment, &v.ClusterID, &v.Namespace, &v.Host, &v.Version, &v.CreatedAt, &v.UpdatedAt,
		&v.TimeoutMs, &p.attempts, &p.perTry, &v.LbAlgorithm, &b.MaxConnections, &b.MaxPendingRequests, &b.MaxRequestsPerConnection,
		&o.ConsecutiveErrors, &o.IntervalMs, &o.BaseEjectionMs, &o.MaxEjectionPercent,
	}
}

func (p *policyRow) assemble(conditions []string) contracts.AppTrafficPolicy {
	out := p.policy
	out.Name, out.State = strings.ReplaceAll(out.ID, "_", "-"), contracts.StateActive
	if p.attempts.Valid {
		out.Retries = &contracts.Retries{Attempts: int(p.attempts.Int64), PerTryTimeoutMs: p.perTry, RetryOn: conditions}
	}
	if p.outlier != (contracts.Outlier{}) {
		p.breaker.Outlier = &p.outlier
	}
	if p.breaker != (contracts.CircuitBreaker{}) {
		out.CircuitBreaker = &p.breaker
	}
	return out
}

func (a *PostgresRoutingRepositoryAdapter) Policy(ctx context.Context, tenantID, appID, environment string) (contracts.AppTrafficPolicy, error) {
	out := contracts.AppTrafficPolicy{}
	err := a.within(ctx, tenantID, func(tx *sql.Tx) error {
		row := &policyRow{}
		if err := tx.QueryRowContext(ctx, queries.SelectPolicy, appID, environment).Scan(row.targets()...); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return sharedErrors.NewNotFoundError("no traffic policy for this app and environment")
			}
			return err
		}
		r := &reader{ctx: ctx, tx: tx}
		out = row.assemble(r.strings(queries.SelectPolicyRetries, row.rowID))
		return r.err
	})
	return out, err
}

func savePolicy(ctx context.Context, tx *sql.Tx, tenantID string, p *contracts.AppTrafficPolicy) error {
	if p.Version == 1 {
		id, err := newRowID()
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, queries.InsertPolicy, tenantID, id, p.ID, p.AppID, p.Environment, p.ClusterID, p.Namespace, 0); err != nil {
			return err
		}
	}
	if err := changed(updatePolicy(ctx, tx, p)); err != nil {
		return err
	}
	return writeRetries(ctx, tx, tenantID, p)
}

func updatePolicy(ctx context.Context, tx *sql.Tx, p *contracts.AppTrafficPolicy) (sql.Result, error) {
	var attempts *int
	perTry, breaker, outlier := 0, contracts.CircuitBreaker{}, contracts.Outlier{}
	if p.Retries != nil {
		attempts, perTry = &p.Retries.Attempts, p.Retries.PerTryTimeoutMs
	}
	if p.CircuitBreaker != nil {
		breaker = *p.CircuitBreaker
	}
	if breaker.Outlier != nil {
		outlier = *breaker.Outlier
	}
	return tx.ExecContext(ctx, queries.UpdatePolicy, p.ID, p.ClusterID, p.Namespace, p.Host, p.TimeoutMs, attempts, perTry,
		p.LbAlgorithm, breaker.MaxConnections, breaker.MaxPendingRequests, breaker.MaxRequestsPerConnection,
		outlier.ConsecutiveErrors, outlier.IntervalMs, outlier.BaseEjectionMs, outlier.MaxEjectionPercent, p.Version)
}

func writeRetries(ctx context.Context, tx *sql.Tx, tenantID string, p *contracts.AppTrafficPolicy) error {
	var rowID string
	if err := tx.QueryRowContext(ctx, sprintTable(queries.ResourceRowID, "routing.app_traffic_policies"), p.ID).Scan(&rowID); err != nil {
		return err
	}
	if err := execAll(ctx, tx, rowID, queries.DeletePolicyRetries); err != nil {
		return err
	}
	w := &writer{ctx: ctx, tx: tx, tenant: tenantID}
	if p.Retries != nil {
		for i, condition := range p.Retries.RetryOn {
			w.exec(queries.InsertPolicyRetry, rowID, i, condition)
		}
	}
	return w.err
}

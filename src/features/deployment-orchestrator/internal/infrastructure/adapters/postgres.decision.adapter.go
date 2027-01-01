/*
ALGORITHM & ARCHITECTURE BLUEPRINT: POSTGRES DECISION RECORD ADAPTER (V.3 role 11)

 1. Role:
    - Reads and writes decision records and their voters under the tenant's row level security.
 2. Invariants:
    - A lost version race is a precondition failure, never retried; zero inline SQL; zero inline comments below this header.
*/
package adapters

import (
	"context"
	"database/sql"
	"errors"

	"github.com/lib/pq"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

func (r *PostgresOrchestratorRepository) InsertDecisionRecord(ctx context.Context, rec contracts.DecisionRecord) error {
	return instrument.ClientSpan(ctx, "db.insert decision_records", func(ctx context.Context) error {
		return r.withTenantTx(ctx, rec.TenantID, func(tx *sql.Tx) error {
			if _, err := tx.ExecContext(ctx, queries.InsertDecisionRecord, rec.TenantID, rec.ID, rec.VersionNo, rec.SupersedesID,
				rec.Title, rec.ChangeClass, rec.SubjectRef, rec.Quorum, rec.Deadline, rec.CreatedBy); err != nil {
				return mapAppsDBError(err)
			}
			for i, v := range rec.Voters {
				if _, err := tx.ExecContext(ctx, queries.InsertDecisionVoter, rec.TenantID, rec.ID, v.ID, v.Name, i); err != nil {
					return mapAppsDBError(err)
				}
			}
			return nil
		})
	})
}

func scanDecisionRecord(row interface{ Scan(...any) error }) (contracts.DecisionRecord, error) {
	rec := contracts.DecisionRecord{Voters: []contracts.DecisionVoter{}}
	var adoptedAt sql.NullTime
	err := row.Scan(&rec.TenantID, &rec.ID, &rec.VersionNo, &rec.SupersedesID, &rec.Title, &rec.ChangeClass, &rec.SubjectRef,
		&rec.Quorum, &rec.Deadline, &rec.Status, &rec.Rationale, &rec.FollowUpOwnerID, &rec.AdoptedBy, &adoptedAt,
		&rec.CreatedBy, &rec.CreatedAt, &rec.Version)
	if adoptedAt.Valid {
		rec.AdoptedAt = &adoptedAt.Time
	}
	return rec, err
}

func loadDecisionVoters(ctx context.Context, tx *sql.Tx, tenantID string, items []contracts.DecisionRecord) error {
	ids, index := make([]string, 0, len(items)), map[string]int{}
	for i, rec := range items {
		ids, index[rec.ID] = append(ids, rec.ID), i
	}
	rows, err := tx.QueryContext(ctx, queries.ListDecisionVoters, tenantID, pq.Array(ids))
	if err != nil {
		return mapAppsDBError(err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var recordID string
		var v contracts.DecisionVoter
		var castAt sql.NullTime
		if err := rows.Scan(&recordID, &v.ID, &v.Name, &v.Choice, &v.Comment, &castAt); err != nil {
			return mapAppsDBError(err)
		}
		if castAt.Valid {
			v.CastAt = &castAt.Time
		}
		items[index[recordID]].Voters = append(items[index[recordID]].Voters, v)
	}
	return mapAppsDBError(rows.Err())
}

func (r *PostgresOrchestratorRepository) GetDecisionRecord(ctx context.Context, tenantID, id string) (contracts.DecisionRecord, error) {
	return instrument.ClientSpanResult(ctx, "db.select decision_records", func(ctx context.Context) (contracts.DecisionRecord, error) {
		var out contracts.DecisionRecord
		err := r.withTenantTx(ctx, tenantID, func(tx *sql.Tx) error {
			rec, err := scanDecisionRecord(tx.QueryRowContext(ctx, queries.GetDecisionRecord, tenantID, id))
			if errors.Is(err, sql.ErrNoRows) {
				return sharedErrors.NewNotFoundError("decision record not found")
			}
			if err != nil {
				return mapAppsDBError(err)
			}
			items := []contracts.DecisionRecord{rec}
			err = loadDecisionVoters(ctx, tx, tenantID, items)
			out = items[0]
			return err
		})
		return out, err
	})
}

func (r *PostgresOrchestratorRepository) ListDecisionRecords(ctx context.Context, tenantID, lastID string, limit int) ([]contracts.DecisionRecord, error) {
	return instrument.ClientSpanResult(ctx, "db.select decision_records page", func(ctx context.Context) ([]contracts.DecisionRecord, error) {
		items := []contracts.DecisionRecord{}
		err := r.withTenantTx(ctx, tenantID, func(tx *sql.Tx) error {
			rows, err := tx.QueryContext(ctx, queries.ListDecisionRecords, tenantID, lastID, limit+1)
			if err != nil {
				return mapAppsDBError(err)
			}
			defer func() { _ = rows.Close() }()
			for rows.Next() {
				rec, err := scanDecisionRecord(rows)
				if err != nil {
					return mapAppsDBError(err)
				}
				items = append(items, rec)
			}
			if err := rows.Err(); err != nil {
				return mapAppsDBError(err)
			}
			return loadDecisionVoters(ctx, tx, tenantID, items)
		})
		return items, err
	})
}

func guardedDecisionWrite(ctx context.Context, tx *sql.Tx, query string, args ...any) error {
	res, err := tx.ExecContext(ctx, query, args...)
	if err != nil {
		return mapAppsDBError(err)
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return sharedErrors.NewPreconditionFailedError("the decision record changed or voting closed; reload it")
	}
	return nil
}

func (r *PostgresOrchestratorRepository) SaveDecisionVote(ctx context.Context, rec contracts.DecisionRecord, vote contracts.DecisionVoter) error {
	return instrument.ClientSpan(ctx, "db.update decision_voters", func(ctx context.Context) error {
		return r.withTenantTx(ctx, rec.TenantID, func(tx *sql.Tx) error {
			if err := guardedDecisionWrite(ctx, tx, queries.TouchOpenDecisionRecord, rec.TenantID, rec.ID, rec.Version); err != nil {
				return err
			}
			return guardedDecisionWrite(ctx, tx, queries.SaveDecisionVote, rec.TenantID, rec.ID, vote.ID, vote.Choice, vote.Comment)
		})
	})
}

func (r *PostgresOrchestratorRepository) AdoptDecisionRecord(ctx context.Context, rec contracts.DecisionRecord) error {
	return instrument.ClientSpan(ctx, "db.update decision_records", func(ctx context.Context) error {
		return r.withTenantTx(ctx, rec.TenantID, func(tx *sql.Tx) error {
			return guardedDecisionWrite(ctx, tx, queries.AdoptDecisionRecord, rec.TenantID, rec.ID, rec.Version, rec.Rationale, rec.FollowUpOwnerID, rec.AdoptedBy)
		})
	})
}

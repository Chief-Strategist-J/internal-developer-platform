/*
ALGORITHM & ARCHITECTURE BLUEPRINT: POSTGRESQL PRIORITY VOTING ADAPTER

 1. Role:
    - Rounds and votes in tenant transactions under FORCE RLS; a per-voter advisory lock serializes the budget check.
 2. Invariants:
    - Zero inline comments below this header.
*/
package adapters

import (
	"context"
	"database/sql"
	"errors"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/self-service-provisioning/internal/contracts"
	"internal-developer-platform/src/features/self-service-provisioning/internal/domain/rules"
	"internal-developer-platform/src/features/self-service-provisioning/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/effect"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

const (
	spanVotingList    = "self_service.adapter.voting.list"
	spanVotingCreate  = "self_service.adapter.voting.create"
	spanVotingChange  = "self_service.adapter.voting.change_vote"
	votingUnavailable = "voting store is unavailable"
)

type PostgresVotingAdapter struct {
	db *sql.DB
}

func NewPostgresVotingAdapter(conn *sql.DB) *PostgresVotingAdapter {
	return &PostgresVotingAdapter{db: conn}
}

func votingStoreError(err error) error {
	return contracts.WithCause(sharedErrors.NewDownstreamUnavailableError(votingUnavailable), instrument.FromExternal(err))
}

func (a *PostgresVotingAdapter) ListRounds(ctx context.Context, tenantID, voterID, roundID string) ([]contracts.VotingRound, error) {
	return instrument.ClientSpanResult(ctx, spanVotingList, func(c context.Context) ([]contracts.VotingRound, error) {
		tx, err := beginSSPFeatureTx(c, a.db, tenantID)
		if err != nil {
			return nil, votingStoreError(err)
		}
		defer func() { _ = tx.Rollback() }()
		rows, err := tx.QueryContext(c, queries.SelectVotingRoundsSQL, tenantID, voterID, roundID)
		if err != nil {
			return nil, votingStoreError(err)
		}
		defer func() { _ = rows.Close() }()
		out, err := scanVotingRounds(rows)
		if err != nil {
			return nil, votingStoreError(err)
		}
		return out, nil
	}, attribute.String(attrDBSystem, dbSystemPostgres))
}

func scanVotingRounds(rows *sql.Rows) ([]contracts.VotingRound, error) {
	out := []contracts.VotingRound{}
	for rows.Next() {
		var r contracts.VotingRound
		var item contracts.VotingItem
		var total int
		if err := rows.Scan(&r.ID, &r.Title, &r.VotesPerPerson, &r.MaxVotesPerItem, &r.ClosesAt, &r.Closed, &r.CreatedAt,
			&item.ID, &item.Title, &item.Description, &item.MyVotes, &total); err != nil {
			return nil, err
		}
		if r.Closed {
			item.TotalVotes = &total
		}
		if len(out) == 0 || out[len(out)-1].ID != r.ID {
			out = append(out, r)
		}
		out[len(out)-1].Items = append(out[len(out)-1].Items, item)
	}
	return out, rows.Err()
}

func (a *PostgresVotingAdapter) CreateRound(ctx context.Context, tenantID string, round contracts.VotingRound) error {
	return instrument.ClientSpan(ctx, spanVotingCreate, func(c context.Context) error {
		tx, err := beginSSPFeatureTx(c, a.db, tenantID)
		if err != nil {
			return votingStoreError(err)
		}
		defer func() { _ = tx.Rollback() }()
		if err = insertVotingRound(c, tx, tenantID, round); err != nil {
			return votingStoreError(err)
		}
		if err = effect.Commit(c, tx); err != nil {
			return votingStoreError(err)
		}
		return nil
	}, attribute.String(attrDBSystem, dbSystemPostgres))
}

func insertVotingRound(ctx context.Context, tx *sql.Tx, tenantID string, r contracts.VotingRound) error {
	if _, err := tx.ExecContext(ctx, queries.InsertVotingRoundSQL, tenantID, r.ID, r.Title, r.VotesPerPerson, r.MaxVotesPerItem, r.ClosesAt, r.CreatedBy); err != nil {
		return err
	}
	for position, item := range r.Items {
		if _, err := tx.ExecContext(ctx, queries.InsertVotingItemSQL, tenantID, r.ID, item.ID, item.Title, item.Description, position); err != nil {
			return err
		}
	}
	return nil
}

func (a *PostgresVotingAdapter) ChangeVote(ctx context.Context, ref contracts.VoteRef, delta int) error {
	return instrument.ClientSpan(ctx, spanVotingChange, func(c context.Context) error {
		tx, err := beginSSPFeatureTx(c, a.db, ref.TenantID)
		if err != nil {
			return votingStoreError(err)
		}
		defer func() { _ = tx.Rollback() }()
		budget, err := lockVoteBudget(c, tx, ref)
		if err != nil {
			return err
		}
		if err = rules.CheckVote(budget, delta); err != nil {
			return err
		}
		if _, err = tx.ExecContext(c, voteChangeSQL(budget, delta), ref.TenantID, ref.RoundID, ref.VoterID, ref.ItemID); err != nil {
			return votingStoreError(err)
		}
		if err = effect.Commit(c, tx); err != nil {
			return votingStoreError(err)
		}
		return nil
	}, attribute.String(attrDBSystem, dbSystemPostgres))
}

func lockVoteBudget(ctx context.Context, tx *sql.Tx, ref contracts.VoteRef) (contracts.VoteBudget, error) {
	var b contracts.VoteBudget
	if _, err := tx.ExecContext(ctx, queries.LockVoterSQL, ref.TenantID, ref.RoundID, ref.VoterID); err != nil {
		return b, votingStoreError(err)
	}
	err := tx.QueryRowContext(ctx, queries.SelectVoteBudgetSQL, ref.TenantID, ref.RoundID, ref.VoterID, ref.ItemID).
		Scan(&b.VotesPerPerson, &b.MaxVotesPerItem, &b.Closed, &b.Placed, &b.OnItem)
	if errors.Is(err, sql.ErrNoRows) {
		return b, sharedErrors.NewNotFoundError("voting item not found")
	}
	if err != nil {
		return b, votingStoreError(err)
	}
	return b, nil
}

func voteChangeSQL(b contracts.VoteBudget, delta int) string {
	switch {
	case delta > 0:
		return queries.AddVoteSQL
	case b.OnItem > 1:
		return queries.LowerVoteSQL
	}
	return queries.DeleteVoteSQL
}

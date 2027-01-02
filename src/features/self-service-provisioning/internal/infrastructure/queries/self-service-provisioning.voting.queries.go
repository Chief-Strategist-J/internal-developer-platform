/*
ALGORITHM & ARCHITECTURE BLUEPRINT: PRIORITY VOTING QUERIES

 1. Role:
    - SQL for voting_rounds, voting_items and votes.
 2. Invariants:
    - Zero inline comments below this header.
*/
package queries

const (
	SelectVotingRoundsSQL = `
		SELECT r.id, r.title, r.votes_per_person, r.max_votes_per_item, r.closes_at, r.closes_at <= NOW(), r.created_at,
			i.id, i.title, i.description,
			COALESCE(SUM(v.vote_count) FILTER (WHERE v.voter_id = $2), 0), COALESCE(SUM(v.vote_count), 0)
		FROM self_service_provisioning.voting_rounds r
		JOIN self_service_provisioning.voting_items i ON i.tenant_id = r.tenant_id AND i.round_id = r.id
		LEFT JOIN self_service_provisioning.votes v ON v.tenant_id = i.tenant_id AND v.round_id = i.round_id AND v.item_id = i.id
		WHERE r.tenant_id = $1 AND ($3 = '' OR r.id = $3)
		GROUP BY r.tenant_id, r.id, i.tenant_id, i.round_id, i.id
		ORDER BY r.created_at DESC, r.id, i.position
	`

	InsertVotingRoundSQL = `
		INSERT INTO self_service_provisioning.voting_rounds (tenant_id, id, title, votes_per_person, max_votes_per_item, closes_at, created_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
	`

	InsertVotingItemSQL = `
		INSERT INTO self_service_provisioning.voting_items (tenant_id, round_id, id, title, description, position)
		VALUES ($1, $2, $3, $4, $5, $6)
	`

	LockVoterSQL = `SELECT pg_advisory_xact_lock(hashtextextended(jsonb_build_array($1::text, $2::text, $3::text)::text, 0))`

	SelectVoteBudgetSQL = `
		SELECT r.votes_per_person, r.max_votes_per_item, r.closes_at <= clock_timestamp(),
			COALESCE((SELECT SUM(vote_count) FROM self_service_provisioning.votes WHERE tenant_id = $1 AND round_id = $2 AND voter_id = $3), 0),
			COALESCE((SELECT vote_count FROM self_service_provisioning.votes WHERE tenant_id = $1 AND round_id = $2 AND voter_id = $3 AND item_id = $4), 0)
		FROM self_service_provisioning.voting_rounds r
		JOIN self_service_provisioning.voting_items i ON i.tenant_id = r.tenant_id AND i.round_id = r.id
		WHERE r.tenant_id = $1 AND r.id = $2 AND i.id = $4
	`

	AddVoteSQL = `
		INSERT INTO self_service_provisioning.votes (tenant_id, round_id, voter_id, item_id, vote_count)
		VALUES ($1, $2, $3, $4, 1)
		ON CONFLICT (tenant_id, round_id, voter_id, item_id) DO UPDATE SET vote_count = votes.vote_count + 1, updated_at = NOW()
	`

	LowerVoteSQL = `
		UPDATE self_service_provisioning.votes SET vote_count = vote_count - 1, updated_at = NOW()
		WHERE tenant_id = $1 AND round_id = $2 AND voter_id = $3 AND item_id = $4
	`

	DeleteVoteSQL = `
		DELETE FROM self_service_provisioning.votes
		WHERE tenant_id = $1 AND round_id = $2 AND voter_id = $3 AND item_id = $4
	`
)

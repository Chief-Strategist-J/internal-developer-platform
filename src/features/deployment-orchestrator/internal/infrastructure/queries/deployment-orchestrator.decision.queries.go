/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DECISION RECORD QUERIES (V.3 role 10)

 1. Role:
    - SQL of decision records; every write of an open record is guarded by tenant, version and state.
 2. Invariants:
    - Parameterised only; zero inline comments below this header.
*/
package queries

const (
	InsertDecisionRecord = `
		INSERT INTO deployment_orchestrator.decision_records
			(tenant_id, id, version_no, supersedes_id, title, change_class, subject_ref, quorum, deadline, created_by)
		VALUES ($1,$2,$3,NULLIF($4,''),$5,$6,$7,$8,$9,$10)`

	InsertDecisionVoter = `
		INSERT INTO deployment_orchestrator.decision_voters (tenant_id, record_id, voter_id, voter_name, position)
		VALUES ($1,$2,$3,$4,$5)`

	selectDecisionRecord = `
		SELECT tenant_id, id, version_no, COALESCE(supersedes_id,''), title, change_class, subject_ref, quorum, deadline,
		       status, rationale, follow_up_owner_id, adopted_by, adopted_at, created_by, created_at, version
		FROM deployment_orchestrator.decision_records `

	GetDecisionRecord = selectDecisionRecord + `WHERE tenant_id = $1 AND id = $2`

	ListDecisionRecords = selectDecisionRecord + `WHERE tenant_id = $1 AND ($2 = '' OR id > $2) ORDER BY id ASC LIMIT $3`

	ListDecisionVoters = `
		SELECT record_id, voter_id, voter_name, COALESCE(choice,''), comment, cast_at
		FROM deployment_orchestrator.decision_voters
		WHERE tenant_id = $1 AND record_id = ANY($2)
		ORDER BY record_id, position`

	TouchOpenDecisionRecord = `
		UPDATE deployment_orchestrator.decision_records SET version = version + 1
		WHERE tenant_id = $1 AND id = $2 AND version = $3 AND status = 'OPEN' AND deadline > NOW()`

	SaveDecisionVote = `
		UPDATE deployment_orchestrator.decision_voters SET choice = $4, comment = $5, cast_at = NOW()
		WHERE tenant_id = $1 AND record_id = $2 AND voter_id = $3`

	AdoptDecisionRecord = `
		UPDATE deployment_orchestrator.decision_records
		SET status = 'ADOPTED', rationale = $4, follow_up_owner_id = $5, adopted_by = $6, adopted_at = NOW(), version = version + 1
		WHERE tenant_id = $1 AND id = $2 AND version = $3 AND status = 'OPEN'`
)

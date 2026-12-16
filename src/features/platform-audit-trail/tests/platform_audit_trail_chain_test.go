package tests

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"testing"

	"internal-developer-platform/src/features/platform-audit-trail/internal/domain/rules"
)

func TestStoredChainVerifies(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL not set")
	}
	pool, err := sql.Open("postgres", url)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	rows, err := pool.QueryContext(context.Background(), `SELECT tenant_id, id, occurred_at_ns, event_type, actor_subject_id,
		action_verb, target_type, target_id, outcome_status, payload::text, chain_seq, prev_hash, event_hash, chain_nonce
		FROM platform_audit_trail.audit_events WHERE chain_seq IS NOT NULL ORDER BY tenant_id, chain_seq`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	chains := map[string][]rules.Link{}
	for rows.Next() {
		var ev rules.ChainEvent
		var link rules.Link
		var payload, prev, hash []byte
		if err := rows.Scan(&ev.TenantID, &ev.EventID, &ev.OccurredAtNano, &ev.EventType, &ev.Actor, &ev.Action,
			&ev.TargetType, &ev.TargetID, &ev.Outcome, &payload, &link.Seq, &prev, &hash, &link.Nonce); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(payload, &ev.Payload); err != nil {
			t.Fatal(err)
		}
		if link.Canonical, err = rules.Canonicalize(ev); err != nil {
			t.Fatal(err)
		}
		copy(link.PrevHash[:], prev)
		copy(link.Hash[:], hash)
		chains[ev.TenantID] = append(chains[ev.TenantID], link)
	}
	for tenant, links := range chains {
		if err := rules.VerifyChain(rules.Link{}, links); err != nil {
			t.Errorf("tenant %s: %v", tenant, err)
		}
	}
	t.Logf("verified %d tenant chains", len(chains))
}

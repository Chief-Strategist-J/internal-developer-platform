/*
ALGORITHM & ARCHITECTURE BLUEPRINT: PER-TENANT AUDIT HASH CHAIN WRITER (data F-23, P0-02)

 1. Role:
    - Links each stored audit event to its tenant's previous one inside the insert transaction.
 2. Invariants:
    - A transaction-scoped advisory lock per tenant keeps chain_seq gapless across replicas.
    - The hashed content is rebuilt from the stored column values, so a row can be verified later.
    - Zero inline comments below this header.
*/
package adapters

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"

	"internal-developer-platform/src/features/platform-audit-trail/internal/contracts"
	"internal-developer-platform/src/features/platform-audit-trail/internal/domain/rules"
	"internal-developer-platform/src/features/platform-audit-trail/internal/infrastructure/queries"
)

func chainHead(ctx context.Context, tx *sql.Tx, tenantID string) (rules.Link, error) {
	var head rules.Link
	if _, err := tx.ExecContext(ctx, queries.FlowLockAuditChain, tenantID); err != nil {
		return head, err
	}
	var hash []byte
	err := tx.QueryRowContext(ctx, queries.FlowSelectAuditChainHead, tenantID).Scan(&head.Seq, &hash)
	if errors.Is(err, sql.ErrNoRows) {
		return head, nil
	}
	copy(head.Hash[:], hash)
	return head, err
}

func canonicalEvent(ev contracts.AuditEvent, row contracts.Row) ([]byte, error) {
	var payload map[string]any
	if err := json.Unmarshal([]byte(row.Payload), &payload); err != nil {
		return nil, err
	}
	d := ev.Data
	return rules.Canonicalize(rules.ChainEvent{
		TenantID: row.TenantID, EventID: row.ID, OccurredAtNano: row.OccurredAtNS, EventType: row.EventType,
		Actor: d.Actor.SubjectID, Action: d.Action.Verb, TargetType: d.Target.Type, TargetID: d.Target.ResourceID,
		Outcome: d.Outcome.Status, Payload: payload,
	})
}

func nextLink(ctx context.Context, tx *sql.Tx, ev contracts.AuditEvent, row contracts.Row) (rules.Link, error) {
	head, err := chainHead(ctx, tx, row.TenantID)
	if err != nil {
		return head, err
	}
	canonical, err := canonicalEvent(ev, row)
	if err != nil {
		return head, err
	}
	nonce := make([]byte, rules.HashSize)
	if _, err = rand.Read(nonce); err != nil {
		return head, err
	}
	return rules.NextLink(head, canonical, nonce), nil
}

-- migration:      20270101210000
-- description:    create self_service_provisioning voting_rounds, voting_items and votes
-- author:         platform-core
-- date:           2027-01-01T21:00:00Z
-- reversible:     YES
-- lock_impact:    NONE
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s
-- recipe:         TABLE | FORCE RLS | GRANT

SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE TABLE IF NOT EXISTS self_service_provisioning.voting_rounds (
    tenant_id VARCHAR(128) NOT NULL,
    id VARCHAR(128) NOT NULL,
    title TEXT NOT NULL,
    votes_per_person INTEGER NOT NULL,
    max_votes_per_item INTEGER NOT NULL,
    closes_at TIMESTAMPTZ NOT NULL,
    created_by VARCHAR(255) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT voting_rounds_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT voting_rounds_tenant_ck CHECK (tenant_id <> '' AND tenant_id = btrim(tenant_id)),
    CONSTRAINT voting_rounds_title_ck CHECK (title <> '' AND title = btrim(title)),
    CONSTRAINT voting_rounds_budget_ck CHECK (votes_per_person > 0 AND max_votes_per_item > 0 AND max_votes_per_item <= votes_per_person),
    CONSTRAINT voting_rounds_closes_ck CHECK (closes_at > created_at)
);

CREATE TABLE IF NOT EXISTS self_service_provisioning.voting_items (
    tenant_id VARCHAR(128) NOT NULL,
    round_id VARCHAR(128) NOT NULL,
    id VARCHAR(128) NOT NULL,
    title TEXT NOT NULL,
    description TEXT NOT NULL,
    position INTEGER NOT NULL,
    CONSTRAINT voting_items_pkey PRIMARY KEY (tenant_id, round_id, id),
    CONSTRAINT voting_items_round_fk FOREIGN KEY (tenant_id, round_id) REFERENCES self_service_provisioning.voting_rounds (tenant_id, id),
    CONSTRAINT voting_items_title_ck CHECK (title <> '' AND title = btrim(title)),
    CONSTRAINT voting_items_position_ck CHECK (position >= 0)
);

CREATE TABLE IF NOT EXISTS self_service_provisioning.votes (
    tenant_id VARCHAR(128) NOT NULL,
    round_id VARCHAR(128) NOT NULL,
    voter_id VARCHAR(255) NOT NULL,
    item_id VARCHAR(128) NOT NULL,
    vote_count INTEGER NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT votes_pkey PRIMARY KEY (tenant_id, round_id, voter_id, item_id),
    CONSTRAINT votes_item_fk FOREIGN KEY (tenant_id, round_id, item_id) REFERENCES self_service_provisioning.voting_items (tenant_id, round_id, id),
    CONSTRAINT votes_count_ck CHECK (vote_count > 0)
);

ALTER TABLE self_service_provisioning.voting_rounds ENABLE ROW LEVEL SECURITY;
ALTER TABLE self_service_provisioning.voting_rounds FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS voting_rounds_tenant_isolation ON self_service_provisioning.voting_rounds;
CREATE POLICY voting_rounds_tenant_isolation ON self_service_provisioning.voting_rounds
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''));
REVOKE ALL ON self_service_provisioning.voting_rounds FROM PUBLIC;
GRANT SELECT, INSERT ON self_service_provisioning.voting_rounds TO svc_self_service_provisioning;

ALTER TABLE self_service_provisioning.voting_items ENABLE ROW LEVEL SECURITY;
ALTER TABLE self_service_provisioning.voting_items FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS voting_items_tenant_isolation ON self_service_provisioning.voting_items;
CREATE POLICY voting_items_tenant_isolation ON self_service_provisioning.voting_items
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''));
REVOKE ALL ON self_service_provisioning.voting_items FROM PUBLIC;
GRANT SELECT, INSERT ON self_service_provisioning.voting_items TO svc_self_service_provisioning;

ALTER TABLE self_service_provisioning.votes ENABLE ROW LEVEL SECURITY;
ALTER TABLE self_service_provisioning.votes FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS votes_tenant_isolation ON self_service_provisioning.votes;
CREATE POLICY votes_tenant_isolation ON self_service_provisioning.votes
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''));
REVOKE ALL ON self_service_provisioning.votes FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE, DELETE ON self_service_provisioning.votes TO svc_self_service_provisioning;

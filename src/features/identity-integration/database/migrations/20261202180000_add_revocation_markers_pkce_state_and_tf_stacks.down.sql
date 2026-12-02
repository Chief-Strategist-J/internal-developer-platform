ALTER TABLE IF EXISTS identity_integration.identity_ci_trusts
    DROP COLUMN IF EXISTS pr_ref,
    DROP COLUMN IF EXISTS terraform_stack_hcl,
    DROP COLUMN IF EXISTS resolved_repo_id;

DROP TABLE IF EXISTS identity_integration.identity_oidc_states;
DROP TABLE IF EXISTS identity_integration.identity_revocation_markers;

SET lock_timeout = '3s';
SET statement_timeout = '10s';

DROP TABLE IF EXISTS policy_as_code.terraform_plan_checks;
ALTER TABLE policy_as_code.policies DROP CONSTRAINT IF EXISTS policies_enforcement_point_ck;
ALTER TABLE policy_as_code.policies
    ADD CONSTRAINT policies_enforcement_point_ck
    CHECK (enforcement_point IN ('CEL', 'PSA', 'PC', 'BA', 'ORG', 'CI', 'ACD'));

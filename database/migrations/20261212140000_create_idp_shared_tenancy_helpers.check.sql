SELECT f AS missing_function
FROM unnest(ARRAY[
    'idp_shared.current_tenant_id()',
    'idp_shared.current_tenant_text()',
    'idp_shared.apply_tenant_isolation(regclass,name[],name,boolean)',
    'idp_shared.apply_outbox_relay_policy(regclass,name)'
]) AS f
WHERE to_regprocedure(f) IS NULL;

SELECT 'transition rows missing' AS violation
WHERE (SELECT count(*) FROM routing.network_change_transitions) <> 18;

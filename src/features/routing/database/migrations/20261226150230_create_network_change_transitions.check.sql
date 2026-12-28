SELECT 'transition rows missing' AS violation
WHERE (SELECT count(*) FROM routing.network_change_transitions WHERE NOT (from_state = 'APPROVED' AND to_state = 'EXPIRED')) <> 18;

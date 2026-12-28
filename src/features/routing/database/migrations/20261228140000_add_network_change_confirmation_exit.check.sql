SELECT 'routing confirmation exit transition missing' AS violation
WHERE NOT EXISTS (SELECT 1 FROM routing.network_change_transitions WHERE from_state = 'PENDING_CONFIRMATION' AND to_state = 'AWAITING_SYNC');

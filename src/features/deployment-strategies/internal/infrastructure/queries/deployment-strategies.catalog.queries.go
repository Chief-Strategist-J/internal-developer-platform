/*
ALGORITHM & ARCHITECTURE BLUEPRINT: STRATEGY CATALOG SQL (V.3 role 12, D-01)

1. Purpose: read of the global strategy_catalog reference table.
2. Invariants: zero inline comments below this header.
*/
package queries

const QueryListStrategyCatalog = `
SELECT key, display_name, description, plan_strategy_type, parameters, sort_order
FROM deployment_strategies.strategy_catalog
WHERE active
ORDER BY sort_order, key;`

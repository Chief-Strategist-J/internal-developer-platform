/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INCIDENT MANAGEMENT READ TYPES (V.3 role 04)

 1. Role:
    - The timeline page query.
 2. Invariants:
    - The tenant comes from the verified principal. Zero inline comments below this header.
*/
package contracts

import "time"

type TimelineQuery struct {
	TenantID   string
	IncidentID string
	AfterAt    *time.Time
	AfterTie   string
	Limit      int
}

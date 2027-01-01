/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ACTIVE INCIDENTS OVERVIEW TYPES (V.3 role 07, BR-INC-01, BR-INC-05)

 1. Role:
    - The open and resolved-today incidents of the reliability overview.
 2. Invariants:
    - OpenCount is exact even when the list is cut at the page maximum. Zero inline comments below this header.
*/
package contracts

import "time"

func UTCMidnight(t time.Time) time.Time { return t.UTC().Truncate(24 * time.Hour) }

type Overview struct {
	OpenCount     int
	Open          []Incident
	ResolvedToday []Incident
}

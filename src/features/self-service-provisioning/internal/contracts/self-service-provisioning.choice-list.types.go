/*
ALGORITHM & ARCHITECTURE BLUEPRINT: TENANT CHOICE LIST TYPES

 1. Role:
    - User-managed dropdown values, one row per tenant and list key.
 2. Invariants:
    - Zero inline comments below this header.
*/
package contracts

import "time"

type ChoiceList struct {
	Key       string    `json:"key"`
	Values    []string  `json:"values"`
	Version   int64     `json:"version"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type ChoiceListRequest struct {
	Values []string `json:"values"`
}

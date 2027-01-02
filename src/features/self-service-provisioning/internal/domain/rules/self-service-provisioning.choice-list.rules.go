/*
ALGORITHM & ARCHITECTURE BLUEPRINT: TENANT CHOICE LIST RULES

 1. Role:
    - Values are present, trimmed, non-empty and unique; size is bounded by the API body and array limits.
 2. Invariants:
    - Zero inline comments below this header.
*/
package rules

import (
	"strings"

	sharederrors "internal-developer-platform/src/shared/errors"
)

func ValidateChoiceValues(values []string) error {
	if values == nil {
		return sharederrors.NewValidationError("values is required").At("values")
	}
	seen := make(map[string]bool, len(values))
	for _, v := range values {
		if v == "" || v != strings.TrimSpace(v) || strings.ContainsRune(v, 0) || seen[v] {
			return sharederrors.NewValidationError("values must be unique, non-empty and without surrounding spaces").At("values")
		}
		seen[v] = true
	}
	return nil
}

/*
ALGORITHM & ARCHITECTURE BLUEPRINT: Mesh SETTINGS RULES

  - Every limit is positive, and no window choice or default exceeds the maximum window.
*/
package rules

import (
	"slices"

	"internal-developer-platform/src/features/mesh/internal/contracts"
)

const secondsPerMinute = 60

func ValidSettings(s contracts.SettingsCommand) string {
	if min(s.RequestTimeoutSeconds, s.MaxItems, s.DefaultWindowSeconds, s.MaxWindowSeconds) <= 0 {
		return "every limit must be a positive number"
	}
	if s.DefaultWindowSeconds > s.MaxWindowSeconds {
		return "defaultWindowSeconds must not exceed maxWindowSeconds"
	}
	if len(s.WindowChoicesMinutes) == 0 || slices.Min(s.WindowChoicesMinutes) <= 0 {
		return "windowChoicesMinutes needs at least one positive number"
	}
	if slices.Max(s.WindowChoicesMinutes)*secondsPerMinute > s.MaxWindowSeconds {
		return "every window choice must fit in maxWindowSeconds"
	}
	return ""
}

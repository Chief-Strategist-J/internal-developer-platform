/*
ALGORITHM & ARCHITECTURE BLUEPRINT: Mesh SETTINGS RULES

  - Every limit is positive, and no window choice or default exceeds the maximum window.
*/
package rules

import (
	"fmt"
	"slices"

	"internal-developer-platform/src/features/mesh/internal/contracts"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

const secondsPerMinute = 60

// ValidSettings returns every field problem; details name limits, never the sent value.
func ValidSettings(s contracts.SettingsCommand) []sharedErrors.ProblemFieldError {
	issues := positiveIssues(s)
	if s.MaxWindowSeconds > 0 && s.DefaultWindowSeconds > s.MaxWindowSeconds {
		detail := fmt.Sprintf("defaultWindowSeconds must be at most maxWindowSeconds (%d seconds)", s.MaxWindowSeconds)
		issues = append(issues, issue("defaultWindowSeconds", detail))
	}
	if len(s.WindowChoicesMinutes) == 0 {
		return append(issues, issue("windowChoicesMinutes", "windowChoicesMinutes needs at least one positive number of minutes"))
	}
	return append(issues, choiceIssues(s)...)
}

func positiveIssues(s contracts.SettingsCommand) []sharedErrors.ProblemFieldError {
	var issues []sharedErrors.ProblemFieldError
	names := []string{"requestTimeoutSeconds", "maxItems", "defaultWindowSeconds", "maxWindowSeconds"}
	for i, value := range []int{s.RequestTimeoutSeconds, s.MaxItems, s.DefaultWindowSeconds, s.MaxWindowSeconds} {
		if value <= 0 {
			issues = append(issues, issue(names[i], names[i]+" must be a positive number"))
		}
	}
	return issues
}

func choiceIssues(s contracts.SettingsCommand) []sharedErrors.ProblemFieldError {
	const field = "windowChoicesMinutes"
	if slices.Min(s.WindowChoicesMinutes) <= 0 {
		return []sharedErrors.ProblemFieldError{issue(field, field+" must contain only positive numbers of minutes")}
	}
	if s.MaxWindowSeconds > 0 && slices.Max(s.WindowChoicesMinutes) > s.MaxWindowSeconds/secondsPerMinute {
		detail := fmt.Sprintf("every window choice must be at most %d minutes, because maxWindowSeconds is %d seconds", s.MaxWindowSeconds/secondsPerMinute, s.MaxWindowSeconds)
		return []sharedErrors.ProblemFieldError{issue(field, detail)}
	}
	return nil
}

func issue(field, detail string) sharedErrors.ProblemFieldError {
	return sharedErrors.ProblemFieldError{Pointer: "#/" + field, Detail: detail, Rule: contracts.RuleSettings}
}

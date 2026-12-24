package errors_test

import (
	"strings"
	"testing"

	sharederrors "internal-developer-platform/src/shared/errors"
)

func TestClientProblemHidesInternalText(t *testing.T) {
	for message, shown := range map[string]bool{
		"name is required": true,
		`pq: duplicate key value violates unique constraint "apps_name_key"`: false,
		"fetch failed: dial tcp 10.0.0.5:5432: connection refused":           false,
	} {
		detail := sharederrors.NewValidationError(message).ToProblemDetailsWithConfig("", 10, "/", "", "").Detail
		if (detail == message) != shown || (!shown && strings.Contains(detail, "10.0.0.5")) {
			t.Errorf("%q produced detail %q", message, detail)
		}
	}
}

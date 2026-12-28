package observability

import (
	"testing"

	"internal-developer-platform/src/shared/kernel"
)

func TestErrorKindReadsKindField(t *testing.T) {
	if got := ErrorKind(kernel.NewPortError(kernel.PortErrorNotFound, "missing", nil)); got != "not_found" {
		t.Fatalf("got %q", got)
	}
}

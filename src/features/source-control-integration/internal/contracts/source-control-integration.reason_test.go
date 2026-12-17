package contracts

import (
	"errors"
	"fmt"
	"testing"

	"internal-developer-platform/src/shared/kernel"
)

func portMessage(err error) string {
	var port *kernel.PortError
	if errors.As(err, &port) {
		return port.Message
	}
	return err.Error()
}

func TestInvalidKeepsOurReasonButNotWrappedDriverText(t *testing.T) {
	own := invalid("owner or name is malformed")
	if got := portMessage(ToPortError(own)); got != "source control request is invalid: owner or name is malformed" {
		t.Fatalf("own reason must reach the client, got %q", got)
	}
	leaky := fmt.Errorf("%w: pq: violates check constraint", ErrInvalid)
	if got := portMessage(ToPortError(leaky)); got != ErrInvalid.Error() {
		t.Fatalf("driver text must not reach the client, got %q", got)
	}
	if !errors.Is(own, ErrInvalid) {
		t.Fatal("reason error must still match ErrInvalid")
	}
}

func TestWithoutPurposeDropsOnlyThatPurpose(t *testing.T) {
	in := []string{PurposeRead, PurposeWebhook, PurposeOpenPR}
	out := WithoutPurpose(in, PurposeWebhook)
	if len(out) != 2 || out[0] != PurposeRead || out[1] != PurposeOpenPR || len(in) != 3 {
		t.Fatalf("got %v, input %v", out, in)
	}
}

func TestPublicURLMissingExplainsTheFix(t *testing.T) {
	if got := portMessage(ToPortError(ErrPublicURLMissing)); got != ErrPublicURLMissing.Error() || got == ErrInvalid.Error() {
		t.Fatalf("unexpected message %q", got)
	}
}

package rules

import (
	"context"

	"internal-developer-platform/src/shared/kernel"
)

// NearDeadline reports whether the request has less than marginSeconds left.
func NearDeadline(ctx context.Context, clock kernel.Clock, marginSeconds int) bool {
	deadline, ok := ctx.Deadline()
	return ok && deadline.Sub(clock.Now()).Seconds() < float64(marginSeconds)
}

package tests

import (
	"context"
	"testing"
	"time"

	"internal-developer-platform/src/features/source-control-integration/internal/domain/rules"
	"internal-developer-platform/src/infra/clients/kms"
)

func TestSyncStopsOnlyNearTheRequestDeadline(t *testing.T) {
	clock := kms.SystemClock{}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if rules.NearDeadline(ctx, clock, 1) || !rules.NearDeadline(ctx, clock, 3600) {
		t.Fatal("margin not applied")
	}
	if rules.NearDeadline(context.Background(), clock, 3600) {
		t.Fatal("a request without a deadline must not stop early")
	}
}

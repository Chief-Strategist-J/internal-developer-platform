/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SECRETS MANAGEMENT SWEEP BOUNDS TESTS (M-50, M-54, M-157)

 1. Role:
    - Startup inequalities, jitter bounds, the revoke attempts cap and the sweep deadline.
 2. Invariants:
    - Clock and id source are fakes; no sleeps (TS-07). Zero inline comments below this header.
*/
package tests

import (
	"context"
	"strings"
	"testing"
	"time"

	"internal-developer-platform/src/features/secrets-management/internal/contracts"
	"internal-developer-platform/src/features/secrets-management/internal/domain/rules"
	"internal-developer-platform/src/features/secrets-management/internal/infrastructure/adapters"
)

const smtUpstreamStep = 10 * time.Second

func smtDefaults() contracts.Config { return contracts.Config{}.WithDefaults() }

func TestM157_StartupInequalitiesFailFast(t *testing.T) {
	cases := map[string]func(c *contracts.Config){
		"attempts above the amplification cap":    func(c *contracts.Config) { c.MaxRevokeAttempts = c.RevokeAmplificationCap + 1 },
		"sweep interval below one upstream call":  func(c *contracts.Config) { c.SweepIntervalSeconds = c.UpstreamTimeoutSeconds - 1 },
		"shutdown below the uninterruptible unit": func(c *contracts.Config) { c.ShutdownDeadlineSeconds = c.UpstreamTimeoutSeconds - 1 },
		"backoff base above its cap":              func(c *contracts.Config) { c.RevokeBackoffSeconds = c.MaxRevokeBackoffSeconds + 1 },
		"jitter above one hundred percent":        func(c *contracts.Config) { c.RevokeJitterPercent = 101 },
	}
	for name, mutate := range cases {
		cfg := smtDefaults()
		mutate(&cfg)
		if err := cfg.Validate(); err == nil {
			t.Errorf("%s must be refused", name)
		}
		if err := cfg.Validate(); !strings.Contains(err.Error(), "secrets-management") {
			t.Errorf("%s: error must name the feature, got %v", name, err)
		}
	}
	ok := smtDefaults()
	ok.ShutdownDeadlineSeconds = ok.UpstreamTimeoutSeconds
	if err := ok.Validate(); err != nil {
		t.Fatalf("boundary values are valid: %v", err)
	}
}

func TestM54_JitterStaysInsideTheBackoffCeiling(t *testing.T) {
	cfg := smtDefaults()
	for attempts := 1; attempts <= cfg.MaxRevokeAttempts; attempts++ {
		ceiling := rules.RevokeBackoffCeiling(attempts, cfg)
		for _, id := range []string{"00000000", "7fffffff", "ffffffff", "zz", ""} {
			delay := rules.RevokeBackoffSeconds(attempts, cfg, rules.JitterUnit(id))
			if delay < 1 || delay > ceiling {
				t.Fatalf("attempt %d id %q: delay %d outside [1,%d]", attempts, id, delay, ceiling)
			}
		}
	}
	floored := cfg
	floored.RevokeJitterPercent = 50
	ceiling := rules.RevokeBackoffCeiling(cfg.MaxRevokeAttempts, floored)
	if low := rules.RevokeBackoffSeconds(cfg.MaxRevokeAttempts, floored, 0); low != ceiling/2 {
		t.Fatalf("50%% jitter keeps half the ceiling as a floor, got %d of %d", low, ceiling)
	}
	if rules.RevokeBackoffSeconds(1, cfg, rules.JitterUnit("00000000")) == rules.RevokeBackoffSeconds(1, cfg, rules.JitterUnit("c0000000")) {
		t.Fatal("different ids must spread retries")
	}
}

func TestM50_RevokeAttemptsNeverExceedTheCap(t *testing.T) {
	f := smtLeaseFixture(t, adapters.NewPostgresAdapter(smtOpenDB(t)))
	cfg := smtDefaults()
	out, err := f.issue("k1")
	smtMust(t, err)
	f.db.failRevoke = true
	_, err = f.svc.RevokeLease(context.Background(), f.change(out.Lease))
	smtMust(t, err)
	lease := f.only(t)
	for round := 1; round <= 3*cfg.RevokeAmplificationCap; round++ {
		lease = f.sweepAt(t, round*smtHour)
	}
	if lease.State != contracts.LeaseOrphaned {
		t.Fatalf("lease must be orphaned at the cap, got %s", lease.State)
	}
	if f.db.revokes != cfg.MaxRevokeAttempts || f.db.revokes > cfg.RevokeAmplificationCap {
		t.Fatalf("upstream calls %d, want exactly %d and never above cap %d", f.db.revokes, cfg.MaxRevokeAttempts, cfg.RevokeAmplificationCap)
	}
}

func TestM157_SweepStopsBeforeAUnitThatCannotFinish(t *testing.T) {
	f := smtLeaseFixture(t, adapters.NewPostgresAdapter(smtOpenDB(t)))
	const leases = 5
	for i := 0; i < leases; i++ {
		_, err := f.issue("k" + string(rune('a'+i)))
		smtMust(t, err)
	}
	f.clock.offset = 3 * smtHour
	f.db.onRevoke = func() { f.clock.offset += int(smtUpstreamStep / time.Second) }
	ctx, cancel := context.WithDeadline(context.Background(), f.clock.Now().Add(25*time.Second))
	defer cancel()
	swept, err := f.svc.SweepLeases(ctx, smtSweepLimit)
	smtMust(t, err)
	if swept != 2 || f.db.revokes != 2 {
		t.Fatalf("a 25s budget fits two 10s units, swept %d revoked %d", swept, f.db.revokes)
	}
	f.db.onRevoke = nil
	swept, err = f.svc.SweepLeases(context.Background(), smtSweepLimit)
	smtMust(t, err)
	if swept != leases-2 || len(f.db.accounts) != 0 {
		t.Fatalf("the next tick finishes the rest, swept %d accounts %d", swept, len(f.db.accounts))
	}
}

func TestM157_SweepStopsOnShutdown(t *testing.T) {
	f := smtLeaseFixture(t, adapters.NewPostgresAdapter(smtOpenDB(t)))
	for _, k := range []string{"a", "b", "c"} {
		_, err := f.issue(k)
		smtMust(t, err)
	}
	f.clock.offset = 3 * smtHour
	ctx, cancel := context.WithCancel(context.Background())
	f.db.onRevoke = cancel
	swept, err := f.svc.SweepLeases(ctx, smtSweepLimit)
	smtMust(t, err)
	if swept != 1 || f.db.revokes != 1 {
		t.Fatalf("the unit in flight finishes and no new one starts, swept %d revoked %d", swept, f.db.revokes)
	}
	if len(f.db.accounts) != 2 {
		t.Fatalf("the finished unit must commit its outcome, accounts left %d", len(f.db.accounts))
	}
}

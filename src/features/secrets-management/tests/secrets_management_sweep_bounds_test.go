/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SECRETS MANAGEMENT SWEEP BOUNDS TESTS (M-50, M-54, M-157)

 1. Role:
    - Startup inequalities, jitter bounds, the revoke attempts cap and the sweep deadline.
 2. Invariants:
    - Clock and id source are fakes; no sleeps (TS-07). Zero inline comments below this header.
*/
package tests

import (
	"internal-developer-platform/src/features/secrets-management/internal/contracts"
	"internal-developer-platform/src/features/secrets-management/internal/domain/rules"
	"strings"
	"testing"
	"time"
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

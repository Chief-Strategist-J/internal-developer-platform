// Package errors checks that a throttled dependency is not reported as the caller being rate limited.
package errors

import "testing"

func TestDownstreamThrottleIsNotCallerRateLimit(t *testing.T) {
	err := NewDownstreamRateLimitedError("throttled")
	if err.StatusCode != catalogSpecs[err.CanonicalCode].Status || err.CanonicalCode != "OVERLOADED" || !err.Retryable {
		t.Fatalf("got %d %s", err.StatusCode, err.CanonicalCode)
	}
}

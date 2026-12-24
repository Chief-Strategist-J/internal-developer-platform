// Package errors checks that a throttled dependency is not reported as the caller being rate limited.
package errors

import (
	"net/http"
	"testing"
)

func TestDownstreamThrottleIsNotCallerRateLimit(t *testing.T) {
	err := NewDownstreamRateLimitedError("throttled")
	if err.StatusCode != http.StatusServiceUnavailable || err.CanonicalCode != "OVERLOADED" || !err.Retryable {
		t.Fatalf("got %d %s", err.StatusCode, err.CanonicalCode)
	}
}

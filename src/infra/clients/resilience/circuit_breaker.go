package resilience

import (
	"sync"
	"time"
)

type breakerSample struct {
	at     time.Time
	failed bool
}

type CircuitBreaker struct {
	mu                   sync.RWMutex
	state                CircuitState
	failureCount         int
	halfOpenSuccessCount int
	halfOpenAttempts     int
	lastStateChange      time.Time
	samples              []breakerSample
	config               ResilienceConfig
}

func NewCircuitBreaker(config ResilienceConfig) *CircuitBreaker {
	return &CircuitBreaker{
		state:           CircuitStateClosed,
		lastStateChange: time.Now().UTC(),
		config:          config,
	}
}

func (cb *CircuitBreaker) State() CircuitState {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	cb.evaluateStateChange()
	return cb.state
}

func (cb *CircuitBreaker) Allow() bool {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	cb.evaluateStateChange()

	if cb.state == CircuitStateClosed {
		return true
	}

	if cb.state == CircuitStateHalfOpen {
		if cb.halfOpenAttempts < cb.config.HalfOpenMaxRequests {
			cb.halfOpenAttempts++
			return true
		}
		return false
	}

	return false
}

func (cb *CircuitBreaker) RecordSuccess() {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	if cb.state == CircuitStateHalfOpen {
		cb.halfOpenSuccessCount++
		if cb.halfOpenSuccessCount >= cb.config.HalfOpenMaxRequests {
			cb.state = CircuitStateClosed
			cb.failureCount = 0
			cb.halfOpenSuccessCount = 0
			cb.halfOpenAttempts = 0
			cb.lastStateChange = time.Now().UTC()
		}
		return
	}

	if cb.state == CircuitStateClosed {
		cb.failureCount = 0
		cb.recordWindowSample(false)
	}
}

func (cb *CircuitBreaker) RecordFailure() {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	if cb.state == CircuitStateHalfOpen {
		cb.state = CircuitStateOpen
		cb.failureCount = cb.config.FailureThreshold
		cb.halfOpenSuccessCount = 0
		cb.halfOpenAttempts = 0
		cb.samples = nil
		cb.lastStateChange = time.Now().UTC()
		return
	}

	if cb.state == CircuitStateClosed {
		cb.failureCount++
		cb.recordWindowSample(true)
		if cb.shouldOpenClosedBreaker() {
			cb.state = CircuitStateOpen
			cb.lastStateChange = time.Now().UTC()
		}
	}
}

func (cb *CircuitBreaker) recordWindowSample(failed bool) {
	if cb.config.BreakerWindow <= 0 {
		return
	}
	now := time.Now().UTC()
	cutoff := now.Add(-cb.config.BreakerWindow)
	kept := cb.samples[:0]
	for _, s := range cb.samples {
		if s.at.After(cutoff) {
			kept = append(kept, s)
		}
	}
	cb.samples = append(kept, breakerSample{at: now, failed: failed})
}

func (cb *CircuitBreaker) shouldOpenClosedBreaker() bool {
	if cb.config.BreakerWindow <= 0 {
		return cb.config.FailureThreshold > 0 && cb.failureCount >= cb.config.FailureThreshold
	}
	minSamples := cb.config.BreakerMinSamples
	if minSamples <= 0 {
		minSamples = cb.config.FailureThreshold
	}
	if len(cb.samples) < minSamples || len(cb.samples) == 0 {
		return false
	}
	failures := 0
	for _, s := range cb.samples {
		if s.failed {
			failures++
		}
	}
	if cb.config.BreakerFailureRate > 0 {
		return float64(failures)/float64(len(cb.samples)) >= cb.config.BreakerFailureRate
	}
	return cb.config.FailureThreshold > 0 && failures >= cb.config.FailureThreshold
}

func (cb *CircuitBreaker) evaluateStateChange() {
	if cb.state == CircuitStateOpen {
		if time.Since(cb.lastStateChange) >= cb.config.RecoveryTimeout {
			cb.state = CircuitStateHalfOpen
			cb.halfOpenAttempts = 0
			cb.halfOpenSuccessCount = 0
			cb.lastStateChange = time.Now().UTC()
		}
	}
}

package resilience

import (
	"context"
	"crypto/rand"
	stderrors "errors"
	"math"
	"math/big"
	"strings"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/constants"
	"internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/kernel"
)

const (
	spanAttempt           = "attempt"
	attrAttemptNumber     = "attempt.number"
	eventBreakerOpen      = "breaker.open"
	eventBulkheadRejected = "bulkhead.rejected"
	eventRetryBudgetOut   = "retry.budget_exhausted"
	eventRetryScheduled   = "retry.scheduled"
	attrRetryDelayMs      = "retry.delay_ms"
)

var globalDisabledKillSwitches atomic.Pointer[map[string]bool]

func SetGlobalKillSwitches(disabled map[string]bool) {
	cp := make(map[string]bool, len(disabled))
	for k, v := range disabled {
		if trimmed := strings.TrimSpace(k); trimmed != "" && v {
			cp[trimmed] = true
		}
	}
	globalDisabledKillSwitches.Store(&cp)
}

func IsIntegrationDisabled(integrationID, killSwitchKey string) bool {
	mPtr := globalDisabledKillSwitches.Load()
	if mPtr == nil {
		return false
	}
	m := *mPtr
	return (integrationID != "" && m[integrationID]) || (killSwitchKey != "" && m[killSwitchKey])
}

type ResilienceExecutor struct {
	bulkhead       *Bulkhead
	circuitBreaker *CircuitBreaker
	retryBudget    *RetryBudget
	config         ResilienceConfig
}

type RetryAfterProvider interface {
	RetryAfterDuration() time.Duration
}

type retryAfterError struct {
	err        error
	retryAfter time.Duration
}

func (e retryAfterError) Error() string                     { return e.err.Error() }
func (e retryAfterError) Unwrap() error                     { return e.err }
func (e retryAfterError) RetryAfterDuration() time.Duration { return e.retryAfter }

func WithRetryAfter(err error, retryAfter time.Duration) error {
	if err == nil || retryAfter <= 0 {
		return err
	}
	return retryAfterError{err: err, retryAfter: retryAfter}
}

func NewResilienceExecutor(config ResilienceConfig) *ResilienceExecutor {
	return &ResilienceExecutor{
		bulkhead:       NewBulkhead(config.MaxConcurrentRequests),
		circuitBreaker: NewCircuitBreaker(config),
		retryBudget:    SharedRetryBudget(config.Provider, config.RetryMaxBudgetRatio, 100.0),
		config:         config,
	}
}

func (e *ResilienceExecutor) Execute(ctx context.Context, isIdempotent bool, operation func(ctx context.Context) error) error {
	release, err := e.prepareExecution(ctx)
	if err != nil {
		return err
	}
	defer release()

	e.retryBudget.RecordRequest()
	return e.runAttemptLoop(ctx, isIdempotent, operation)
}

func (e *ResilienceExecutor) prepareExecution(ctx context.Context) (func(), error) {
	if IsIntegrationDisabled(e.config.IntegrationID, e.config.KillSwitchKey) {
		return nil, errors.NewDownstreamUnavailableError("integration disabled by kill switch")
	}
	if err := ValidateDeadlineBudget(ctx, e.config.MinDeadlineMargin, e.config.ConnectTimeout); err != nil {
		return nil, err
	}
	if !e.circuitBreaker.Allow() {
		instrument.AddEvent(ctx, eventBreakerOpen)
		return nil, errors.NewDownstreamUnavailableError("circuit breaker open for downstream call")
	}
	release, acquired := e.bulkhead.TryAcquire()
	if !acquired {
		instrument.AddEvent(ctx, eventBulkheadRejected)
		return nil, errors.NewDownstreamRateLimitedError("bulkhead capacity saturated for downstream call")
	}
	return release, nil
}

func (e *ResilienceExecutor) maxAttemptCount(isIdempotent bool) int {
	if !isIdempotent || e.config.MaxRetries < 1 {
		return 1
	}
	return e.config.MaxRetries
}

func (e *ResilienceExecutor) executeRetryWait(ctx context.Context, attempt int, lastErr error) (bool, error) {
	if !e.retryBudget.TryAcquireRetryToken() {
		instrument.AddEvent(ctx, eventRetryBudgetOut)
		return false, nil
	}
	delay := e.effectiveBackoff(attempt, lastErr)
	if err := ValidateDeadlineBudget(ctx, e.config.MinDeadlineMargin+delay, e.config.ConnectTimeout); err != nil {
		return false, err
	}
	instrument.AddEvent(ctx, eventRetryScheduled, attribute.Int(attrAttemptNumber, attempt+1), attribute.Int64(attrRetryDelayMs, delay.Milliseconds()))
	select {
	case <-time.After(delay):
		return true, nil
	case <-ctx.Done():
		return false, errors.NewDeadlineExceededError("operation context expired during backoff")
	}
}

func (e *ResilienceExecutor) effectiveBackoff(attempt int, lastErr error) time.Duration {
	delay := e.calculateBackoff(attempt)
	ra := extractRetryAfter(lastErr)
	if ra <= 0 {
		return delay
	}
	if e.config.MaxRetryAfter > 0 && ra > e.config.MaxRetryAfter {
		ra = e.config.MaxRetryAfter
	}
	if ra > delay {
		return ra
	}
	return delay
}

func extractRetryAfter(err error) time.Duration {
	var pe *kernel.PortError
	if stderrors.As(err, &pe) && pe.RetryAfter > 0 {
		return pe.RetryAfter
	}
	var rap RetryAfterProvider
	if stderrors.As(err, &rap) {
		return rap.RetryAfterDuration()
	}
	return 0
}

func (e *ResilienceExecutor) runAttemptLoop(ctx context.Context, isIdempotent bool, operation func(ctx context.Context) error) error {
	var lastErr error
	maxAttempts := e.maxAttemptCount(isIdempotent)

	for attempt := 0; attempt < maxAttempts; attempt++ {
		if attempt > 0 {
			cont, waitErr := e.executeRetryWait(ctx, attempt, lastErr)
			if waitErr != nil {
				markAttemptsExhausted(waitErr)
				return waitErr
			}
			if !cont {
				break
			}
		}

		err := e.runAttempt(ctx, attempt, operation)
		if err == nil {
			e.circuitBreaker.RecordSuccess()
			return nil
		}
		lastErr = err
		if !e.isRetryable(err) || !isIdempotent {
			e.recordBreakerFailure(err)
			return err
		}
	}
	markAttemptsExhausted(lastErr)
	e.recordBreakerFailure(lastErr)
	return lastErr
}

func markAttemptsExhausted(err error) {
	var pe *kernel.PortError
	if stderrors.As(err, &pe) {
		pe.AttemptsExhausted = true
	}
}

func (e *ResilienceExecutor) recordBreakerFailure(err error) {
	if shouldTripCircuitBreaker(err) {
		e.circuitBreaker.RecordFailure()
	}
}

func shouldTripCircuitBreaker(err error) bool {
	if err == nil {
		return false
	}
	var appErr *errors.ApplicationError
	if stderrors.As(err, &appErr) {
		return appErr.CanonicalCode == constants.ErrCodeDependencyUnavailable ||
			appErr.CanonicalCode == constants.ErrCodeDeadlineExceeded
	}
	var pe *kernel.PortError
	if stderrors.As(err, &pe) {
		return pe.Kind == kernel.PortErrorUnavailable ||
			pe.Kind == kernel.PortErrorUnknown ||
			pe.Kind == kernel.PortErrorCredential
	}
	return true
}

func (e *ResilienceExecutor) runAttempt(ctx context.Context, attempt int, operation func(ctx context.Context) error) error {
	var raw error
	_ = instrument.ClientSpan(ctx, spanAttempt, func(attemptCtx context.Context) error {
		raw = operation(attemptCtx)
		return raw
	}, attribute.Int(attrAttemptNumber, attempt+1))
	return raw
}

func (e *ResilienceExecutor) isRetryable(err error) bool {
	var appErr *errors.ApplicationError
	if stderrors.As(err, &appErr) {
		return appErr.Retryable
	}
	var pe *kernel.PortError
	if stderrors.As(err, &pe) {
		return pe.Retryable
	}
	return false
}

func (e *ResilienceExecutor) calculateBackoff(attempt int) time.Duration {
	maxMs := float64(e.config.BackoffMax.Milliseconds())
	baseMs := float64(e.config.BackoffBase.Milliseconds())
	calculatedMs := math.Min(maxMs, baseMs*math.Pow(2, float64(attempt)))

	if calculatedMs <= 0 {
		return e.config.BackoffBase
	}

	n, randErr := rand.Int(rand.Reader, big.NewInt(int64(calculatedMs)))
	if randErr != nil {
		return time.Duration(calculatedMs) * time.Millisecond
	}

	return time.Duration(n.Int64()) * time.Millisecond
}

func (e *ResilienceExecutor) Bulkhead() *Bulkhead {
	return e.bulkhead
}

func (e *ResilienceExecutor) CircuitBreaker() *CircuitBreaker {
	return e.circuitBreaker
}

func (e *ResilienceExecutor) RetryBudget() *RetryBudget {
	return e.retryBudget
}

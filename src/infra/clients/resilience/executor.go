package resilience

import (
	"context"
	"crypto/rand"
	"math"
	"math/big"
	"time"

	"internal-developer-platform/src/shared/errors"
)

type ResilienceExecutor struct {
	bulkhead       *Bulkhead
	circuitBreaker *CircuitBreaker
	retryBudget    *RetryBudget
	config         ResilienceConfig
}

func NewResilienceExecutor(config ResilienceConfig) *ResilienceExecutor {
	return &ResilienceExecutor{
		bulkhead:       NewBulkhead(config.MaxConcurrentRequests),
		circuitBreaker: NewCircuitBreaker(config),
		retryBudget:    NewRetryBudget(config.RetryMaxBudgetRatio, 100.0),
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
	if err := ValidateDeadlineBudget(ctx, e.config.MinDeadlineMargin, e.config.ConnectTimeout); err != nil {
		return nil, err
	}
	if !e.circuitBreaker.Allow() {
		return nil, errors.NewDownstreamUnavailableError("circuit breaker open for downstream call")
	}
	release, acquired := e.bulkhead.TryAcquire()
	if !acquired {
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

func (e *ResilienceExecutor) executeRetryWait(ctx context.Context, attempt int) (bool, error) {
	if !e.retryBudget.TryAcquireRetryToken() {
		return false, nil
	}
	if err := ValidateDeadlineBudget(ctx, e.config.MinDeadlineMargin, e.config.ConnectTimeout); err != nil {
		return false, err
	}
	select {
	case <-time.After(e.calculateBackoff(attempt)):
		return true, nil
	case <-ctx.Done():
		return false, errors.NewDeadlineExceededError("operation context expired during backoff")
	}
}

func (e *ResilienceExecutor) runAttemptLoop(ctx context.Context, isIdempotent bool, operation func(ctx context.Context) error) error {
	var lastErr error
	maxAttempts := e.maxAttemptCount(isIdempotent)

	for attempt := 0; attempt < maxAttempts; attempt++ {
		if attempt > 0 {
			cont, waitErr := e.executeRetryWait(ctx, attempt)
			if waitErr != nil {
				return waitErr
			}
			if !cont {
				break
			}
		}

		err := operation(ctx)
		if err == nil {
			e.circuitBreaker.RecordSuccess()
			return nil
		}
		lastErr = err
		if !e.isRetryable(err) || !isIdempotent {
			e.circuitBreaker.RecordFailure()
			return err
		}
	}

	e.circuitBreaker.RecordFailure()
	return lastErr
}

func (e *ResilienceExecutor) isRetryable(err error) bool {
	if appErr, ok := err.(*errors.ApplicationError); ok {
		return appErr.Retryable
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

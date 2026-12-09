package resilience

import (
	"context"
	"crypto/rand"
	"math"
	"math/big"
	"time"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/errors"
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

func (e *ResilienceExecutor) executeRetryWait(ctx context.Context, attempt int) (bool, error) {
	if !e.retryBudget.TryAcquireRetryToken() {
		instrument.AddEvent(ctx, eventRetryBudgetOut)
		return false, nil
	}
	if err := ValidateDeadlineBudget(ctx, e.config.MinDeadlineMargin, e.config.ConnectTimeout); err != nil {
		return false, err
	}
	delay := e.calculateBackoff(attempt)
	instrument.AddEvent(ctx, eventRetryScheduled, attribute.Int(attrAttemptNumber, attempt+1), attribute.Int64(attrRetryDelayMs, delay.Milliseconds()))
	select {
	case <-time.After(delay):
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

		err := e.runAttempt(ctx, attempt, operation)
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

func (e *ResilienceExecutor) runAttempt(ctx context.Context, attempt int, operation func(ctx context.Context) error) error {
	var raw error
	_ = instrument.ClientSpan(ctx, spanAttempt, func(attemptCtx context.Context) error {
		raw = operation(attemptCtx)
		return raw
	}, attribute.Int(attrAttemptNumber, attempt+1))
	return raw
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

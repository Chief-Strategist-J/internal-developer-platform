package resilience

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	apperrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/kernel"
)

func TestBulkheadSaturation(t *testing.T) {
	bulkhead := NewBulkhead(2)

	rel1, ok1 := bulkhead.TryAcquire()
	if !ok1 {
		t.Fatalf("expected first acquisition to succeed")
	}
	defer rel1()

	rel2, ok2 := bulkhead.TryAcquire()
	if !ok2 {
		t.Fatalf("expected second acquisition to succeed")
	}
	defer rel2()

	_, ok3 := bulkhead.TryAcquire()
	if ok3 {
		t.Fatalf("expected third acquisition to be rejected by bulkhead")
	}

	rel2()

	rel4, ok4 := bulkhead.TryAcquire()
	if !ok4 {
		t.Fatalf("expected acquisition to succeed after permit release")
	}
	defer rel4()
}

func TestKillSwitchFailsClosed(t *testing.T) {
	defer SetGlobalKillSwitches(nil)
	SetGlobalKillSwitches(map[string]bool{"enable_gitops_argocd_sync": true})
	cfg := DefaultResilienceConfig()
	cfg.IntegrationID = "gitops-reconciliation-argocd"
	cfg.KillSwitchKey = "enable_gitops_argocd_sync"
	ex := NewResilienceExecutor(cfg)
	err := ex.Execute(context.Background(), true, func(ctx context.Context) error {
		t.Fatal("operation must not execute when kill switch is disabled")
		return nil
	})
	if err == nil || !apperrors.IsDownstreamUnavailableError(err) {
		t.Fatalf("expected DownstreamUnavailableError, got %v", err)
	}
}

func TestCircuitBreakerLifecycle(t *testing.T) {
	cfg := DefaultResilienceConfig()
	cfg.FailureThreshold = 2
	cfg.RecoveryTimeout = 50 * time.Millisecond
	cfg.HalfOpenMaxRequests = 1

	cb := NewCircuitBreaker(cfg)

	if !cb.Allow() {
		t.Fatalf("expected closed circuit to allow calls")
	}

	cb.RecordFailure()
	if cb.State() != CircuitStateClosed {
		t.Fatalf("circuit should remain closed before threshold")
	}

	cb.RecordFailure()
	if cb.State() != CircuitStateOpen {
		t.Fatalf("circuit should open after threshold reached")
	}

	if cb.Allow() {
		t.Fatalf("expected open circuit to reject calls")
	}

	time.Sleep(60 * time.Millisecond)

	if !cb.Allow() {
		t.Fatalf("expected circuit to allow probe in half-open state")
	}
	if cb.State() != CircuitStateHalfOpen {
		t.Fatalf("circuit should be half-open")
	}

	cb.RecordSuccess()
	if cb.State() != CircuitStateClosed {
		t.Fatalf("circuit should close after successful probe")
	}
}

func TestDeadlineBudgetValidation(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()

	err := ValidateDeadlineBudget(ctx, 50*time.Millisecond, 100*time.Millisecond)
	if err == nil {
		t.Fatalf("expected deadline exceeded error when remaining budget is below margin")
	}

	validCtx, validCancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer validCancel()

	if err := ValidateDeadlineBudget(validCtx, 50*time.Millisecond, 100*time.Millisecond); err != nil {
		t.Fatalf("expected validation to pass when budget is ample: %v", err)
	}
}

func TestRetryBudgetThrottling(t *testing.T) {
	rb := NewRetryBudget(0.10, 5.0)

	for i := 0; i < 10; i++ {
		rb.TryAcquireRetryToken()
	}

	if rb.TryAcquireRetryToken() {
		t.Fatalf("expected retry token acquisition to fail when exhausted")
	}

	rb.RecordRequest()
	rb.RecordRequest()
	rb.RecordRequest()
	rb.RecordRequest()
	rb.RecordRequest()
	rb.RecordRequest()
	rb.RecordRequest()
	rb.RecordRequest()
	rb.RecordRequest()
	rb.RecordRequest()

	if !rb.TryAcquireRetryToken() {
		t.Fatalf("expected token available after 10 requests at 0.1 ratio")
	}
}

func TestResilienceExecutorIntegration(t *testing.T) {
	cfg := DefaultResilienceConfig()
	cfg.FailureThreshold = 2
	cfg.MaxRetries = 2
	cfg.BackoffBase = 1 * time.Millisecond
	cfg.BackoffMax = 5 * time.Millisecond

	exec := NewResilienceExecutor(cfg)

	t.Run("NonIdempotentDoesNotRetryOnFailure", func(t *testing.T) {
		attempts := 0
		err := exec.Execute(context.Background(), false, func(ctx context.Context) error {
			attempts++
			return apperrors.NewDownstreamUnavailableError("temporary fault")
		})
		if err == nil {
			t.Fatalf("expected error from downstream")
		}
		if attempts != 1 {
			t.Fatalf("expected exactly 1 attempt for non-idempotent operation, got %d", attempts)
		}
	})

	t.Run("IdempotentRetriesOnRetryableError", func(t *testing.T) {
		attempts := 0
		err := exec.Execute(context.Background(), true, func(ctx context.Context) error {
			attempts++
			if attempts < 2 {
				return apperrors.NewDownstreamUnavailableError("transient network blip")
			}
			return nil
		})
		if err != nil {
			t.Fatalf("expected success on retry: %v", err)
		}
		if attempts != 2 {
			t.Fatalf("expected 2 attempts, got %d", attempts)
		}
	})

	t.Run("NonRetryableErrorFailsFast", func(t *testing.T) {
		attempts := 0
		err := exec.Execute(context.Background(), true, func(ctx context.Context) error {
			attempts++
			return errors.New("permanent unrecoverable error")
		})
		if err == nil {
			t.Fatalf("expected error")
		}
		if attempts != 1 {
			t.Fatalf("expected 1 attempt for permanent error, got %d", attempts)
		}
	})

	t.Run("ClientErrorsAnd429DoNotTripCircuitBreaker", func(t *testing.T) {
		cbCfg := DefaultResilienceConfig()
		cbCfg.FailureThreshold = 2
		cbCfg.MaxRetries = 1
		cbExec := NewResilienceExecutor(cbCfg)
		for i := 0; i < 4; i++ {
			_ = cbExec.Execute(context.Background(), false, func(ctx context.Context) error {
				return apperrors.NewValidationError("bad input")
			})
			_ = cbExec.Execute(context.Background(), false, func(ctx context.Context) error {
				return apperrors.NewDownstreamRateLimitedError("throttled")
			})
		}
		if cbExec.CircuitBreaker().State() != CircuitStateClosed {
			t.Fatalf("expected circuit breaker to remain closed on 4xx/429, got %v", cbExec.CircuitBreaker().State())
		}
	})

	t.Run("PortErrorMarksAttemptsExhaustedAndRespectsRetryAfter", func(t *testing.T) {
		rCfg := DefaultResilienceConfig()
		rCfg.MaxRetries = 2
		rCfg.BackoffBase = time.Millisecond
		rCfg.BackoffMax = 5 * time.Millisecond
		rCfg.MaxRetryAfter = 20 * time.Millisecond
		rExec := NewResilienceExecutor(rCfg)
		pe := kernel.NewPortError(kernel.PortErrorThrottled, "rate limited", nil)
		pe.RetryAfter = 10 * time.Millisecond
		start := time.Now()
		err := rExec.Execute(context.Background(), true, func(ctx context.Context) error {
			return pe
		})
		elapsed := time.Since(start)
		if !pe.AttemptsExhausted || err == nil {
			t.Fatalf("expected AttemptsExhausted=true on exhausted retries, got %+v err=%v", pe, err)
		}
		if elapsed < 8*time.Millisecond {
			t.Fatalf("expected RetryAfter backoff >= 8ms, got %v", elapsed)
		}
	})
}

func TestNewHTTPClientBlocksRedirectsByDefault(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/other", http.StatusFound)
	}))
	defer srv.Close()
	c := NewHTTPClient(HTTPClientConfig{Timeout: time.Second})
	if _, err := c.Get(srv.URL); err == nil {
		t.Fatal("expected default NewHTTPClient to block redirects")
	}
}

func TestSharedRetryBudgetAndWindowBreaker(t *testing.T) {
	b1 := SharedRetryBudget("github-test-shared", 0.1, 10)
	b2 := SharedRetryBudget("github-test-shared", 0.1, 10)
	if b1 != b2 {
		t.Fatal("expected SharedRetryBudget to return same instance for same provider")
	}
	cfg := DefaultResilienceConfig()
	cfg.BreakerWindow = time.Second
	cfg.BreakerMinSamples = 4
	cfg.BreakerFailureRate = 0.5
	cb := NewCircuitBreaker(cfg)
	cb.RecordSuccess()
	cb.RecordSuccess()
	cb.RecordFailure()
	if cb.State() != CircuitStateClosed {
		t.Fatalf("expected closed before min samples, got %v", cb.State())
	}
	cb.RecordFailure()
	if cb.State() != CircuitStateOpen {
		t.Fatalf("expected open when 2/4 = 0.5 failure rate in window, got %v", cb.State())
	}
}

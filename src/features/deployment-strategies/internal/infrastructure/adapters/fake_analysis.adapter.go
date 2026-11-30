/*
ALGORITHM & ARCHITECTURE BLUEPRINT: FAKE ANALYSIS ADAPTER (V.3 role 11, I-111 Port Conformance)

 1. Purpose:
    - Maintained fake implementation of ports.AnalysisPort passing full port conformance suite.
    - Supports fixture metric injection and downstream fault injection (429, unavailable, rejected).
 2. Invariants:
    - Used in unit tests and dev sandbox only; zero inline comments below header.
*/

package adapters

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"internal-developer-platform/src/shared/errors"
)

type FakeAnalysisAdapter struct {
	mu       sync.RWMutex
	samples  map[string][]float64
	forceErr error
}

func NewFakeAnalysisAdapter() *FakeAnalysisAdapter {
	return &FakeAnalysisAdapter{
		samples: make(map[string][]float64),
	}
}

func (f *FakeAnalysisAdapter) SetMetricSamples(tenantID, workloadID, metricQuery string, vals []float64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	key := fmt.Sprintf("%s:%s:%s", tenantID, workloadID, metricQuery)
	copied := make([]float64, len(vals))
	copy(copied, vals)
	f.samples[key] = copied
}

func (f *FakeAnalysisAdapter) SetForcedError(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.forceErr = err
}

func (f *FakeAnalysisAdapter) QueryMetricSamples(ctx context.Context, tenantID, workloadID, metricQuery string, _ time.Duration) ([]float64, error) {
	if err := ctx.Err(); err != nil {
		return nil, errors.NewDeadlineExceededError(err.Error())
	}
	if strings.TrimSpace(metricQuery) == "" {
		return nil, errors.NewValidationError("metric query must not be empty")
	}
	f.mu.RLock()
	defer f.mu.RUnlock()
	if f.forceErr != nil {
		return nil, f.forceErr
	}
	key := fmt.Sprintf("%s:%s:%s", tenantID, workloadID, metricQuery)
	if vals, ok := f.samples[key]; ok {
		copied := make([]float64, len(vals))
		copy(copied, vals)
		return copied, nil
	}
	if strings.Contains(metricQuery, "canary") && strings.Contains(metricQuery, "istio_requests_total") {
		return []float64{0.0}, nil
	}
	return []float64{0.1, 0.12, 0.11}, nil
}

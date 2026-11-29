/*
ALGORITHM & ARCHITECTURE BLUEPRINT: FAKE ORCHESTRATOR ADAPTER (V.3 role 11, I-111 Port Conformance)

 1. Purpose:
    - Maintained fake implementation of ports.OrchestratorPort passing full port conformance suite.
    - Models canary pod health, scaling, image promotion, and failure states.
 2. Invariants:
    - Used in unit tests and dev sandbox only; zero inline comments below header.
*/

package adapters

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"internal-developer-platform/src/features/deployment-strategies/internal/contracts"
	"internal-developer-platform/src/shared/errors"
)

type FakeOrchestratorAdapter struct {
	mu            sync.RWMutex
	healthReports map[string]contracts.PodHealthReport
	replicas      map[string]int
	stableImages  map[string]string
	forceErr      error
}

func NewFakeOrchestratorAdapter() *FakeOrchestratorAdapter {
	return &FakeOrchestratorAdapter{
		healthReports: make(map[string]contracts.PodHealthReport),
		replicas:      make(map[string]int),
		stableImages:  make(map[string]string),
	}
}

func (f *FakeOrchestratorAdapter) SetCanaryHealth(tenantID, workloadID string, report contracts.PodHealthReport) {
	f.mu.Lock()
	defer f.mu.Unlock()
	key := fmt.Sprintf("%s:%s", tenantID, workloadID)
	f.healthReports[key] = report
}

func (f *FakeOrchestratorAdapter) SetForcedError(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.forceErr = err
}

func (f *FakeOrchestratorAdapter) GetCanaryHealth(ctx context.Context, tenantID, workloadID string) (contracts.PodHealthReport, error) {
	if err := ctx.Err(); err != nil {
		return contracts.PodHealthReport{}, errors.NewDeadlineExceededError(err.Error())
	}
	f.mu.RLock()
	defer f.mu.RUnlock()
	if f.forceErr != nil {
		return contracts.PodHealthReport{}, f.forceErr
	}
	key := fmt.Sprintf("%s:%s", tenantID, workloadID)
	if rep, ok := f.healthReports[key]; ok {
		return rep, nil
	}
	return contracts.PodHealthReport{
		ReplicasDesired: 1,
		ReplicasReady:   1,
		SidecarInjected: true,
		SidecarHealthy:  true,
	}, nil
}

func (f *FakeOrchestratorAdapter) ScaleCanaryReplicas(ctx context.Context, tenantID, workloadID string, replicas int) error {
	if err := ctx.Err(); err != nil {
		return errors.NewDeadlineExceededError(err.Error())
	}
	if replicas < 0 {
		return errors.NewValidationError("replicas cannot be negative")
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.forceErr != nil {
		return f.forceErr
	}
	key := fmt.Sprintf("%s:%s", tenantID, workloadID)
	f.replicas[key] = replicas
	return nil
}

func (f *FakeOrchestratorAdapter) PromoteStableRevision(ctx context.Context, tenantID, workloadID, targetImage string) error {
	if err := ctx.Err(); err != nil {
		return errors.NewDeadlineExceededError(err.Error())
	}
	if strings.TrimSpace(targetImage) == "" {
		return errors.NewValidationError("targetImage must not be empty")
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.forceErr != nil {
		return f.forceErr
	}
	key := fmt.Sprintf("%s:%s", tenantID, workloadID)
	f.stableImages[key] = targetImage
	return nil
}

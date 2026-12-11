/*
ALGORITHM & ARCHITECTURE BLUEPRINT: TEMPORAL PRIORITY-CLASS WORKER MANAGER (H-77, O-33, O-98)

 1. Role:
    - Implements kernel.Lifecycle to manage Temporal workers across critical, normal,
    and background priority task queues and register workflows and M-04 wrapped step activities.
 2. Invariants:
    - Zero feature imports; zero raw goroutines (OB-50); every function <= 30 non-blank lines.
    - Zero inline comments below this header.
*/
package orchestration

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"

	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"
	"go.temporal.io/sdk/workflow"

	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/middleware"
	kernelorch "internal-developer-platform/src/shared/kernel/orchestration"
)

type WorkerManager struct {
	mu        sync.RWMutex
	cfg       config.TemporalConfig
	client    client.Client
	stepChain *middleware.StepChain
	processes map[string]kernelorch.ProcessBinding
	steps     map[string]kernelorch.StepBinding
	workers   []worker.Worker
	ready     atomic.Bool
}

func NewWorkerManager(cfg config.TemporalConfig, c client.Client, stepChain *middleware.StepChain) *WorkerManager {
	return &WorkerManager{
		cfg:       normalizeTemporalCfg(cfg),
		client:    c,
		stepChain: stepChain,
		processes: make(map[string]kernelorch.ProcessBinding),
		steps:     make(map[string]kernelorch.StepBinding),
	}
}

func normalizeTemporalCfg(cfg config.TemporalConfig) config.TemporalConfig {
	if cfg.Namespace == "" {
		cfg.Namespace = "default"
	}
	if cfg.DefaultTaskQueue == "" {
		cfg.DefaultTaskQueue = "idp-orchestration-normal"
	}
	if cfg.CriticalTaskQueue == "" {
		cfg.CriticalTaskQueue = "idp-orchestration-critical"
	}
	if cfg.BackgroundTaskQueue == "" {
		cfg.BackgroundTaskQueue = "idp-orchestration-background"
	}
	if cfg.ProcessDeadlineSecs <= 0 {
		cfg.ProcessDeadlineSecs = 600
	}
	if cfg.StepDeadlineSecs <= 0 {
		cfg.StepDeadlineSecs = 60
	}
	if cfg.MaxAttempts <= 0 {
		cfg.MaxAttempts = 3
	}
	return cfg
}

func (m *WorkerManager) Name() string {
	return "temporal-orchestration-workers"
}

func (m *WorkerManager) Connected() bool {
	return m.client != nil
}

func (m *WorkerManager) Ready() bool {
	return m.ready.Load()
}

func (m *WorkerManager) RegisterProcess(binding kernelorch.ProcessBinding) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if binding.WorkflowName != "" {
		m.processes[binding.WorkflowName] = binding
	}
	if binding.ProcessID != "" && binding.ProcessID != binding.WorkflowName {
		m.processes[binding.ProcessID] = binding
	}
}

func (m *WorkerManager) RegisterStep(binding kernelorch.StepBinding) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if binding.Contract != "" && binding.Handler != nil {
		m.steps[binding.Contract] = binding
		if m.stepChain != nil {
			m.stepChain.RegisterContracts(binding.Contract)
		}
	}
}

func (m *WorkerManager) QueueForPriority(priority kernelorch.PriorityClass) string {
	switch priority {
	case kernelorch.PriorityCritical:
		return m.cfg.CriticalTaskQueue
	case kernelorch.PriorityBackground:
		return m.cfg.BackgroundTaskQueue
	default:
		return m.cfg.DefaultTaskQueue
	}
}

func (m *WorkerManager) Start(_ context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.client == nil {
		if m.cfg.HostPort != "" {
			return fmt.Errorf("temporal worker client is nil for configured host %s", m.cfg.HostPort)
		}
		m.ready.Store(true)
		return nil
	}
	queues := []struct {
		name        string
		concurrency int
	}{
		{m.cfg.CriticalTaskQueue, 32},
		{m.cfg.DefaultTaskQueue, 16},
		{m.cfg.BackgroundTaskQueue, 8},
	}
	return m.startQueueWorkers(queues)
}

func (m *WorkerManager) startQueueWorkers(queues []struct {
	name        string
	concurrency int
}) error {
	for _, q := range queues {
		w := worker.New(m.client, q.name, worker.Options{MaxConcurrentActivityExecutionSize: q.concurrency})
		m.registerOnTarget(w)
		if err := w.Start(); err != nil {
			m.stopAllLocked()
			return fmt.Errorf("start temporal worker on %s: %w", q.name, err)
		}
		m.workers = append(m.workers, w)
	}
	m.ready.Store(true)
	return nil
}

func (m *WorkerManager) Stop(_ context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.stopAllLocked()
	m.ready.Store(false)
	return nil
}

func (m *WorkerManager) stopAllLocked() {
	for _, w := range m.workers {
		w.Stop()
	}
	m.workers = nil
}

type registrar interface {
	RegisterWorkflowWithOptions(w any, options workflow.RegisterOptions)
	RegisterActivityWithOptions(a any, options activity.RegisterOptions)
}

func (m *WorkerManager) registerOnTarget(target registrar) {
	seenWF := make(map[string]bool)
	for _, p := range m.processes {
		if p.WorkflowFn == nil || seenWF[p.WorkflowName] {
			continue
		}
		seenWF[p.WorkflowName] = true
		target.RegisterWorkflowWithOptions(p.WorkflowFn, workflow.RegisterOptions{Name: p.WorkflowName})
	}
	for contract, s := range m.steps {
		wrapped := m.wrapStepActivity(s.Handler)
		target.RegisterActivityWithOptions(wrapped, activity.RegisterOptions{Name: contract})
	}
}

func (m *WorkerManager) wrapStepActivity(fn kernelorch.StepHandlerFunc) kernelorch.StepHandlerFunc {
	if m.stepChain == nil {
		return fn
	}
	return func(ctx context.Context, task kernelorch.StepTask) (kernelorch.StepOutcome, error) {
		return m.stepChain.Execute(ctx, task, fn)
	}
}

func (m *WorkerManager) lookupProcess(processID string) (kernelorch.ProcessBinding, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	b, ok := m.processes[processID]
	return b, ok
}

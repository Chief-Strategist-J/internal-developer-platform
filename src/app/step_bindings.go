/*
ALGORITHM & ARCHITECTURE BLUEPRINT: COMPOSITION ROOT STEP BINDINGS (H-102)

 1. Role:
    - Maps published step contracts (<provider>.<step>@v<n>) to local feature step
    handlers or remote package step adapters, registering them onto Temporal workers.
 2. Invariants:
    - Composition root only (L-03); zero business logic; every function <= 30 non-blank lines.
    - Zero inline comments below this header.
*/
package app

import (
	"sync"

	infraorch "internal-developer-platform/src/infra/orchestration"
	"internal-developer-platform/src/shared/kernel"
	"internal-developer-platform/src/shared/kernel/orchestration"
)

type StepBindingMode string

const (
	StepModeLocal  StepBindingMode = "local"
	StepModeRemote StepBindingMode = "remote"
)

type StepBindingEntry struct {
	Contract      string
	Mode          StepBindingMode
	RemotePackage string
	Handler       orchestration.StepHandlerFunc
}

type StepBindingRegistry struct {
	mu        sync.RWMutex
	steps     map[string]StepBindingEntry
	processes map[string]orchestration.ProcessBinding
}

func NewStepBindingRegistry() *StepBindingRegistry {
	return &StepBindingRegistry{
		steps:     make(map[string]StepBindingEntry),
		processes: make(map[string]orchestration.ProcessBinding),
	}
}

func BuildStepBindingRegistry(modules ...kernel.Module) *StepBindingRegistry {
	reg := NewStepBindingRegistry()
	for _, mod := range modules {
		if orchMod, ok := mod.(orchestration.OrchestrationModule); ok {
			reg.RegisterModule(orchMod)
		}
	}
	return reg
}

func (r *StepBindingRegistry) RegisterModule(mod orchestration.OrchestrationModule) {
	if mod == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, sb := range mod.Steps() {
		if sb.Contract != "" && sb.Handler != nil {
			r.steps[sb.Contract] = StepBindingEntry{Contract: sb.Contract, Mode: StepModeLocal, Handler: sb.Handler}
		}
	}
	for _, pb := range mod.Processes() {
		if pb.ProcessID != "" {
			r.processes[pb.ProcessID] = pb
		}
	}
}

func (r *StepBindingRegistry) RegisterRemoteStep(contract, remotePkg string, handler orchestration.StepHandlerFunc) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.steps[contract] = StepBindingEntry{
		Contract:      contract,
		Mode:          StepModeRemote,
		RemotePackage: remotePkg,
		Handler:       handler,
	}
}

func (r *StepBindingRegistry) Resolve(contract string) (StepBindingEntry, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	entry, ok := r.steps[contract]
	return entry, ok
}

func (r *StepBindingRegistry) BindToWorkerManager(wm *infraorch.WorkerManager) {
	if wm == nil {
		return
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, pb := range r.processes {
		wm.RegisterProcess(pb)
	}
	for _, sb := range r.steps {
		wm.RegisterStep(orchestration.StepBinding{Contract: sb.Contract, Handler: sb.Handler})
	}
}

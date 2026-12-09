/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INFRASTRUCTURE AS CODE FAKE ENGINE ADAPTER (V.3 role 11, Invariant A)

1. Purpose:
   - Deterministic EnginePort double that fabricates a compliant normalized plan, applies and verifies without any cloud call.
     It is FAKE ONLY: it never creates real infrastructure and is selected only outside production or when the runner kill switch is set.
2. Invariants:
   - Hooks (PlanHook, ApplyHook, VerifyHook, DriftHook) let tests inject violations and failures; the default path is policy-clean.
   - Applied idempotency keys are remembered so a replayed key never repeats an effect.
   - Zero inline comments below this header.
*/

package adapters

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"sync"

	"internal-developer-platform/src/features/infrastructure-as-code/internal/contracts"
)

type EngineProfile struct {
	Types    map[string]string
	Regions  map[string]string
	KeyLabel string
}

type FakeEngineAdapter struct {
	profile    EngineProfile
	mu         sync.Mutex
	applied    map[string]bool
	ApplyCalls int
	PlanCalls  int
	PlanHook   func(req contracts.PlanRequest, doc *contracts.PlanDoc)
	ApplyHook  func(run contracts.Run) (contracts.ApplyResult, error)
	VerifyHook func(run contracts.Run) (bool, error)
	DriftHook  func(stackKey string) (contracts.DriftScan, error)
	PlanErr    error
}

func NewFakeEngineAdapter(profile EngineProfile) *FakeEngineAdapter {
	return &FakeEngineAdapter{profile: profile, applied: map[string]bool{}}
}

func planAction(op string) string {
	switch op {
	case contracts.OpDestroy:
		return contracts.ActionDelete
	case contracts.OpUpdate:
		return contracts.ActionUpdate
	case contracts.OpImport:
		return contracts.ActionNoop
	}
	return contracts.ActionCreate
}

func (f *FakeEngineAdapter) buildDoc(req contracts.PlanRequest) contracts.PlanDoc {
	run := req.Run
	scope := "acct-" + run.TenantID + "-" + run.Env
	tags := map[string]string{"env": run.Env, "tenant": run.TenantID, "request-id": run.PublicID, "owner": run.RequesterID, "cost-center": run.TenantID}
	res := contracts.PlannedResource{
		Address: run.Module + ".main", Type: f.profile.Types[run.Module], Actions: []string{planAction(run.Operation)},
		Tags: tags, Region: f.profile.Regions[run.Cloud], Scope: scope, KeyLabel: f.profile.KeyLabel, Deletion: true,
	}
	return contracts.PlanDoc{Scope: scope, Resources: []contracts.PlannedResource{res}}
}

func (f *FakeEngineAdapter) Plan(_ context.Context, req contracts.PlanRequest) (contracts.PlanResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.PlanCalls++
	if f.PlanErr != nil {
		return contracts.PlanResult{}, f.PlanErr
	}
	doc := f.buildDoc(req)
	if f.PlanHook != nil {
		f.PlanHook(req, &doc)
	}
	sum := sha256.Sum256([]byte(req.Key + req.Run.PublicID + strconv.Itoa(len(doc.Resources))))
	return contracts.PlanResult{Summary: contracts.PlanSummary{Hash: hex.EncodeToString(sum[:]), Doc: doc}}, nil
}

func (f *FakeEngineAdapter) Apply(_ context.Context, run contracts.Run, _ contracts.RunnerIdentity, key string) (contracts.ApplyResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.applied[key] {
		return contracts.ApplyResult{Applied: true}, nil
	}
	f.ApplyCalls++
	if f.ApplyHook != nil {
		return f.ApplyHook(run)
	}
	f.applied[key] = true
	return contracts.ApplyResult{Applied: true}, nil
}

func (f *FakeEngineAdapter) Verify(_ context.Context, run contracts.Run, _ contracts.RunnerIdentity, _ string) (bool, error) {
	if f.VerifyHook != nil {
		return f.VerifyHook(run)
	}
	return true, nil
}

func (f *FakeEngineAdapter) Drift(_ context.Context, _, stackKey string, _ contracts.RunnerIdentity) (contracts.DriftScan, error) {
	if f.DriftHook != nil {
		return f.DriftHook(stackKey)
	}
	return contracts.DriftScan{}, nil
}

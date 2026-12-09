/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INFRASTRUCTURE AS CODE PIPELINE WORKFLOW (V.3 role 09, Invariant E)

1. Purpose:
   - Pure step definitions of validate, generate, plan, policy, cost gate, approve, apply and verify,
     which status each step resumes from after a restart, and the deterministic idempotency keys for every outbound mutation.
2. Invariants:
   - Steps are data; the service executes them and persists state after each step (durable resume, never in-memory progress).
   - Idempotency keys follow the integrations.yml templates exactly, so a retried call can never repeat an effect.
   - Zero IO, zero clock reads, zero inline comments below this header.
*/

package workflows

import (
	"strconv"
	"strings"

	"internal-developer-platform/src/features/infrastructure-as-code/internal/contracts"
)

const (
	StepGenerate = "generate"
	StepPlan     = "plan"
	StepApply    = "apply"
	StepVerify   = "verify"
	StepStart    = "start"
	StepWait     = "wait"

	keyCommit = "iac-commit:{tenant}:{run}"
	keyPlan   = "iac-plan:{tenant}:{run}:{attempt}"
	keyApply  = "iac-apply:{tenant}:{run}:{plan_hash}"
	keyVerify = "iac-verify:{tenant}:{run}:{plan_hash}"
	keyState  = "iac-state-restore:{tenant}:{run}:{plan_hash}"
	keyDrift  = "iac-drift:{tenant}:{stack}:{window}"
)

func StepFor(status string) string {
	switch status {
	case contracts.StatusRequested:
		return StepStart
	case contracts.StatusGenerating:
		return StepGenerate
	case contracts.StatusPlanning:
		return StepPlan
	case contracts.StatusApproved:
		return StepApply
	case contracts.StatusApplying:
		return StepApply
	case contracts.StatusVerifying:
		return StepVerify
	}
	return StepWait
}

func Resumable(status string) bool {
	return StepFor(status) != StepWait
}

func render(template string, pairs ...string) string {
	return strings.NewReplacer(pairs...).Replace(template)
}

func CommitKey(run contracts.Run) string {
	return render(keyCommit, "{tenant}", run.TenantID, "{run}", run.PublicID)
}

func PlanKey(run contracts.Run, attempt int) string {
	return render(keyPlan, "{tenant}", run.TenantID, "{run}", run.PublicID, "{attempt}", strconv.Itoa(attempt))
}

func ApplyKey(run contracts.Run) string {
	return render(keyApply, "{tenant}", run.TenantID, "{run}", run.PublicID, "{plan_hash}", run.PlanHash)
}

func VerifyKey(run contracts.Run) string {
	return render(keyVerify, "{tenant}", run.TenantID, "{run}", run.PublicID, "{plan_hash}", run.PlanHash)
}

func StateRestoreKey(run contracts.Run) string {
	return render(keyState, "{tenant}", run.TenantID, "{run}", run.PublicID, "{plan_hash}", run.PlanHash)
}

func DriftKey(tenant, stack string, window int64) string {
	return render(keyDrift, "{tenant}", tenant, "{stack}", stack, "{window}", strconv.FormatInt(window, 10))
}

/*
ALGORITHM & ARCHITECTURE BLUEPRINT: M-04 STEP TASK MIDDLEWARE CHAIN (H-62, H-63, H-81)

 1. Role:
    - Enforces the 9-stage M-04 step task ingress chain in strict order:
    Recover -> Trace -> Deadline -> WorkloadAuth -> ContractVersion ->
    FencingToken -> TenantAndPrincipal -> StepIdempotency -> AccessAudit.
 2. Invariants:
    - Zero src/app/, src/features/, or Temporal SDK imports.
    - Every function <= 30 non-blank lines, <= 5 parameters; zero inline comments below header.
*/
package middleware

import (
	"context"
	"fmt"
	"runtime/debug"
	"slices"
	"strings"
	"time"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/kernel/orchestration"
)

type StepResultStore interface {
	FindStepResult(ctx context.Context, tenantID, stepKey string) (*orchestration.StepOutcome, error)
}

type FencingTokenValidator interface {
	ValidateToken(key string, token int64) bool
}

type FencingTokenIssuer interface {
	AcquireLease(key, owner string, ttl time.Duration) (int64, bool)
	ReleaseLease(key, owner string)
}

type StepAuditRecord struct {
	WorkloadActor string
	OnBehalfOf    string
	TenantID      string
	StepContract  string
	StepKey       string
	Class         orchestration.FailureClass
	Succeeded     bool
	TraceID       string
}

type StepAuditSink func(ctx context.Context, rec StepAuditRecord)

type StepChain struct {
	allowedActors   []string
	activeContracts map[string]bool
	fencing         FencingTokenValidator
	results         StepResultStore
	auditSink       StepAuditSink
	leaseTTL        time.Duration
	nowFn           func() time.Time
	stageOrder      []string
}

var canonicalM04Stages = []string{
	"Recover",
	"Trace",
	"Deadline",
	"WorkloadAuth",
	"ContractVersion",
	"FencingToken",
	"TenantAndPrincipal",
	"StepIdempotency",
	"AccessAudit",
}

func OrderedStepStageNames() []string {
	return append([]string(nil), canonicalM04Stages...)
}

func NewStepChain(fencing FencingTokenValidator, results StepResultStore) *StepChain {
	return &StepChain{
		allowedActors:   []string{"workload:idp-orchestration-engine", "engine"},
		activeContracts: make(map[string]bool),
		fencing:         fencing,
		results:         results,
		nowFn:           func() time.Time { return time.Now().UTC() },
		stageOrder:      OrderedStepStageNames(),
	}
}

func (c *StepChain) RegisterContracts(contracts ...string) *StepChain {
	for _, contract := range contracts {
		if trimmed := strings.TrimSpace(contract); trimmed != "" {
			c.activeContracts[trimmed] = true
		}
	}
	return c
}

func (c *StepChain) WithAuditSink(sink StepAuditSink) *StepChain {
	c.auditSink = sink
	return c
}

func (c *StepChain) WithLeaseTTL(ttl time.Duration) *StepChain {
	c.leaseTTL = ttl
	return c
}

func (c *StepChain) WithClock(nowFn func() time.Time) *StepChain {
	if nowFn != nil {
		c.nowFn = nowFn
	}
	return c
}

func (c *StepChain) VerifyOrder() error {
	if !slices.Equal(c.stageOrder, canonicalM04Stages) {
		return fmt.Errorf("m-04 stage order mismatch: got %v want %v", c.stageOrder, canonicalM04Stages)
	}
	return nil
}

type stepClaimContextKey struct{}
type stepChainActiveKey struct{}

func WithStepClaim(ctx context.Context, claim orchestration.OnBehalfOfClaim) context.Context {
	return context.WithValue(ctx, stepClaimContextKey{}, claim)
}

func StepClaimFromContext(ctx context.Context) (orchestration.OnBehalfOfClaim, bool) {
	claim, ok := ctx.Value(stepClaimContextKey{}).(orchestration.OnBehalfOfClaim)
	return claim, ok
}

func (c *StepChain) Execute(ctx context.Context, task orchestration.StepTask, next orchestration.StepHandlerFunc) (out orchestration.StepOutcome, err error) {
	if active, _ := ctx.Value(stepChainActiveKey{}).(bool); active && next != nil {
		return next(ctx, task)
	}
	defer func() {
		if rec := recover(); rec != nil {
			observability.GetLogger().Error(ctx, "panic recovered in m-04 step chain",
				observability.String("panic", fmt.Sprint(rec)),
				observability.String("stack", string(debug.Stack())),
			)
			out = orchestration.StepOutcome{Succeeded: false, Class: orchestration.ClassInvalid, Reason: "panic in step handler"}
			err = nil
			c.recordAudit(ctx, task, out)
		}
	}()
	return c.traceAndDispatch(context.WithValue(ctx, stepChainActiveKey{}, true), task, next)
}

func (c *StepChain) traceAndDispatch(ctx context.Context, task orchestration.StepTask, next orchestration.StepHandlerFunc) (orchestration.StepOutcome, error) {
	return instrument.SpanResult(ctx, "middleware.step_chain."+task.StepID, func(spanCtx context.Context) (orchestration.StepOutcome, error) {
		spanCtx = observability.WithTenantID(spanCtx, task.TenantID)
		instrument.SetAttrs(spanCtx,
			attribute.String("orchestration.step_id", task.StepID),
			attribute.String("orchestration.step_contract", task.StepContract),
			attribute.String("orchestration.step_key", task.IdempotencyKey),
			attribute.String("tenant.id", task.TenantID),
		)
		out, callErr := c.enforceGuardsAndInvoke(spanCtx, task, next)
		c.recordAudit(spanCtx, task, out)
		return out, callErr
	})
}

func (c *StepChain) enforceGuardsAndInvoke(ctx context.Context, task orchestration.StepTask, next orchestration.StepHandlerFunc) (orchestration.StepOutcome, error) {
	release, failed, denied := c.issueToken(&task)
	defer release()
	if denied {
		return failed, nil
	}
	if failed, ok := c.checkPreconditions(task); ok {
		return failed, nil
	}
	cached, found, lookupErr := c.lookupIdempotentResult(ctx, task)
	if lookupErr != nil {
		return orchestration.StepOutcome{Succeeded: false, Class: orchestration.ClassTransient, Reason: "step result store unavailable"}, nil
	}
	if found {
		return cached, nil
	}
	if next == nil {
		return orchestration.StepOutcome{Succeeded: false, Class: orchestration.ClassInvalid, Reason: "step handler not bound"}, nil
	}
	stepCtx := WithStepClaim(ctx, task.OnBehalfOf)
	if !task.Deadline.IsZero() {
		var cancel context.CancelFunc
		stepCtx, cancel = context.WithDeadline(stepCtx, task.Deadline)
		defer cancel()
	}
	return next(stepCtx, task)
}

func (c *StepChain) issueToken(task *orchestration.StepTask) (func(), orchestration.StepOutcome, bool) {
	issuer, ok := c.fencing.(FencingTokenIssuer)
	if !ok || c.leaseTTL <= 0 || task.FencingToken > 0 || task.IdempotencyKey == "" {
		return func() {}, orchestration.StepOutcome{}, false
	}
	owner := task.InstanceID
	if owner == "" {
		owner = task.IdempotencyKey
	}
	token, acquired := issuer.AcquireLease(task.IdempotencyKey, owner, c.leaseTTL)
	if !acquired {
		return func() {}, orchestration.StepOutcome{Succeeded: false, Class: orchestration.ClassLost, Reason: "step lease held by another owner"}, true
	}
	task.FencingToken = token
	return func() { issuer.ReleaseLease(task.IdempotencyKey, owner) }, orchestration.StepOutcome{}, false
}

func (c *StepChain) checkPreconditions(task orchestration.StepTask) (orchestration.StepOutcome, bool) {
	if !task.Deadline.IsZero() && c.nowFn().After(task.Deadline) {
		return orchestration.StepOutcome{Succeeded: false, Class: orchestration.ClassDeadline, Reason: "task deadline exceeded"}, true
	}
	if !c.isAllowedActor(task.OnBehalfOf.Actor) {
		return orchestration.StepOutcome{Succeeded: false, Class: orchestration.ClassCredential, Reason: "unauthorized engine workload identity"}, true
	}
	if len(c.activeContracts) > 0 && !c.activeContracts[task.StepContract] {
		return orchestration.StepOutcome{Succeeded: false, Class: orchestration.ClassInvalid, Reason: "unregistered step contract version"}, true
	}
	if c.fencing != nil && task.FencingToken > 0 && !c.fencing.ValidateToken(task.IdempotencyKey, task.FencingToken) {
		return orchestration.StepOutcome{Succeeded: false, Class: orchestration.ClassLost, Reason: "stale fencing token"}, true
	}
	return c.checkTenantAndPrincipal(task)
}

func (c *StepChain) isAllowedActor(actor string) bool {
	if actor == "" {
		return false
	}
	return slices.Contains(c.allowedActors, actor)
}

func (c *StepChain) checkTenantAndPrincipal(task orchestration.StepTask) (orchestration.StepOutcome, bool) {
	if strings.TrimSpace(task.TenantID) == "" || task.OnBehalfOf.TenantID != task.TenantID {
		return orchestration.StepOutcome{Succeeded: false, Class: orchestration.ClassInvalid, Reason: "tenant mismatch on step task"}, true
	}
	if strings.TrimSpace(task.OnBehalfOf.Subject) == "" {
		return orchestration.StepOutcome{Succeeded: false, Class: orchestration.ClassCredential, Reason: "missing on-behalf-of principal subject"}, true
	}
	if !task.OnBehalfOf.ExpiresAt.IsZero() && c.nowFn().After(task.OnBehalfOf.ExpiresAt) {
		return orchestration.StepOutcome{Succeeded: false, Class: orchestration.ClassCredential, Reason: "expired on-behalf-of claim"}, true
	}
	if task.OnBehalfOf.StepKey != "" && task.OnBehalfOf.StepKey != task.IdempotencyKey {
		return orchestration.StepOutcome{Succeeded: false, Class: orchestration.ClassInvalid, Reason: "on-behalf-of claim step_key mismatch"}, true
	}
	return orchestration.StepOutcome{}, false
}

func (c *StepChain) lookupIdempotentResult(ctx context.Context, task orchestration.StepTask) (orchestration.StepOutcome, bool, error) {
	if c.results == nil || task.IdempotencyKey == "" {
		return orchestration.StepOutcome{}, false, nil
	}
	stored, err := c.results.FindStepResult(ctx, task.TenantID, task.IdempotencyKey)
	if err != nil {
		return orchestration.StepOutcome{}, false, err
	}
	if stored == nil {
		return orchestration.StepOutcome{}, false, nil
	}
	instrument.AddEvent(ctx, "step_chain.idempotent_replay", attribute.String("step_key", task.IdempotencyKey))
	return *stored, true, nil
}

func (c *StepChain) recordAudit(ctx context.Context, task orchestration.StepTask, out orchestration.StepOutcome) {
	rec := StepAuditRecord{
		WorkloadActor: task.OnBehalfOf.Actor,
		OnBehalfOf:    task.OnBehalfOf.Subject,
		TenantID:      task.TenantID,
		StepContract:  task.StepContract,
		StepKey:       task.IdempotencyKey,
		Class:         out.Class,
		Succeeded:     out.Succeeded,
		TraceID:       instrument.TraceID(ctx),
	}
	instrument.AddEvent(ctx, "step_chain.access_audit",
		attribute.String("actor", rec.WorkloadActor),
		attribute.String("on_behalf_of", rec.OnBehalfOf),
		attribute.Bool("succeeded", rec.Succeeded),
	)
	if c.auditSink != nil {
		c.auditSink(ctx, rec)
	}
}

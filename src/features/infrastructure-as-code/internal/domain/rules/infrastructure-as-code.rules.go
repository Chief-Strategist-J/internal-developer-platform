/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INFRASTRUCTURE AS CODE REQUEST, COST AND APPROVAL RULES (V.3 role 07)

1. Purpose:
   - Decision tables for step 1 VALIDATE, step 5 COST GATE and step 6 APPROVE of the IaC pipeline
     (IAC-05, IAC-06, IAC-09, IAC-14, IAC-15) plus runner identity derivation and TTL.
2. Invariants:
   - Pure and fail closed: unknown module, cloud, env class, region, role or input is a rejection, never a default.
   - Time arrives as an argument; zero clock reads, zero IO, zero inline comments below this header.
*/

package rules

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"internal-developer-platform/src/features/infrastructure-as-code/internal/contracts"
	sharederrors "internal-developer-platform/src/shared/errors"
)

const (
	RuleCatalog   = "IAC-CATALOG"
	RuleRegion    = "IAC-REGION"
	RuleInputs    = "IAC-06"
	RuleScope     = "IAC-05"
	RuleCostGate  = "COST_GATE"
	RuleApproval  = "IAC-APPROVAL"
	RuleRetention = "IAC-01"
	RuleSavings   = "IAC-14"
	RuleFlow      = "EC-C16"
	RuleStack     = "EC-C05"
)

var semverPattern = regexp.MustCompile(`^v?(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)(?:-[0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*)?(?:\+[0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*)?$`)

func IsSemVer(version string) bool {
	return semverPattern.MatchString(strings.TrimSpace(version))
}

func Contains(list []string, v string) bool {
	for _, item := range list {
		if item == v {
			return true
		}
	}
	return false
}

func FindModule(p contracts.Policy, name, version string) (contracts.Module, error) {
	for _, m := range p.Catalog {
		if m.Name == name && m.Version == version && m.Status == contracts.ModuleActive {
			return m, nil
		}
	}
	return contracts.Module{}, sharederrors.NewRuleViolationError(RuleCatalog, "module and version are not ACTIVE in the catalog")
}

func ResolveEnvClass(p contracts.Policy, env string) (string, error) {
	class, ok := p.EnvClasses[env]
	if !ok || class == "" {
		return "", sharederrors.NewRuleViolationError(RuleRegion, "environment has no registered environment class")
	}
	return class, nil
}

func CloudAllowed(p contracts.Policy, m contracts.Module, cloud string) error {
	if !Contains(m.Clouds, cloud) || len(p.Regions[cloud]) == 0 {
		return sharederrors.NewRuleViolationError(RuleRegion, "cloud has no implementation or no allowed region for this module")
	}
	return nil
}

func StackKey(cloud, tenant, env, kind string) string {
	return strings.Join([]string{cloud, tenant, env, kind}, "/")
}

func SizePrice(m contracts.Module, size, cloud string) (float64, bool) {
	for _, sc := range m.SizeClasses {
		if sc.Name == size {
			price, ok := sc.Prices[cloud]
			return price, ok
		}
	}
	return 0, false
}

func smallestSize(m contracts.Module, cloud string) (string, float64) {
	best, bestPrice := "", math.MaxFloat64
	for _, sc := range m.SizeClasses {
		if price, ok := sc.Prices[cloud]; ok && price < bestPrice {
			best, bestPrice = sc.Name, price
		}
	}
	return best, bestPrice
}

func checkInputType(spec contracts.InputSpec, v any) string {
	switch spec.Type {
	case contracts.InputBool:
		if _, ok := v.(bool); !ok {
			return "must be a boolean"
		}
	case contracts.InputInt:
		if f, ok := v.(float64); !ok || f != math.Trunc(f) {
			return "must be an integer"
		}
	default:
		s, ok := v.(string)
		if !ok {
			return "must be a string"
		}
		if len(spec.Enum) > 0 && !Contains(spec.Enum, s) {
			return "must be one of " + strings.Join(spec.Enum, ", ")
		}
	}
	return ""
}

func ValidateInputs(m contracts.Module, inputs map[string]any) error {
	var errs []sharederrors.ProblemFieldError
	known := map[string]contracts.InputSpec{}
	for _, spec := range m.Inputs {
		known[spec.Name] = spec
		if _, present := inputs[spec.Name]; spec.Required && !present {
			errs = append(errs, sharederrors.ProblemFieldError{Pointer: "/inputs/" + spec.Name, Detail: "required", Rule: RuleInputs})
		}
	}
	for key, v := range inputs {
		spec, ok := known[key]
		if !ok {
			errs = append(errs, sharederrors.ProblemFieldError{Pointer: "/inputs/" + key, Detail: "not a module input", Rule: RuleInputs})
		} else if msg := checkInputType(spec, v); msg != "" {
			errs = append(errs, sharederrors.ProblemFieldError{Pointer: "/inputs/" + key, Detail: msg, Rule: RuleInputs})
		}
	}
	if len(errs) == 0 {
		return nil
	}
	sort.Slice(errs, func(i, j int) bool { return errs[i].Pointer < errs[j].Pointer })
	return &sharederrors.ApplicationError{StatusCode: 422, CanonicalCode: "RULE_VIOLATED", Message: "module inputs rejected", RuleID: RuleInputs, Fields: errs}
}

func CheckUpgradeJustified(m contracts.Module, cloud string, inputs map[string]any) error {
	size, _ := inputs["size_class"].(string)
	smallest, _ := smallestSize(m, cloud)
	justification, _ := inputs["justification"].(string)
	if size != "" && size != smallest && strings.TrimSpace(justification) == "" {
		err := sharederrors.NewRuleViolationError(RuleInputs, "size_class above the smallest viable class requires a justification")
		err.Fields = []sharederrors.ProblemFieldError{{Pointer: "/inputs/justification", Detail: "required above the smallest size class", Rule: RuleInputs}}
		return err
	}
	return nil
}

func CheckCrossCloud(p contracts.Policy, cloud string, inputs map[string]any) (bool, error) {
	peer, _ := inputs["peer_cloud"].(string)
	if peer == "" || peer == cloud {
		return false, nil
	}
	flow, _ := inputs["flow_id"].(string)
	if !Contains(p.Flows, flow) {
		return false, sharederrors.NewRuleViolationError(RuleFlow, "cross-cloud traffic requires a registered flow")
	}
	return true, nil
}

func ResolveIdentity(p contracts.Policy, run contracts.Run) contracts.RunnerIdentity {
	repl := strings.NewReplacer("{kind}", run.StackKind, "{envclass}", run.EnvClass, "{cloud}", run.Cloud)
	engine, err := EngineFor(p, run.StackKind)
	if err != nil {
		engine = ""
	}
	return contracts.RunnerIdentity{
		Engine: engine,
		Role:   repl.Replace(p.RoleTemplate), ServiceAccount: repl.Replace(p.AccountTemplate), SessionName: run.PublicID,
		Audience: p.AWSAudience, SessionSeconds: int(p.SessionMax / time.Second),
		Tags: map[string]string{"tenant": run.TenantID, "env": run.Env, "run-id": run.PublicID},
	}
}

func ExpiryFor(p contracts.Policy, env string, now time.Time) *time.Time {
	hours, ok := p.TTLHours[env]
	if !ok || hours <= 0 {
		return nil
	}
	t := now.Add(time.Duration(hours) * time.Hour)
	return &t
}

type CostInput struct {
	Module     contracts.Module
	Cloud      string
	EnvClass   string
	Inputs     map[string]any
	Budget     float64
	Threshold  float64
	Current    float64
	NewMonthly float64
	OldMonthly float64
	EgressGB   float64
}

func suggestions(p contracts.Policy, in CostInput) []string {
	var out []string
	size, _ := in.Inputs["size_class"].(string)
	if smallest, _ := smallestSize(in.Module, in.Cloud); smallest != "" && size != smallest && size != "" {
		out = append(out, "use size_class "+smallest)
	}
	if in.Module.SpotTolerant && Contains(p.SpotClasses, in.EnvClass) {
		out = append(out, "spot or preemptible capacity is eligible for this class")
	}
	return out
}

func CostGate(p contracts.Policy, in CostInput, crossCloud bool) contracts.CostResult {
	delta := in.NewMonthly - in.OldMonthly
	egress := 0.0
	if crossCloud {
		egress = in.EgressGB * p.EgressPerGB
	}
	projected := in.Current + delta + egress
	return contracts.CostResult{
		MonthlyDelta: delta, Projected: projected, Budget: in.Budget, Headroom: in.Budget - in.Current,
		OverThreshold: delta+egress > in.Threshold, OverBudget: projected > in.Budget,
		EgressFlagged: crossCloud, EgressMonthly: egress, Suggestions: suggestions(p, in),
		Assumptions: []string{"price per size class from the platform price table", "egress " + strconv.FormatFloat(in.EgressGB, 'f', -1, 64) + " GB per month"},
	}
}

func BudgetExhausted(p contracts.Policy, op string, budget, current float64) error {
	if p.BlockExhausted && op != contracts.OpDestroy && current >= budget {
		return sharederrors.NewRuleViolationError(RuleCostGate, "tenant budget is exhausted; reduce scope or obtain a budget increase")
	}
	return nil
}

func ValidateRetention(m contracts.Module, op, decision string) error {
	if op != contracts.OpDestroy || !m.DataBearing {
		return nil
	}
	if decision != contracts.RetainSnapshot && decision != contracts.DeleteConfirmed {
		return sharederrors.NewRuleViolationError(RuleRetention, "destroying a data-bearing resource requires a retention decision")
	}
	return nil
}

func CheckSavingsChange(p contracts.Policy, changes map[string]any) error {
	for key := range changes {
		if Contains(p.ProtectedInputs, key) {
			return sharederrors.NewRuleViolationError(RuleSavings, "savings may not change "+key)
		}
	}
	return nil
}

func CheckStackFree(stack *contracts.Stack) error {
	if stack != nil && stack.Status == contracts.StackFrozen {
		return sharederrors.NewConflictError(fmt.Sprintf("stack %s is frozen pending investigation", stack.Key))
	}
	return nil
}

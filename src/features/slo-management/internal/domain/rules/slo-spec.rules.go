/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SLO SPECIFICATION VALIDATION RULES (P0-01)

 1. Role:
    - Validates declarative SLODefinition attributes: DNS service name, target ppm bounds,
      rolling window bounds, PromQL queries, low-volume thresholds, freeze mode, and CRD family.
 2. Invariants:
    - Pure domain rules: zero I/O, <= 30 non-blank lines, <= 5 params, zero inline comments.
*/
package rules

import (
	"regexp"
	"strings"

	"internal-developer-platform/src/features/slo-management/internal/contracts"
)

var dnsLabelPattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

func ValidateSLODefinition(slo contracts.SLODefinition, cfg contracts.SLOPolicyConfig) error {
	if err := cfg.Validate(); err != nil {
		return err
	}
	if err := validateSLOIdentity(slo); err != nil {
		return err
	}
	if err := validateSLOTargetAndQueries(slo); err != nil {
		return err
	}
	return validateSLOGovernanceFields(slo)
}

func validateSLOIdentity(slo contracts.SLODefinition) error {
	if !dnsLabelPattern.MatchString(slo.ServiceName) {
		return contracts.NewDomainError(contracts.DomainErrRuleViolated, "SLO-SPEC-01", "serviceName must be a valid DNS label (1..63 lowercase alphanumeric/hyphen)")
	}
	if strings.TrimSpace(slo.Namespace) == "" || strings.TrimSpace(slo.OwnerGroup) == "" || strings.TrimSpace(slo.Name) == "" {
		return contracts.NewDomainError(contracts.DomainErrRuleViolated, "SLO-SPEC-02", "namespace, ownerGroup, and name are required")
	}
	if slo.SLIKind != contracts.SLIKindAvailability && slo.SLIKind != contracts.SLIKindLatency {
		return contracts.NewDomainError(contracts.DomainErrRuleViolated, "SLO-SPEC-03", "sliKind must be AVAILABILITY or LATENCY")
	}
	return nil
}

func validateSLOTargetAndQueries(slo contracts.SLODefinition) error {
	if slo.TargetPpm <= 0 || slo.TargetPpm >= contracts.PpmScale {
		return contracts.NewDomainError(contracts.DomainErrRuleViolated, "SLO-SPEC-04", "targetPpm must be strictly between 1 and 999999")
	}
	if slo.WindowDays < 1 || slo.WindowDays > 90 {
		return contracts.NewDomainError(contracts.DomainErrRuleViolated, "SLO-SPEC-05", "windowDays must be between 1 and 90")
	}
	if strings.TrimSpace(slo.GoodEventsQuery) == "" || strings.TrimSpace(slo.TotalEventsQuery) == "" {
		return contracts.NewDomainError(contracts.DomainErrRuleViolated, "SLO-SPEC-06", "goodEventsQuery and totalEventsQuery are required")
	}
	if slo.SLIKind == contracts.SLIKindLatency && slo.LatencyThresholdMs <= 0 {
		return contracts.NewDomainError(contracts.DomainErrRuleViolated, "SLO-SPEC-07", "latencyThresholdMs must be positive for LATENCY SLOs")
	}
	return nil
}

func validateSLOGovernanceFields(slo contracts.SLODefinition) error {
	if slo.MinTrafficFloor <= 0 || slo.MinAbsoluteErrorCount <= 0 {
		return contracts.NewDomainError(contracts.DomainErrRuleViolated, "SLO-SPEC-08", "minTrafficFloor and minAbsoluteErrorCount must be positive")
	}
	if slo.FreezeMode != contracts.FreezeModeEnforce && slo.FreezeMode != contracts.FreezeModeAuditOnly {
		return contracts.NewDomainError(contracts.DomainErrRuleViolated, "SLO-SPEC-09", "freezeMode must be ENFORCE or AUDIT_ONLY")
	}
	if slo.CRDFamily != contracts.CRDFamilySloth && slo.CRDFamily != contracts.CRDFamilyPyrra {
		return contracts.NewDomainError(contracts.DomainErrRuleViolated, "SLO-SPEC-10", "crdFamily must be SLOTH or PYRRA")
	}
	return nil
}

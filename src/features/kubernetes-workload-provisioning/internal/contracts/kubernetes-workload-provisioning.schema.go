// Package contracts provides schema validation and Anti-Corruption Layer (ACL) logic.
//
// Architectural Blueprint:
// - Step 03 Schema: Validates incoming payloads, bounds resource limits, and formats RFC responses.
// - Ensures clean boundaries between API representation and pure domain types.
// - 100% comment-free function bodies.
package contracts

import (
	"fmt"
	"regexp"
	"strings"

	"internal-developer-platform/src/shared/errors"
)

var (
	rxWorkloadID     = regexp.MustCompile(`^[a-zA-Z0-9_\-\.]{1,128}$`)
	rxK8sName        = regexp.MustCompile(`^[a-z0-9]([a-z0-9\-]{0,61}[a-z0-9])?$`)
	rxCPUQuantity    = regexp.MustCompile(`^[0-9]+m?$`)
	rxMemoryQuantity = regexp.MustCompile(`^[0-9]+(Mi|Gi|Ki|M|G|K)?$`)
	rxImageRef       = regexp.MustCompile(`^[a-zA-Z0-9_\.\-\/]+(:[a-zA-Z0-9_\.\-]+)?(@sha256:[a-f0-9]{64})?$`)
)

func ValidateWorkloadCommand(cmd WorkloadProvisionCommand) error {
	if err := validateWorkloadIdentifiers(cmd); err != nil {
		return err
	}
	if err := validateWorkloadResources(cmd); err != nil {
		return err
	}
	return validateWorkloadOptions(cmd)
}

func validateWorkloadIdentifiers(cmd WorkloadProvisionCommand) error {
	if cmd.ID == "" || !rxWorkloadID.MatchString(cmd.ID) {
		return errors.NewValidationError("id must match alphanumeric identifier format")
	}
	if cmd.TenantID == "" || !rxWorkloadID.MatchString(cmd.TenantID) {
		return errors.NewValidationError("tenantId must match alphanumeric identifier format")
	}
	if cmd.ServiceID == "" || !rxWorkloadID.MatchString(cmd.ServiceID) {
		return errors.NewValidationError("serviceId must match alphanumeric identifier format").At("serviceId")
	}
	if cmd.Namespace == "" || !rxK8sName.MatchString(cmd.Namespace) {
		return errors.NewValidationError("namespace must be RFC-1123 compliant").At("namespace")
	}
	if cmd.WorkloadName == "" || !rxK8sName.MatchString(cmd.WorkloadName) {
		return errors.NewValidationError("workloadName must be RFC-1123 compliant").At("workloadName")
	}
	if cmd.Image == "" || !rxImageRef.MatchString(cmd.Image) {
		return errors.NewValidationError("image must be a valid container image reference").At("image")
	}
	return nil
}

func validateWorkloadResources(cmd WorkloadProvisionCommand) error {
	if cmd.CPURequest != "" && !rxCPUQuantity.MatchString(cmd.CPURequest) {
		return errors.NewValidationError("cpuRequest format is invalid").At("cpuRequest")
	}
	if cmd.CPULimit != "" && !rxCPUQuantity.MatchString(cmd.CPULimit) {
		return errors.NewValidationError("cpuLimit format is invalid").At("cpuLimit")
	}
	if cmd.MemoryRequest != "" && !rxMemoryQuantity.MatchString(cmd.MemoryRequest) {
		return errors.NewValidationError("memoryRequest format is invalid").At("memoryRequest")
	}
	if cmd.MemoryLimit != "" && !rxMemoryQuantity.MatchString(cmd.MemoryLimit) {
		return errors.NewValidationError("memoryLimit format is invalid").At("memoryLimit")
	}
	if cmd.Replicas < 1 || cmd.Replicas > 100 {
		return errors.NewValidationError("replicas must be between 1 and 100").At("replicas")
	}
	return nil
}

func validateWorkloadOptions(cmd WorkloadProvisionCommand) error {
	if cmd.IdempotencyKey == "" || len(cmd.IdempotencyKey) > 256 {
		return errors.NewValidationError("idempotencyKey must be between 1 and 256 characters").At("idempotencyKey")
	}
	if cmd.ImagePullPolicy != "" && cmd.ImagePullPolicy != "IfNotPresent" && cmd.ImagePullPolicy != "Always" && cmd.ImagePullPolicy != "Never" {
		return errors.NewValidationError("imagePullPolicy must be IfNotPresent, Always, or Never").At("imagePullPolicy")
	}
	if len(cmd.BreakglassJustification) > 1024 {
		return errors.NewValidationError("breakglassJustification must not exceed 1024 characters").At("breakglassJustification")
	}
	if cmd.CostCenter != "" && !rxWorkloadID.MatchString(cmd.CostCenter) {
		return errors.NewValidationError("costCenter must match alphanumeric identifier format").At("costCenter")
	}
	return ValidateOnCallAndRunbook(cmd.IncidentTier, cmd.OnCallPager, cmd.RunbookURL)
}

func ValidateOnCallAndRunbook(tier IncidentTier, pager, runbookURL string) error {
	normalizedTier := tier
	if normalizedTier == "" {
		normalizedTier = IncidentTier2
	}
	switch normalizedTier {
	case IncidentTier0, IncidentTier1, IncidentTier2, IncidentTier3:
	default:
		return errors.NewValidationError(fmt.Sprintf("invalid incident tier: %s", tier)).At("incidentTier")
	}
	if pager != "" && runbookURL == "" {
		return errors.NewValidationError("V-27 violation: 'no runbook no page' rule breached - on-call pager requires a valid runbookUrl").At("runbookUrl")
	}
	if (normalizedTier == IncidentTier0 || normalizedTier == IncidentTier1) && pager == "" {
		return errors.NewValidationError("V-27 violation: tier-0 and tier-1 workloads require 24/7 on-call paging target")
	}
	if runbookURL != "" && !strings.HasPrefix(runbookURL, "http://") && !strings.HasPrefix(runbookURL, "https://") {
		return errors.NewValidationError("V-27 violation: runbookUrl must be a valid http or https url").At("runbookUrl")
	}
	return nil
}

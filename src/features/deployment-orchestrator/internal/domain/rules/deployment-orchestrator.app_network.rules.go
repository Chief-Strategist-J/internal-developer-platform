/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR APP NETWORK RULES (V.3 role 05)

 1. Role:
    - Validates the optional network intent of an application deployment.
 2. Invariants:
    - Patterns equal the OpenAPI schema and the database constraints; only Kubernetes targets accept a network block.
    - Zero IO, zero state, zero inline comments below this header.
*/
package rules

import (
	"regexp"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

const maxNetworkPathLen = 256

var (
	domainIDPattern    = regexp.MustCompile(`^dom_[0-9a-f]{26}$`)
	gatewayIDPattern   = regexp.MustCompile(`^mgw_[0-9a-f]{26}$`)
	networkPathPattern = regexp.MustCompile(`^/[A-Za-z0-9._~/-]*$`)
)

func ValidateDeploymentNetwork(n *contracts.DeploymentNetwork, targetType string) error {
	if n == nil {
		return nil
	}
	if targetType != "KUBERNETES" {
		return sharedErrors.NewRuleViolationError("NETWORK_REQUIRES_KUBERNETES", "network settings apply to Kubernetes environments only").At("network")
	}
	if n.DomainID != "" && !domainIDPattern.MatchString(n.DomainID) {
		return sharedErrors.NewValidationError("network.domainId must be a domain id").At("network/domainId")
	}
	if n.GatewayID != "" && !gatewayIDPattern.MatchString(n.GatewayID) {
		return sharedErrors.NewValidationError("network.gatewayId must be a gateway id").At("network/gatewayId")
	}
	if n.Path != "" && (len(n.Path) > maxNetworkPathLen || !networkPathPattern.MatchString(n.Path)) {
		return sharedErrors.NewValidationError("network.path must start with / and use URL path characters").At("network/path")
	}
	if (n.GatewayID != "" || n.Path != "") && n.DomainID == "" {
		return sharedErrors.NewValidationError("network.gatewayId and network.path need network.domainId").At("network/domainId")
	}
	return nil
}

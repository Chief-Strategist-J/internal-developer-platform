/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR RULES (V.3 role 05)

 1. Role:
    - Pure input normalization and validation rules for single-command deployment requests.
 2. Invariants:
    - Zero IO, zero state, zero inline comments below this header.
*/
package rules

import (
	"regexp"
	"slices"
	"strings"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

var (
	serviceNamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,61}[a-z0-9]$`)
	sha256Pattern      = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
)

const reservedNamespacePrefix = "kube-"

var reservedNamespaces = []string{"argocd", "observability", "external-secrets", "idp"}

func isProtectedNamespace(ns string) bool {
	return strings.HasPrefix(ns, reservedNamespacePrefix) || slices.Contains(reservedNamespaces, ns)
}

func NormalizeAndValidate(req contracts.DeployRequest) (contracts.DeployRequest, error) {
	req = applyDeployDefaults(normalizeDeployFields(req))
	if req.TenantID == "" {
		return req, sharedErrors.NewValidationError("tenant_id is required")
	}
	if req.Environment == "" {
		return req, sharedErrors.NewValidationError("environment is required")
	}
	if !serviceNamePattern.MatchString(req.ServiceName) {
		return req, sharedErrors.NewValidationError("service_name must be lowercase alphanumeric/hyphen (3-63 chars)")
	}
	if isProtectedNamespace(req.Namespace) {
		return req, sharedErrors.NewForbiddenError("namespace is reserved for the platform")
	}
	if req.ImageRepository == "" {
		return req, sharedErrors.NewValidationError("image_repository is required")
	}
	if !sha256Pattern.MatchString(req.ImageDigest) {
		return req, sharedErrors.NewValidationError("image_digest must match sha256:<64-hex>")
	}
	if req.Port > 65535 {
		return req, sharedErrors.NewValidationError("port must be between 1 and 65535")
	}
	return req, nil
}

func normalizeDeployFields(req contracts.DeployRequest) contracts.DeployRequest {
	req.TenantID = strings.TrimSpace(req.TenantID)
	req.ServiceName = strings.TrimSpace(strings.ToLower(req.ServiceName))
	req.Environment = strings.TrimSpace(strings.ToLower(req.Environment))
	req.Namespace = strings.TrimSpace(strings.ToLower(req.Namespace))
	req.ImageRepository = strings.TrimSpace(req.ImageRepository)
	req.ImageDigest = strings.TrimSpace(strings.ToLower(req.ImageDigest))
	req.Strategy = strings.TrimSpace(strings.ToLower(req.Strategy))
	return req
}

func applyDeployDefaults(req contracts.DeployRequest) contracts.DeployRequest {
	if req.Namespace == "" {
		req.Namespace = req.Environment
	}
	if req.Port <= 0 {
		req.Port = 8080
	}
	if req.Replicas <= 0 {
		req.Replicas = 1
	}
	if req.Strategy == "" {
		req.Strategy = "rolling"
	}
	return req
}

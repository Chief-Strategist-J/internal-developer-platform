/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR RULES (V.3 role 05)

 1. Role:
    - Pure input normalization and validation rules for single-command deployment requests.
 2. Invariants:
    - Zero IO, zero state, zero inline comments below this header.
*/
package rules

import (
	"net/url"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	"internal-developer-platform/src/shared/dockerfiles"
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
	return NormalizeAndValidateWith(req, BuildPolicy{})
}

func NormalizeAndValidateWith(req contracts.DeployRequest, policy BuildPolicy) (contracts.DeployRequest, error) {
	req = applyDeployDefaults(normalizeDeployFields(req))
	if req.TenantID == "" {
		return req, sharedErrors.NewValidationError("tenant_id is required")
	}
	if req.Environment == "" {
		return req, sharedErrors.NewValidationError("environment is required").At("environment")
	}
	if !serviceNamePattern.MatchString(req.ServiceName) {
		return req, sharedErrors.NewValidationError("service_name must be lowercase alphanumeric/hyphen (3-63 chars)").At("service_name")
	}
	if isProtectedNamespace(req.Namespace) || slices.Contains(policy.ProtectedNamespaces, req.Namespace) {
		return req, sharedErrors.NewForbiddenError("namespace is reserved for the platform")
	}
	if err := validateImageRef(req, policy); err != nil {
		return req, err
	}
	if req.Port > 65535 {
		return req, sharedErrors.NewValidationError("port must be between 1 and 65535").At("port")
	}
	if err := validateBuildSource(req, policy); err != nil {
		return req, err
	}
	return req, validateBuiltSource(req)
}

func validateImageRef(req contracts.DeployRequest, policy BuildPolicy) error {
	if IsPlatformBuilt(req.BuildMode) {
		return nil
	}
	if req.ImageRepository == "" {
		return sharedErrors.NewValidationError("image_repository is required").At("image_repository")
	}
	if !policy.TagAllowed && contracts.HasImageTag(req.ImageRepository) {
		return sharedErrors.NewValidationError("image_repository must not carry a tag in this environment; pin the image with image_digest").At("image_repository")
	}
	if !sha256Pattern.MatchString(req.ImageDigest) {
		return sharedErrors.NewValidationError("image_digest must match sha256:<64-hex>").At("image_digest")
	}
	return nil
}

func fieldError(pointer, detail, rule string) *sharedErrors.ApplicationError {
	return sharedErrors.NewValidationError(detail, sharedErrors.ProblemFieldError{Pointer: pointer, Detail: detail, Rule: rule})
}

func validateBuildSource(req contracts.DeployRequest, policy BuildPolicy) error {
	if err := validateBuildMode(req.BuildMode, policy); err != nil {
		return err
	}
	if !validRelativePath(req.DockerfilePath) {
		return fieldError(contracts.PointerDockerfile, contracts.MsgBuildPathInvalid, contracts.RuleBuildPath)
	}
	if !validRelativePath(req.ContextDir) {
		return fieldError(contracts.PointerContextDir, contracts.MsgBuildPathInvalid, contracts.RuleBuildPath)
	}
	if req.BuildDurationMs < 0 {
		return fieldError(contracts.PointerBuildDuration, contracts.MsgBuildDuration, contracts.RuleBuildDuration)
	}
	return validateSourceMetadata(req)
}

func validateBuildMode(mode string, policy BuildPolicy) error {
	switch mode {
	case contracts.BuildModeLocal:
		return nil
	case contracts.BuildModeServer:
		return admitServer(policy)
	case contracts.BuildModeCI:
		return admitCI(policy)
	}
	return fieldError(contracts.PointerBuildMode, contracts.MsgBuildModeUnknown, contracts.RuleBuildMode)
}

func validRelativePath(p string) bool {
	return p == "" || dockerfiles.ValidRelativePath(p, contracts.MaxDockerfilePathLen)
}

func validateSourceMetadata(req contracts.DeployRequest) error {
	if req.RepositoryURL != "" && !validRepositoryURL(req) {
		return fieldError(contracts.PointerRepoURL, contracts.MsgRepositoryURL, contracts.RuleRepositoryURL)
	}
	if len(req.CommitMessage) > contracts.MaxCommitMessageLen || strings.IndexFunc(req.CommitMessage, unicode.IsControl) >= 0 {
		return fieldError(contracts.PointerCommitMessage, contracts.MsgCommitMeta, contracts.RuleCommitMeta)
	}
	if len(req.CommitAuthor) > contracts.MaxCommitAuthorLen || strings.IndexFunc(req.CommitAuthor, unicode.IsControl) >= 0 {
		return fieldError(contracts.PointerCommitAuthor, contracts.MsgCommitMeta, contracts.RuleCommitMeta)
	}
	return nil
}

func validRepositoryURL(req contracts.DeployRequest) bool {
	u, err := url.Parse(req.RepositoryURL)
	if err != nil || len(req.RepositoryURL) > contracts.MaxRepositoryURLLen {
		return false
	}
	if u.Scheme != contracts.RepositoryURLScheme || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return false
	}
	if req.RepositoryOwner == "" || req.RepositoryName == "" {
		return true
	}
	return strings.EqualFold(strings.TrimSuffix(u.Path, contracts.PathSeparator), contracts.PathSeparator+req.RepositoryOwner+contracts.PathSeparator+req.RepositoryName)
}

func normalizeDeployFields(req contracts.DeployRequest) contracts.DeployRequest {
	req.TenantID = strings.TrimSpace(req.TenantID)
	req.ServiceName = strings.TrimSpace(strings.ToLower(req.ServiceName))
	req.Environment = strings.TrimSpace(strings.ToLower(req.Environment))
	req.Namespace = strings.TrimSpace(strings.ToLower(req.Namespace))
	req.ImageRepository = strings.TrimSpace(req.ImageRepository)
	req.ImageDigest = strings.TrimSpace(strings.ToLower(req.ImageDigest))
	req.Strategy = strings.TrimSpace(strings.ToLower(req.Strategy))
	req.DockerfilePath = strings.TrimSpace(req.DockerfilePath)
	req.RepositoryID = strings.TrimSpace(req.RepositoryID)
	req.RepositoryOwner = strings.TrimSpace(req.RepositoryOwner)
	req.RepositoryName = strings.TrimSpace(req.RepositoryName)
	req.Ref = strings.TrimSpace(req.Ref)
	req.CommitSHA = strings.TrimSpace(req.CommitSHA)
	req.ContextDir = strings.TrimSpace(req.ContextDir)
	req.RepositoryURL = strings.TrimSpace(req.RepositoryURL)
	req.CommitMessage = strings.TrimSpace(req.CommitMessage)
	req.CommitAuthor = strings.TrimSpace(req.CommitAuthor)
	req.BuildMode = strings.TrimSpace(strings.ToLower(req.BuildMode))
	req.BuildTarget = strings.TrimSpace(req.BuildTarget)
	req.ComposeFile = strings.TrimSpace(req.ComposeFile)
	req.ComposeService = strings.TrimSpace(req.ComposeService)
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
	if req.BuildMode == "" {
		req.BuildMode = contracts.BuildModeLocal
	}
	return req
}

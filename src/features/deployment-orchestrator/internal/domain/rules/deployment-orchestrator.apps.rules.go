/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR APPS, BUILDS & COMPOSE RULES (G-11, BL-03)

 1. Role:
    - Pure domain validation, state checks, strategy enforcement, compose YAML validation/redaction,
    and deployment diff computation for applications, builds, deployments, and compose projects.
 2. Invariants:
    - Pure Go only: no time.Now, os.Getenv, uuid.New, or I/O imports.
    - Every function <= 30 non-blank lines; <= 5 parameters; zero inline comments below this header.
*/
package rules

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

var (
	appIDRe     = regexp.MustCompile(`^app_[0-9a-f]{26}$`)
	appNameRe   = regexp.MustCompile(`^[a-z][a-z0-9-]{1,62}$`)
	appEnvRe    = regexp.MustCompile(`^[a-z][a-z0-9-]{1,30}$`)
	buildIDRe   = regexp.MustCompile(`^bld_[0-9a-f]{26}$`)
	composeIDRe = regexp.MustCompile(`^cmp_[0-9a-f]{26}$`)
)

func IsValidAppID(id string) bool     { return appIDRe.MatchString(strings.TrimSpace(id)) }
func IsValidBuildID(id string) bool   { return buildIDRe.MatchString(strings.TrimSpace(id)) }
func IsValidComposeID(id string) bool { return composeIDRe.MatchString(strings.TrimSpace(id)) }
func IsValidEnvName(n string) bool    { return appEnvRe.MatchString(strings.TrimSpace(n)) }

func ParseIfMatchVersion(raw string) (int64, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return 0, sharedErrors.NewPreconditionRequiredError("If-Match header with quoted resource version is required")
	}
	v, err := strconv.ParseInt(strings.Trim(strings.TrimPrefix(trimmed, "W/"), "\""), 10, 64)
	if err != nil || v < 1 {
		return 0, sharedErrors.NewPreconditionFailedError("If-Match must contain a valid positive integer ETag version")
	}
	return v, nil
}

func ValidateRegisterApp(req contracts.RegisterApplicationRequest) error {
	if !appNameRe.MatchString(req.Name) {
		return sharedErrors.NewValidationError("name must match ^[a-z][a-z0-9-]{1,62}$").At("name")
	}
	if len(req.Labels) > 64 {
		return sharedErrors.NewValidationError("labels exceeds maximum of 64 entries").At("labels")
	}
	for k, v := range req.Labels {
		if strings.TrimSpace(k) == "" || len(v) > 253 {
			return sharedErrors.NewValidationError("invalid label key or value length").At("labels")
		}
	}
	return nil
}

func ApplyAppPatch(cur contracts.Application, req contracts.UpdateApplicationRequest) (contracts.Application, error) {
	if req.DisplayName == nil && req.Description == nil && req.Source == nil && req.OwnerTeam == nil && req.Labels == nil && req.Archived == nil {
		return cur, sharedErrors.NewValidationError("at least one field must be provided")
	}
	next := cur
	if req.DisplayName != nil {
		next.DisplayName = *req.DisplayName
	}
	if req.Description != nil {
		next.Description = *req.Description
	}
	if req.Source != nil {
		src := *req.Source
		next.Source = &src
	}
	if req.OwnerTeam != nil {
		next.OwnerTeam = *req.OwnerTeam
	}
	if req.Labels != nil {
		next.Labels = copyLabels(req.Labels)
	}
	if req.Archived != nil {
		if *req.Archived {
			next.Status = "ARCHIVED"
		} else {
			next.Status = "ACTIVE"
		}
	}
	return next, nil
}

func copyLabels(in map[string]string) map[string]string {
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func ValidateCreateAppEnv(req contracts.CreateAppEnvironmentRequest) error {
	if !IsValidEnvName(req.Name) {
		return sharedErrors.NewValidationError("environment name must match ^[a-z][a-z0-9-]{1,30}$").At("environment")
	}
	return ValidateDeploymentTarget(req.Target)
}

func ValidateDeploymentTarget(t contracts.DeploymentTarget) error {
	switch t.Type {
	case "DOCKER":
		if strings.TrimSpace(t.HostID) == "" {
			return sharedErrors.NewValidationError("target.hostId is required for DOCKER targets").At("target/hostId")
		}
		return nil
	case "KUBERNETES":
		if strings.TrimSpace(t.ClusterID) == "" || strings.TrimSpace(t.Namespace) == "" {
			return sharedErrors.NewValidationError("target.clusterId and target.namespace are required for KUBERNETES targets").At("target/clusterId", "target/namespace")
		}
		return nil
	default:
		return sharedErrors.NewValidationError("target.type must be DOCKER or KUBERNETES").At("target/type")
	}
}

func ValidateTriggerBuild(req contracts.TriggerBuildRequest, maxArgs, maxTags int) error {
	if strings.TrimSpace(req.RepositoryID) == "" || strings.TrimSpace(req.Ref) == "" {
		return sharedErrors.NewValidationError("repositoryId and ref are required").At("repositoryId", "ref")
	}
	if maxArgs > 0 && len(req.BuildArgs) > maxArgs {
		return sharedErrors.NewValidationError(fmt.Sprintf("buildArgs allows at most %d entries", maxArgs)).At("buildArgs")
	}
	if maxTags > 0 && len(req.Tags) > maxTags {
		return sharedErrors.NewValidationError(fmt.Sprintf("tags allows at most %d entries", maxTags)).At("tags")
	}
	return nil
}

func ValidateCreateAppDeployment(req contracts.CreateDeploymentRequest, env contracts.AppEnvironment) error {
	if !IsValidEnvName(req.Environment) {
		return sharedErrors.NewValidationError("environment must match ^[a-z][a-z0-9-]{1,30}$").At("environment")
	}
	if strings.TrimSpace(req.Image.Repository) == "" {
		return sharedErrors.NewValidationError("image.repository is required").At("image/repository")
	}
	if req.Runtime.Replicas < 0 {
		return sharedErrors.NewValidationError("runtime.replicas must be non-negative").At("runtime/replicas")
	}
	if err := ValidateAppRuntime(req.Runtime); err != nil {
		return err
	}
	if err := ValidateDeploymentNetwork(req.Network, env.Target.Type); err != nil {
		return err
	}
	return ValidateTargetStrategyPair(env.Target.Type, req.Strategy.Type)
}

func ValidateTargetStrategyPair(targetType, strategyType string) error {
	switch strategyType {
	case "ROLLING", "RECREATE":
		return nil
	case "BLUE_GREEN", "CANARY":
		if targetType == "DOCKER" {
			return sharedErrors.NewRuleViolationError("DOCKER_STRATEGY_UNSUPPORTED", "BLUE_GREEN and CANARY strategies are unsupported on DOCKER targets").At("strategy/type")
		}
		return nil
	default:
		return sharedErrors.NewValidationError("strategy.type must be ROLLING, RECREATE, BLUE_GREEN, or CANARY").At("strategy/type")
	}
}

func CanCancelBuild(status string) bool {
	return status == "QUEUED" || status == "CHECKING_OUT" || status == "BUILDING" || status == "TESTING" || status == "SCANNING" || status == "PUSHING"
}

func CanCancelDeployment(status string) bool {
	return status == contracts.DeploymentAwaitingApproval || status == "PENDING" || status == "VALIDATING" || status == "PULLING_IMAGE" || status == "STARTING" || status == "HEALTH_CHECKING"
}

func ValidateCreateComposeProject(req contracts.CreateComposeProjectRequest, maxBytes int) ([]contracts.ComposeService, error) {
	if strings.TrimSpace(req.Name) == "" || strings.TrimSpace(req.HostID) == "" {
		return nil, sharedErrors.NewValidationError("name and hostId are required").At("name", "hostId")
	}
	if req.File.Type == "INLINE" {
		if strings.TrimSpace(req.File.Content) == "" || (maxBytes > 0 && len(req.File.Content) > maxBytes) {
			return nil, sharedErrors.NewValidationError(fmt.Sprintf("inline compose content must be 1 to %d bytes", maxBytes)).At("file/content")
		}
		svcs, res := ParseAndValidateComposeYAML(req.File.Content)
		if !res.Valid {
			return nil, sharedErrors.NewValidationError(res.Issues[0].Message)
		}
		return svcs, nil
	}
	if req.File.Type == "REPOSITORY" && (strings.TrimSpace(req.File.RepositoryID) == "" || strings.TrimSpace(req.File.Ref) == "" || strings.TrimSpace(req.File.Path) == "") {
		return nil, sharedErrors.NewValidationError("repositoryId, ref, and path are required for REPOSITORY compose source").At("repositoryId", "ref", "path")
	}
	return []contracts.ComposeService{}, nil
}

func ParseAndValidateComposeYAML(content string) ([]contracts.ComposeService, contracts.ComposeValidationResult) {
	var raw map[string]any
	if err := yaml.Unmarshal([]byte(content), &raw); err != nil {
		return nil, contracts.ComposeValidationResult{Valid: false, Issues: []contracts.ComposeValidationIssue{{Path: "$", Message: err.Error(), Severity: "ERROR"}}}
	}
	svcsNode, ok := raw["services"].(map[string]any)
	if !ok || len(svcsNode) == 0 {
		return nil, contracts.ComposeValidationResult{Valid: false, Issues: []contracts.ComposeValidationIssue{{Path: "services", Message: "compose file must define at least one service", Severity: "ERROR"}}}
	}
	return collectComposeServices(svcsNode)
}

func collectComposeServices(svcsNode map[string]any) ([]contracts.ComposeService, contracts.ComposeValidationResult) {
	names := make([]string, 0, len(svcsNode))
	for k := range svcsNode {
		names = append(names, k)
	}
	sort.Strings(names)
	var services []contracts.ComposeService
	var issues []contracts.ComposeValidationIssue
	for _, name := range names {
		svcMap, _ := svcsNode[name].(map[string]any)
		imgStr, _ := svcMap["image"].(string)
		if imgStr == "" && svcMap["build"] == nil {
			issues = append(issues, contracts.ComposeValidationIssue{Path: "services." + name, Message: "service must specify image or build", Severity: "ERROR"})
		}
		services = append(services, contracts.ComposeService{Name: name, Status: "DEFINED", Image: parseComposeImageRef(imgStr), Replicas: 1})
	}
	if len(issues) > 0 {
		return services, contracts.ComposeValidationResult{Valid: false, Issues: issues}
	}
	return services, contracts.ComposeValidationResult{Valid: true, Issues: []contracts.ComposeValidationIssue{}}
}

func parseComposeImageRef(raw string) *contracts.ImageRef {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := strings.SplitN(raw, ":", 2)
	ref := &contracts.ImageRef{Repository: parts[0]}
	if len(parts) == 2 {
		ref.Tag = parts[1]
	}
	return ref
}

func RedactComposeContent(content string) (string, []string) {
	var doc map[string]any
	if err := yaml.Unmarshal([]byte(content), &doc); err != nil {
		return "", []string{}
	}
	redacted := []string{}
	if svcs, ok := doc["services"].(map[string]any); ok {
		redactServicesEnv(svcs, &redacted)
	}
	sort.Strings(redacted)
	out, err := yaml.Marshal(doc)
	if err != nil {
		return "", redacted
	}
	return string(out), redacted
}

func RedactComposeProject(proj contracts.ComposeProject) contracts.ComposeProject {
	if proj.File.Content != "" {
		proj.File.Content, _ = RedactComposeContent(proj.File.Content)
	}
	return proj
}

func redactServicesEnv(svcs map[string]any, redacted *[]string) {
	for svcName, node := range svcs {
		m, ok := node.(map[string]any)
		if !ok {
			continue
		}
		switch env := m["environment"].(type) {
		case map[string]any:
			for k := range env {
				if isSensitiveEnvKey(k) {
					env[k] = "[REDACTED]"
					*redacted = append(*redacted, svcName+"."+k)
				}
			}
		case []any:
			for i, item := range env {
				key, _, hasValue := strings.Cut(fmt.Sprint(item), "=")
				if hasValue && isSensitiveEnvKey(key) {
					env[i] = key + "=[REDACTED]"
					*redacted = append(*redacted, svcName+"."+key)
				}
			}
		}
	}
}

func isSensitiveEnvKey(key string) bool {
	u := strings.ToUpper(key)
	return strings.Contains(u, "SECRET") || strings.Contains(u, "PASSWORD") || strings.Contains(u, "TOKEN") || strings.Contains(u, "KEY")
}

func ComputeDeploymentDiff(from, to contracts.ApplicationDeployment) contracts.DeploymentDiff {
	changes := []contracts.DeploymentDiffChange{}
	if from.Image.Repository != to.Image.Repository || from.Image.Digest != to.Image.Digest || from.Image.Tag != to.Image.Tag {
		changes = append(changes, contracts.DeploymentDiffChange{
			Path: "image", Change: "MODIFIED",
			Before: fmt.Sprintf("%s:%s@%s", from.Image.Repository, from.Image.Tag, from.Image.Digest),
			After:  fmt.Sprintf("%s:%s@%s", to.Image.Repository, to.Image.Tag, to.Image.Digest),
		})
	}
	if from.Runtime.Replicas != to.Runtime.Replicas {
		changes = append(changes, contracts.DeploymentDiffChange{
			Path: "runtime.replicas", Change: "MODIFIED",
			Before: strconv.Itoa(from.Runtime.Replicas), After: strconv.Itoa(to.Runtime.Replicas),
		})
	}
	if from.Strategy.Type != to.Strategy.Type {
		changes = append(changes, contracts.DeploymentDiffChange{
			Path: "strategy.type", Change: "MODIFIED", Before: from.Strategy.Type, After: to.Strategy.Type,
		})
	}
	return contracts.DeploymentDiff{FromDeploymentID: from.ID, ToDeploymentID: to.ID, Changes: changes}
}

/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR DATA LINKS (V.3 role 04, DM-07, DC-100)

1. Purpose:
   - Declares the constants and pure helpers for strategy plan links and run rollback.
   - strategy_id is a soft reference to a deployment-strategies plan validated through a bridge.
2. Invariants:
   - Rollback redeploys a previous READY run of the same service and environment; never typed digests.
   - Zero inline comments below this header.
*/

package contracts

import (
	"path"
	"regexp"
	"strings"
	"unicode"

	sharedErrors "internal-developer-platform/src/shared/errors"
)

const (
	RuleStrategyLink     = "DO-ST-01"
	RuleRollbackNoTarget = "DO-RB-01"
	RuleRollbackReason   = "DO-RB-02"

	MaxRollbackReasonLen = 512
	PointerStrategyID    = "/strategy_id"
	PointerReason        = "/reason"

	MsgStrategyNotFound     = "strategy_id does not reference a deployment strategy plan of this tenant"
	MsgStrategyBridgeDown   = "strategy bridge unavailable: strategy_id cannot be resolved"
	MsgStrategyMismatch     = "strategy does not match the strategy kind of the referenced plan"
	MsgStrategyIDInvalid    = "strategy_id must be a non-empty trimmed identifier of at most 128 characters"
	MsgRollbackReason       = "reason is required, single line, at most 512 characters"
	MsgRollbackNoTarget     = "no previous good deployment run exists for this service and environment"
	MsgRollbackNotFound     = "deployment run not found"
	MsgRollbackRaceLost     = "a concurrent rollback for this run is not visible yet; retry"
	MaxStrategyIDLen        = 128
	StrategyKindSeparatorIn = "_"
	StrategyKindSeparator   = "-"
)

var runIDRegex = regexp.MustCompile(`^drun_[0-9a-f]{26}$`)

func ValidRunID(id string) bool {
	return runIDRegex.MatchString(id)
}

func StrategyFromPlanType(planType string) string {
	return strings.ReplaceAll(strings.ToLower(strings.TrimSpace(planType)), StrategyKindSeparatorIn, StrategyKindSeparator)
}

func ValidateStrategyID(id string) error {
	if id == "" || id != strings.TrimSpace(id) || len(id) > MaxStrategyIDLen {
		return fieldError(PointerStrategyID, MsgStrategyIDInvalid, RuleStrategyLink)
	}
	return nil
}

func ValidateRollbackReason(reason string) (string, error) {
	clean := strings.TrimSpace(reason)
	if clean == "" || len(clean) > MaxRollbackReasonLen || strings.IndexFunc(clean, unicode.IsControl) >= 0 {
		return "", fieldError(PointerReason, MsgRollbackReason, RuleRollbackReason)
	}
	return clean, nil
}

func fieldError(pointer, detail, rule string) error {
	return sharedErrors.NewValidationError(detail, sharedErrors.ProblemFieldError{Pointer: pointer, Detail: detail, Rule: rule})
}

func HasImageTag(repository string) bool {
	return strings.Contains(path.Base(repository), ":")
}

func RollbackRequestFrom(prev DeploymentRun, from string, reason string) DeployRequest {
	return DeployRequest{
		TenantID: prev.TenantID, ServiceName: prev.ServiceName, Namespace: prev.Namespace, Environment: prev.Environment,
		ImageRepository: prev.ImageRepository, ImageDigest: prev.ImageDigest, Port: prev.Port, Replicas: prev.Replicas,
		Strategy: prev.Strategy, BuildMode: BuildModeLocal, Wait: true,
		RepositoryID: prev.RepositoryID, RepositoryOwner: prev.RepositoryOwner, RepositoryName: prev.RepositoryName,
		Ref: prev.Ref, CommitSHA: prev.CommitSHA, RepositoryURL: prev.RepositoryURL, DockerfilePath: prev.DockerfilePath,
		ContextDir: prev.ContextDir, RolledBackFromRunID: from, RollbackReason: reason,
	}
}

/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT STRATEGIES DEPLOY-RUN LINK (V.3 role 03, DM-07, DC-100)

1. Purpose:
   - Validates deployRunId and derives workloadId and targetImage from a deploy run summary.
2. Invariants:
   - workloadId is the run service name; targetImage is image_repository@image_digest.
   - Typed values stay optional; when deployRunId is present they must equal the derived value (422).
   - Zero inline comments below this header.
*/

package contracts

import (
	"fmt"
	"regexp"
	"strings"

	"internal-developer-platform/src/shared/errors"
)

const (
	RuleIDDS01              = "DS-03"
	RuleIDDS02              = "DS-04"
	DeployRunPointer        = "#/deployRunId"
	ImageDigestSeparator    = "@"
	MsgDeployRunNotFound    = "deployRunId does not reference a deploy run of this tenant"
	MsgDeployRunBridgeDown  = "deploy run bridge unavailable: deployRunId cannot be resolved"
	DeployRunStatusFailed   = "FAILED"
	DeployRunStatusBlocked  = "BLOCKED"
	MsgDeployRunNotRollable = "deploy run is %s and cannot be rolled out"
)

var deployRunIDRegex = regexp.MustCompile(`^drun_[0-9a-f]{26}$`)

func ValidateDeployRunID(raw string) (string, error) {
	id := strings.TrimSpace(raw)
	if !deployRunIDRegex.MatchString(id) {
		return "", errors.NewValidationError("invalid deployRunId", errors.ProblemFieldError{
			Pointer: DeployRunPointer, Detail: "must match ^drun_[0-9a-f]{26}$", Rule: "DC-20",
		})
	}
	return id, nil
}

func mismatch(field, typed, derived string) error {
	if strings.TrimSpace(typed) == "" || strings.TrimSpace(typed) == derived {
		return nil
	}
	return errors.NewRuleViolationError(RuleIDDS02, fmt.Sprintf("%s does not match the deploy run data", field)).At(field)
}

func ApplyRunToStart(in StartRolloutInput, run DeployRunSummary) (StartRolloutInput, error) {
	if run.Status == DeployRunStatusFailed || run.Status == DeployRunStatusBlocked {
		return in, errors.NewRuleViolationError(RuleIDDS01, fmt.Sprintf(MsgDeployRunNotRollable, run.Status))
	}
	image := run.ImageRepository + ImageDigestSeparator + run.ImageDigest
	if err := mismatch("workloadId", in.WorkloadID, run.ServiceName); err != nil {
		return in, err
	}
	if err := mismatch("targetImage", in.TargetImage, image); err != nil {
		return in, err
	}
	in.DeployRunID, in.WorkloadID, in.TargetImage = run.RunID, run.ServiceName, image
	return in, nil
}

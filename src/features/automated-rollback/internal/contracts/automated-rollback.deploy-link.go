/*
ALGORITHM & ARCHITECTURE BLUEPRINT: AUTOMATED ROLLBACK DEPLOY-RUN LINK (V.3 role 03, DM-07, DC-100)

1. Purpose:
   - Derives rollback identifiers (service, aborted SHA, target SHA, image digest, rollout id) from deploy run data.
   - Pure functions; the deploy run id is a soft reference validated through the DeployHistoryPort bridge.
2. Invariants:
   - Typed values stay optional; when deployRunId is present they must equal the derived value (RB-14, 422).
   - Zero inline comments below this header.
*/

package contracts

import (
	"fmt"
	"regexp"
	"strings"

	sharederrors "internal-developer-platform/src/shared/errors"
)

const (
	RuleIDRB13 RuleID = "RB-14"
	RuleIDRB14 RuleID = "RB-15"
	RuleIDRB15 RuleID = "RB-16"

	DeployRunPointer         = "#/deployRunId"
	MsgDeployRunNotFound     = "deployRunId does not reference a deploy run of this tenant"
	MsgNoPreviousGoodRun     = "no previous good deploy run exists for this service and environment"
	MsgRunWithoutCommit      = "deploy run has no commit sha; supply abortedSha and targetSha explicitly or deploy from a commit"
	MsgDeployHistoryNotReady = "deploy history bridge unavailable: deployRunId cannot be resolved"
	TargetUnavailableNoRun   = "no previous good deploy run"
	TargetUnavailableNoSHA   = "previous good deploy run has no commit sha"
)

var deployRunIDRegex = regexp.MustCompile(`^drun_[0-9a-f]{26}$`)

func ValidateDeployRunID(raw string) (string, error) {
	id := strings.TrimSpace(raw)
	if !deployRunIDRegex.MatchString(id) {
		return "", sharederrors.NewValidationError("invalid deployRunId", sharederrors.ProblemFieldError{
			Pointer: DeployRunPointer, Detail: "must match ^drun_[0-9a-f]{26}$", Rule: "DC-20",
		})
	}
	return id, nil
}

func checkTyped(field, typed, derived string) error {
	typed = strings.ToLower(strings.TrimSpace(typed))
	if typed == "" || typed == strings.ToLower(derived) {
		return nil
	}
	return sharederrors.NewRuleViolationError(string(RuleIDRB14), fmt.Sprintf("%s does not match the deploy run data", field)).At(field)
}

func ApplyRunToTrigger(in TriggerRollbackInput, current, previous DeployRunRef) (TriggerRollbackInput, error) {
	if strings.TrimSpace(current.CommitSHA) == "" || strings.TrimSpace(previous.CommitSHA) == "" {
		return in, sharederrors.NewRuleViolationError(string(RuleIDRB15), MsgRunWithoutCommit)
	}
	for _, c := range [][3]string{
		{"serviceName", in.ServiceName, current.ServiceName},
		{"abortedSha", in.AbortedSHA, current.CommitSHA},
		{"targetSha", in.TargetSHA, previous.CommitSHA},
	} {
		if err := checkTyped(c[0], c[1], c[2]); err != nil {
			return in, err
		}
	}
	in.ServiceName, in.AbortedSHA, in.TargetSHA = current.ServiceName, current.CommitSHA, previous.CommitSHA
	in.ImageDigest = previous.ImageDigest
	if strings.TrimSpace(in.RolloutID) == "" {
		in.RolloutID = current.ServiceName
	}
	return in, nil
}

func ApplyRunToPreflight(in PreflightInput, current DeployRunRef) (PreflightInput, error) {
	if strings.TrimSpace(current.CommitSHA) == "" {
		return in, sharederrors.NewRuleViolationError(string(RuleIDRB15), MsgRunWithoutCommit)
	}
	for _, c := range [][3]string{
		{"serviceName", in.ServiceName, current.ServiceName},
		{"targetSha", in.TargetSHA, current.CommitSHA},
	} {
		if err := checkTyped(c[0], c[1], c[2]); err != nil {
			return in, err
		}
	}
	in.ServiceName, in.TargetSHA = current.ServiceName, current.CommitSHA
	return in, nil
}

func BuildTargetPreview(current DeployRunRef, previous DeployRunRef, found bool) RollbackTargetPreview {
	out := RollbackTargetPreview{DeployRunID: current.RunID, ServiceName: current.ServiceName, Environment: current.Environment, Current: current}
	switch {
	case !found:
		out.Reason = TargetUnavailableNoRun
	case strings.TrimSpace(previous.CommitSHA) == "" || strings.TrimSpace(current.CommitSHA) == "":
		out.Target, out.Reason = &previous, TargetUnavailableNoSHA
	default:
		out.Target, out.CanRollBack = &previous, true
	}
	return out
}

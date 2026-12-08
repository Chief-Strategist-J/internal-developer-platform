/*
ALGORITHM & ARCHITECTURE BLUEPRINT: AUTOMATED ROLLBACK INGRESS SCHEMA VALIDATION (V.3 role 03, DC-100, DM-03)

1. Purpose:
   - Strictly validates and normalizes inbound API inputs before dispatching to domain logic.
   - Enforces closed sets, bounded lengths, and canonical public_id format.
2. Invariants:
   - Rejects invalid or missing inputs; never coerces invalid shapes.
   - Zero inline comments below this header.
*/

package contracts

import (
	"fmt"
	"regexp"
	"strings"

	sharederrors "internal-developer-platform/src/shared/errors"
)

var (
	publicIDRegex    = regexp.MustCompile(`^rbevt_[0-9a-f]{24,32}$`)
	serviceNameRegex = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,126}[a-z0-9]?$`)
	shaRegex         = regexp.MustCompile(`^[a-f0-9]{7,64}$`)
)

func ValidatePublicID(raw string) (string, error) {
	id := strings.TrimSpace(raw)
	if !publicIDRegex.MatchString(id) {
		return "", sharederrors.NewValidationError("invalid rollback publicId", sharederrors.ProblemFieldError{
			Pointer: "#/publicId", Detail: "must match ^rbevt_[0-9a-f]{24,32}$", Rule: "DC-20",
		})
	}
	return id, nil
}

func NormalizeServiceName(raw string) (string, error) {
	svc := strings.ToLower(strings.TrimSpace(raw))
	if !serviceNameRegex.MatchString(svc) {
		return "", sharederrors.NewValidationError("invalid serviceName", sharederrors.ProblemFieldError{
			Pointer: "#/serviceName", Detail: "must be lowercase alphanumeric/hyphen identifier", Rule: "DC-101",
		})
	}
	return svc, nil
}

func normalizeSHA(raw, pointer string) (string, error) {
	sha := strings.ToLower(strings.TrimSpace(raw))
	if !shaRegex.MatchString(sha) {
		return "", sharederrors.NewValidationError("invalid git SHA", sharederrors.ProblemFieldError{
			Pointer: pointer, Detail: "must be 7-64 lowercase hex characters", Rule: "DC-100",
		})
	}
	return sha, nil
}

func ValidatePreflightInput(in PreflightInput) (PreflightInput, error) {
	svc, err := NormalizeServiceName(in.ServiceName)
	if err != nil {
		return in, err
	}
	sha, err := normalizeSHA(in.TargetSHA, "#/targetSha")
	if err != nil {
		return in, err
	}
	in.ServiceName = svc
	in.TargetSHA = sha
	return in, nil
}

func ValidateSignalInput(in SignalInput) (SignalInput, error) {
	svc, err := NormalizeServiceName(in.ServiceName)
	if err != nil {
		return in, err
	}
	csha, err := normalizeSHA(in.CanarySHA, "#/canarySha")
	if err != nil {
		return in, err
	}
	ssha, err := normalizeSHA(in.StableSHA, "#/stableSha")
	if err != nil {
		return in, err
	}
	if strings.TrimSpace(in.RolloutID) == "" {
		return in, sharederrors.NewValidationError("rolloutId is required")
	}
	if in.SampleSize < 0 || in.CanaryErrorRatio < 0 || in.CanaryErrorRatio > 1 || in.StableErrorRatio < 0 || in.StableErrorRatio > 1 {
		return in, sharederrors.NewValidationError("signal ratios must be in [0,1] and sampleSize >= 0")
	}
	in.ServiceName = svc
	in.RolloutID = strings.TrimSpace(in.RolloutID)
	in.CanarySHA = csha
	in.StableSHA = ssha
	return in, nil
}

func ValidateTriggerRollbackInput(in TriggerRollbackInput) (TriggerRollbackInput, error) {
	svc, err := NormalizeServiceName(in.ServiceName)
	if err != nil {
		return in, err
	}
	aborted, err := normalizeSHA(in.AbortedSHA, "#/abortedSha")
	if err != nil {
		return in, err
	}
	target, err := normalizeSHA(in.TargetSHA, "#/targetSha")
	if err != nil {
		return in, err
	}
	if strings.TrimSpace(in.RolloutID) == "" || strings.TrimSpace(in.Reason) == "" {
		return in, sharederrors.NewValidationError("rolloutId and reason are required")
	}
	if in.Mode != RollbackModeCanaryAbort && in.Mode != RollbackModePostPromotion {
		return in, sharederrors.NewValidationError(fmt.Sprintf("unsupported rollback mode %q", in.Mode))
	}
	in.ServiceName = svc
	in.RolloutID = strings.TrimSpace(in.RolloutID)
	in.AbortedSHA = aborted
	in.TargetSHA = target
	in.Reason = strings.TrimSpace(in.Reason)
	return in, nil
}

func ValidateReconcileGitInput(in ReconcileGitInput) (ReconcileGitInput, error) {
	pub, err := ValidatePublicID(in.PublicID)
	if err != nil {
		return in, err
	}
	merged, err := normalizeSHA(in.MergedSHA, "#/mergedSha")
	if err != nil {
		return in, err
	}
	synced, err := normalizeSHA(in.ArgoCDSyncedSHA, "#/argocdSyncedSha")
	if err != nil {
		return in, err
	}
	if strings.TrimSpace(in.RevertPRURL) == "" {
		return in, sharederrors.NewValidationError("revertPrUrl is required")
	}
	in.PublicID = pub
	in.MergedSHA = merged
	in.ArgoCDSyncedSHA = synced
	in.RevertPRURL = strings.TrimSpace(in.RevertPRURL)
	return in, nil
}

func ValidateResetBreakerInput(in ResetBreakerInput) (ResetBreakerInput, error) {
	svc, err := NormalizeServiceName(in.ServiceName)
	if err != nil {
		return in, err
	}
	if strings.TrimSpace(in.ApprovedBy) == "" || strings.TrimSpace(in.RootCause) == "" {
		return in, sharederrors.NewValidationError("approvedBy and rootCause are required")
	}
	in.ServiceName = svc
	in.ApprovedBy = strings.TrimSpace(in.ApprovedBy)
	in.RootCause = strings.TrimSpace(in.RootCause)
	return in, nil
}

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
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"

	sharederrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/kernel"
)

type systemClock struct{}

func (systemClock) Now() time.Time { return time.Now().UTC() }

func DefaultClock() kernel.Clock { return systemClock{} }

func WaitContext(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

var (
	publicIDRegex    = regexp.MustCompile(`^rbevt_[0-9a-f]{24,32}$`)
	serviceNameRegex = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,126}[a-z0-9]?$`)
	shaRegex         = regexp.MustCompile(`^[a-f0-9]{7,64}$`)
	labelValueRegex  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,252}$`)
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

func normalizeLabelValue(raw, pointer string) (string, error) {
	v := strings.TrimSpace(raw)
	if !labelValueRegex.MatchString(v) {
		return "", sharederrors.NewValidationError("invalid identifier", sharederrors.ProblemFieldError{
			Pointer: pointer, Detail: "must be an alphanumeric identifier of letters, digits, '.', '_' or '-'", Rule: "DC-101",
		})
	}
	return v, nil
}

func normalizeOptionalLabel(raw, pointer string) (string, error) {
	if strings.TrimSpace(raw) == "" {
		return "", nil
	}
	return normalizeLabelValue(raw, pointer)
}

func normalizeFeatureFlags(raw []string) ([]string, error) {
	seen := make(map[string]struct{}, len(raw))
	out := make([]string, 0, len(raw))
	for _, flag := range raw {
		key, err := normalizeLabelValue(flag, "#/featureFlags")
		if err != nil {
			return nil, err
		}
		if _, dup := seen[key]; !dup {
			seen[key] = struct{}{}
			out = append(out, key)
		}
	}
	return out, nil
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

func normalizeSignalIdentifiers(in SignalInput) (string, string, error) {
	rollout, err := normalizeLabelValue(in.RolloutID, "#/rolloutId")
	if err != nil {
		return "", "", err
	}
	dependency, err := normalizeOptionalLabel(in.Dependency, "#/dependency")
	return rollout, dependency, err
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
	rollout, dependency, err := normalizeSignalIdentifiers(in)
	if err != nil {
		return in, err
	}
	if in.SampleSize < 0 || in.CanaryErrorRatio < 0 || in.CanaryErrorRatio > 1 || in.StableErrorRatio < 0 || in.StableErrorRatio > 1 {
		return in, sharederrors.NewValidationError("signal ratios must be in [0,1] and sampleSize >= 0").At("canaryErrorRatio", "stableErrorRatio", "sampleSize")
	}
	in.ServiceName = svc
	in.RolloutID = rollout
	in.Dependency = dependency
	in.CanarySHA = csha
	in.StableSHA = ssha
	return in, nil
}

func normalizeTriggerIdentifiers(in TriggerRollbackInput) (TriggerRollbackInput, error) {
	var err error
	if in.ServiceName, err = NormalizeServiceName(in.ServiceName); err != nil {
		return in, err
	}
	if in.AbortedSHA, err = normalizeSHA(in.AbortedSHA, "#/abortedSha"); err != nil {
		return in, err
	}
	if in.TargetSHA, err = normalizeSHA(in.TargetSHA, "#/targetSha"); err != nil {
		return in, err
	}
	in.RolloutID, err = normalizeLabelValue(in.RolloutID, "#/rolloutId")
	return in, err
}

func ValidateTriggerRollbackInput(in TriggerRollbackInput) (TriggerRollbackInput, error) {
	in, err := normalizeTriggerIdentifiers(in)
	if err != nil {
		return in, err
	}
	if strings.TrimSpace(in.Reason) == "" {
		return in, sharederrors.NewValidationError("reason is required").At("reason")
	}
	if in.Mode != RollbackModeCanaryAbort && in.Mode != RollbackModePostPromotion {
		return in, sharederrors.NewValidationError(fmt.Sprintf("unsupported rollback mode %q", in.Mode)).At("mode")
	}
	in.Reason = strings.TrimSpace(in.Reason)
	return normalizeForensicAndFlagInputs(in)
}

var forensicArtifactSuffix = map[ForensicArtifact]string{
	ForensicArtifactLogs:     "logs.txt",
	ForensicArtifactTraces:   "traces.json",
	ForensicArtifactProfiles: "cpu.pprof",
	ForensicArtifactHeapDump: "heap.pprof",
}

func ForensicObjectKey(tenantID, publicID string, artifact ForensicArtifact) (string, error) {
	tenant, err := normalizeLabelValue(tenantID, "#/tenantId")
	if err != nil {
		return "", err
	}
	id, err := ValidatePublicID(publicID)
	if err != nil {
		return "", err
	}
	suffix, ok := forensicArtifactSuffix[artifact]
	if !ok {
		return "", sharederrors.NewValidationError(fmt.Sprintf("unsupported forensic artifact %q", artifact))
	}
	return strings.Join([]string{"tenants", tenant, "rollbacks", id, suffix}, "/"), nil
}

func normalizeForensicAndFlagInputs(in TriggerRollbackInput) (TriggerRollbackInput, error) {
	in.HeapDumpApprovedBy = strings.TrimSpace(in.HeapDumpApprovedBy)
	if in.HeapDumpApprovedBy != "" && !in.QuarantinePod {
		return in, sharederrors.NewValidationError("heapDumpApprovedBy requires quarantinePod: a heap dump is only captured with the forensic pod", sharederrors.ProblemFieldError{
			Pointer: "#/heapDumpApprovedBy", Detail: "set quarantinePod to true", Rule: "RB-10",
		})
	}
	flags, err := normalizeFeatureFlags(in.FeatureFlags)
	in.FeatureFlags = flags
	return in, err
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
		return in, sharederrors.NewValidationError("revertPrUrl is required").At("revertPrUrl")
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
		return in, sharederrors.NewValidationError("approvedBy and rootCause are required").At("approvedBy", "rootCause")
	}
	in.ServiceName = svc
	in.ApprovedBy = strings.TrimSpace(in.ApprovedBy)
	in.RootCause = strings.TrimSpace(in.RootCause)
	return in, nil
}

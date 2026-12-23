/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ENVIRONMENT MANAGEMENT DOMAIN RULES (V.3 role 07)

 1. Role:
    - Pure, stateless invariant enforcement for EM-01 through EM-15 and EC-E01 through EC-E15:
    region subset validation, opaque project ID generation, tenant quota, adoption audit,
    posture baseline verification, cross-env flow rules, preview TTL bounds, promotion gates,
    emergency break-glass path, PAM access bounds, and dynamic config resolution with hardcoding checks.
 2. Invariants:
    - Zero I/O, zero time.Now(), zero inline comments below this header, <= 30 lines per function.
*/
package rules

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"internal-developer-platform/src/features/environment-management/internal/contracts"
)

var (
	ErrRegionNotAllowed       = errors.New("region not allowed for environment class")
	ErrQuotaExceeded          = errors.New("tenant quota exceeded for environment class")
	ErrRequesterForbidden     = errors.New("requester not permitted by environment class approver rules")
	ErrAdoptionFolderDeny     = errors.New("adopted project must reside under an allowed folder")
	ErrInvalidFlowKind        = errors.New("cross-environment flow kind forbidden between classes")
	ErrFlowExpiryRequired     = errors.New("cross-environment flow requires positive TTL")
	ErrFlowScopeRequired      = errors.New("cross-environment flow requires services, methods, and identities")
	ErrTTLBeyondMax           = errors.New("preview TTL exceeds class ttl_max")
	ErrPromotionSourceDeny    = errors.New("source environment type not in target promotion_from")
	ErrPromotionTenantDeny    = errors.New("promotion requires matching tenant and app")
	ErrPromotionDigestOnly    = errors.New("promotion requires immutable sha256 digest")
	ErrPromotionSoakNotMet    = errors.New("artifact soak duration below cfg.promo.soak")
	ErrPromotionAttestFail    = errors.New("artifact attestation invalid for target environment class")
	ErrPromotionVulnBlock     = errors.New("open PRIO-0/1 vulnerabilities without approved exception")
	ErrPromotionFreeze        = errors.New("change freeze active; emergency path with two break-glass approvals required")
	ErrApproverSameAsReq      = errors.New("approver cannot be the same as requester")
	ErrPlanHashMismatch       = errors.New("approval plan_hash does not match promotion plan_hash")
	ErrAccessDurationBounds   = errors.New("access request duration must be positive and bounded")
	ErrUnresolvedTemplate     = errors.New("unresolved configuration placeholder")
	ErrCrossEnvHardcoding     = errors.New("configuration contains literal referencing another environment without active flow")
	ErrRetentionRequired      = errors.New("retention decision required before retirement")
	ErrBillingAccountRequired = errors.New("active tenant billing account required before project provisioning")
	ErrAccessNotPending       = errors.New("access request is not pending approval")
	ErrAccessSelfApproval     = errors.New("access request approver cannot be same as requester")
	ErrDataClassRegionDeny    = errors.New("data classification restricted from requested region")
)

func ValidateDataClassesForRegions(dataClasses []string, regions []string) error {
	for _, dc := range dataClasses {
		low := strings.ToLower(strings.TrimSpace(dc))
		if low == "eu-pii" || low == "gdpr" || low == "sovereign-eu" {
			if !allRegionsHavePrefix(regions, "europe-") {
				return fmt.Errorf("%w: %s requires europe-* region", ErrDataClassRegionDeny, dc)
			}
		}
		if low == "fedramp" || low == "itar" || low == "us-sovereign" {
			if !allRegionsHavePrefix(regions, "us-") {
				return fmt.Errorf("%w: %s requires us-* region", ErrDataClassRegionDeny, dc)
			}
		}
	}
	return nil
}

func allRegionsHavePrefix(regions []string, prefix string) bool {
	for _, r := range regions {
		if !strings.HasPrefix(strings.ToLower(strings.TrimSpace(r)), prefix) {
			return false
		}
	}
	return true
}

func ValidateRegionsSubset(requested []string, allowed []string) error {
	if len(requested) == 0 {
		return ErrRegionNotAllowed
	}
	for _, r := range requested {
		if !slices.Contains(allowed, r) {
			return fmt.Errorf("%w: %s", ErrRegionNotAllowed, r)
		}
	}
	return nil
}

func GenerateOpaqueProjectID(prefix string) (string, error) {
	buf := make([]byte, 6)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	cleanPrefix := strings.ToLower(strings.TrimSpace(prefix))
	if cleanPrefix == "" {
		cleanPrefix = "env"
	}
	if len(cleanPrefix) > 12 {
		cleanPrefix = cleanPrefix[:12]
	}
	id := fmt.Sprintf("%s-%s", cleanPrefix, hex.EncodeToString(buf))
	if len(id) > 30 {
		id = id[:30]
	}
	return id, nil
}

func ValidateTenantQuota(activeCount int, classQuota int, defaultQuota int) error {
	limit := classQuota
	if limit <= 0 {
		limit = defaultQuota
	}
	if limit > 0 && activeCount >= limit {
		return fmt.Errorf("%w: active=%d limit=%d", ErrQuotaExceeded, activeCount, limit)
	}
	return nil
}

func ValidateRequesterAllowed(requesterRoles []string, requiredRoles []string) error {
	if len(requiredRoles) == 0 || len(requesterRoles) == 0 {
		return nil
	}
	for _, role := range requesterRoles {
		if slices.Contains(requiredRoles, role) {
			return nil
		}
	}
	return ErrRequesterForbidden
}

func EvaluateAdoptionAudit(in contracts.AdoptionAuditInput, expectedFolder string) ([]string, error) {
	if expectedFolder != "" && in.ParentFolderID != "" && in.ParentFolderID != expectedFolder {
		if len(in.AllowedFolders) == 0 || !slices.Contains(in.AllowedFolders, in.ParentFolderID) {
			return nil, ErrAdoptionFolderDeny
		}
	}
	findings := make([]string, 0)
	findings = appendTaggedFindings(findings, "iam:direct_user:", in.DirectUserBindings)
	findings = appendTaggedFindings(findings, "iam:primitive_role:", in.PrimitiveRoleBindings)
	findings = appendTaggedFindings(findings, "iam:external_principal:", in.ExternalPrincipals)
	findings = appendTaggedFindings(findings, "iam:sa_key:", in.ServiceAccountKeys)
	if in.DefaultSAHasEditor {
		findings = append(findings, "iam:default_sa_has_editor")
	}
	findings = appendTaggedFindings(findings, "resource:disallowed_region:", in.DisallowedRegions)
	findings = appendTaggedFindings(findings, "resource:public_endpoint:", in.PublicEndpoints)
	findings = appendTaggedFindings(findings, "resource:public_bucket:", in.PublicBuckets)
	findings = appendTaggedFindings(findings, "resource:external_ip:", in.ExternalIPs)
	if strings.TrimSpace(in.ExistingPerimeter) != "" {
		findings = append(findings, "network:existing_perimeter_conflict:"+strings.TrimSpace(in.ExistingPerimeter))
	}
	if in.ExpectedBillingID != "" && in.BillingAccountID != in.ExpectedBillingID {
		findings = append(findings, "billing:account_mismatch")
	}
	if in.HasExistingTFState {
		findings = append(findings, "terraform:existing_state_conflict")
	}
	return findings, nil
}

func appendTaggedFindings(dst []string, tag string, items []string) []string {
	for _, item := range items {
		dst = append(dst, tag+item)
	}
	return dst
}

func EvaluatePostureBaseline(in contracts.PostureCheckInput) []string {
	violations := make([]string, 0)
	if !in.ProjectExists {
		violations = append(violations, "project_missing")
	}
	if !in.BillingLinked {
		violations = append(violations, "billing_not_linked")
	}
	for _, api := range in.RequiredAPIs {
		if !slices.Contains(in.EnabledAPIs, api) {
			violations = append(violations, "api_disabled:"+api)
		}
	}
	if !in.OrgPoliciesValid {
		violations = append(violations, "org_policy_mismatch")
	}
	if !in.DenyPoliciesValid {
		violations = append(violations, "deny_policy_missing")
	}
	if !in.SharedVPCAttached || in.HasExternalIPs {
		violations = append(violations, "network_isolation_failed")
	}
	if !in.PerimeterEnforced {
		violations = append(violations, "perimeter_not_enforced")
	}
	if !in.AuditSinksActive {
		violations = append(violations, "audit_sink_inactive")
	}
	return violations
}

func ValidateFlowCreation(sourceClass, targetClass string, req contracts.CreateFlowRequest) error {
	if req.TTLSeconds <= 0 {
		return ErrFlowExpiryRequired
	}
	if len(req.Services) == 0 || len(req.Methods) == 0 || len(req.Identities) == 0 {
		return ErrFlowScopeRequired
	}
	if strings.EqualFold(sourceClass, "nonprod") && strings.EqualFold(targetClass, "prod") && req.Kind != contracts.FlowKindPromotion {
		return fmt.Errorf("%w: nonprod to prod only allows promotion", ErrInvalidFlowKind)
	}
	if strings.EqualFold(sourceClass, "prod") && strings.EqualFold(targetClass, "nonprod") && req.Kind == contracts.FlowKindReadOnlyData {
		return fmt.Errorf("%w: prod to nonprod data flow forbidden", ErrInvalidFlowKind)
	}
	if req.Kind == contracts.FlowKindReplication && !strings.EqualFold(sourceClass, targetClass) {
		return fmt.Errorf("%w: replication restricted to same environment class", ErrInvalidFlowKind)
	}
	return nil
}

func RenderFlowControls(flow contracts.CrossEnvFlow, perimeterID string) []string {
	return []string{
		fmt.Sprintf("perimeter:%s:%s:%s", perimeterID, flow.Direction, strings.Join(flow.Services, ",")),
		fmt.Sprintf("iam:%s:%s:exp=%s", flow.TargetEnv, strings.Join(flow.Identities, ","), flow.ExpiresAt.UTC().Format(time.RFC3339)),
		fmt.Sprintf("mesh:%s->%s:%s", flow.SourceEnv, flow.TargetEnv, strings.Join(flow.Methods, ",")),
	}
}

func ClampPreviewTTL(requestedSeconds int64, classTTLMax *int64) (int64, error) {
	if requestedSeconds <= 0 {
		return 0, ErrTTLBeyondMax
	}
	if classTTLMax != nil && requestedSeconds > *classTTLMax {
		return *classTTLMax, nil
	}
	return requestedSeconds, nil
}

func ValidatePreviewExtension(preview contracts.EphemeralPreview, additionalSeconds int64, classTTLMax *int64) (time.Time, error) {
	if additionalSeconds <= 0 {
		return time.Time{}, ErrTTLBeyondMax
	}
	nextReap := preview.ReapAt.Add(time.Duration(additionalSeconds) * time.Second)
	if classTTLMax != nil {
		maxReap := preview.CreatedAt.Add(time.Duration(*classTTLMax) * time.Second)
		if nextReap.After(maxReap) {
			return time.Time{}, ErrTTLBeyondMax
		}
	}
	return nextReap, nil
}

func ValidatePromotionCreation(sourceEnv, targetEnv contracts.Environment, sourceType string, targetType contracts.EnvironmentType, req contracts.CreatePromotionRequest) error {
	if sourceEnv.TenantRef != targetEnv.TenantRef || sourceEnv.AppRef != targetEnv.AppRef {
		return ErrPromotionTenantDeny
	}
	if !strings.HasPrefix(req.Digest, "sha256:") || len(req.Digest) < 16 {
		return ErrPromotionDigestOnly
	}
	if !slices.Contains(targetType.PromotionFrom, sourceType) {
		return fmt.Errorf("%w: %s", ErrPromotionSourceDeny, sourceType)
	}
	return validatePromotionGates(req)
}

func validatePromotionGates(req contracts.CreatePromotionRequest) error {
	if req.FreezeActive && !req.Emergency {
		return ErrPromotionFreeze
	}
	if req.Emergency {
		if strings.TrimSpace(req.IncidentLink) == "" || len(req.BreakGlassApprovers) < 2 {
			return ErrPromotionFreeze
		}
		if strings.EqualFold(req.BreakGlassApprovers[0], req.BreakGlassApprovers[1]) {
			return ErrPromotionFreeze
		}
		return nil
	}
	if req.VulnBlockingCount > 0 {
		return ErrPromotionVulnBlock
	}
	return nil
}

func ValidatePromotionSoakAndAttestation(req contracts.CreatePromotionRequest, minSoakSeconds int64) error {
	if req.Emergency {
		return nil
	}
	if minSoakSeconds > 0 && req.SoakSeconds < minSoakSeconds {
		return ErrPromotionSoakNotMet
	}
	if !req.AttestationValid {
		return ErrPromotionAttestFail
	}
	return nil
}

func ValidatePromotionApproval(promo contracts.Promotion, req contracts.ApprovePromotionRequest, allowedRoles []string) error {
	if strings.EqualFold(promo.Requester, req.Approver) {
		return ErrApproverSameAsReq
	}
	if promo.PlanHash != req.PlanHash {
		return ErrPlanHashMismatch
	}
	if len(allowedRoles) > 0 && req.ApproverRole != "" && !slices.Contains(allowedRoles, req.ApproverRole) {
		return ErrRequesterForbidden
	}
	return nil
}

func ValidateAccessRequest(req contracts.CreateAccessRequest, maxSeconds int64) error {
	if req.DurationSeconds <= 0 || (maxSeconds > 0 && req.DurationSeconds > maxSeconds) {
		return ErrAccessDurationBounds
	}
	return nil
}

func IsFreezeWindowActive(windows []contracts.FreezeWindow, now time.Time) bool {
	for _, w := range windows {
		if !w.StartAt.IsZero() && !w.EndAt.IsZero() && !now.Before(w.StartAt) && !now.After(w.EndAt) {
			return true
		}
	}
	return false
}

func ValidateRetireRequest(class contracts.EnvironmentClass, decision string) error {
	if class.TTLMaxSeconds == nil && strings.TrimSpace(decision) == "" {
		return ErrRetentionRequired
	}
	return nil
}

func ResolveAndGuardConfig(env contracts.Environment, req contracts.ConfigRenderRequest, otherEnvLiterals []string, allowedFlowTargets []string) (contracts.ConfigRenderResult, error) {
	merged := make(map[string]string)
	for _, layer := range []map[string]string{req.TemplateDefaults, req.ClassValues, req.TypeValues, req.EnvValues} {
		mergeLayer(merged, layer)
	}
	mergeFilteredOverrides(merged, req.AppOverrides)
	if err := guardMergedConfigValues(merged, otherEnvLiterals, allowedFlowTargets); err != nil {
		return contracts.ConfigRenderResult{}, err
	}
	secretRefs := map[string]string{
		"secret_store_path": fmt.Sprintf("projects/%s/secrets/env-%s", env.ProjectIDs[env.Regions[0]], env.EnvUID),
	}
	return contracts.ConfigRenderResult{EnvUID: env.EnvUID, AppRef: req.AppRef, Digest: req.Digest, ResolvedValues: merged, SecretRefs: secretRefs}, nil
}

func guardMergedConfigValues(merged map[string]string, otherEnvLiterals []string, allowedFlowTargets []string) error {
	for k, v := range merged {
		if strings.Contains(v, "{{") || strings.Contains(v, "${") {
			return fmt.Errorf("%w: key=%s", ErrUnresolvedTemplate, k)
		}
		if matchesProtectedLiteral(v, otherEnvLiterals, allowedFlowTargets) {
			return fmt.Errorf("%w: key=%s", ErrCrossEnvHardcoding, k)
		}
	}
	return nil
}

func mergeLayer(dst map[string]string, src map[string]string) {
	for k, v := range src {
		dst[k] = v
	}
}

func mergeFilteredOverrides(dst map[string]string, overrides map[string]string) {
	for k, v := range overrides {
		if strings.EqualFold(k, "identity") || strings.EqualFold(k, "endpoints") || strings.EqualFold(k, "project_id") {
			continue
		}
		dst[k] = v
	}
}

func matchesProtectedLiteral(val string, literals []string, allowed []string) bool {
	for _, lit := range literals {
		if lit == "" || !strings.Contains(val, lit) {
			continue
		}
		if !slices.Contains(allowed, lit) {
			return true
		}
	}
	return false
}

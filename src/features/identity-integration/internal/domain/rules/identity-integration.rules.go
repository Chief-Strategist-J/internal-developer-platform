/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IDENTITY DOMAIN RULES (V.3 role 04, ID-01..ID-15)

 1. Role:
    - Pure, zero-IO validators and calculators for OIDC claims, PKCE S256,
    group-to-role computation, partial-roster reconciliation guard, CI trust, and MFA step-up.
 2. Invariants:
    - Zero OTel/HTTP/DB imports; zero inline comments below header.
*/
package rules

import (
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"sort"
	"strings"
	"time"

	"internal-developer-platform/src/features/identity-integration/internal/contracts"
	"internal-developer-platform/src/shared/errors"
)

func ComputePKCES256Challenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func validateOIDCIssuerAndAudience(claims contracts.OIDCTokenClaims, issuer contracts.IdentityIssuer) error {
	if strings.TrimSpace(claims.Issuer) != strings.TrimSpace(issuer.IssuerURL) {
		return errors.NewUnauthorizedError("ID-05 violation: token issuer mismatch")
	}
	if strings.TrimSpace(claims.Subject) == "" {
		return errors.NewUnauthorizedError("ID-02 violation: token subject missing")
	}
	audOk := false
	for _, a := range claims.Audiences {
		if a == issuer.ClientID {
			audOk = true
			break
		}
	}
	if !audOk {
		return errors.NewUnauthorizedError("ID-05 violation: audience mismatch")
	}
	if len(claims.Audiences) > 1 && claims.AZP != issuer.ClientID {
		return errors.NewUnauthorizedError("ID-05 violation: azp must match client ID for multi-audience token")
	}
	return nil
}

func validateOIDCAlgorithm(claims contracts.OIDCTokenClaims, issuer contracts.IdentityIssuer) error {
	algUpper := strings.ToUpper(strings.TrimSpace(claims.Alg))
	if algUpper == "" || algUpper == "NONE" || strings.HasPrefix(algUpper, "HS") {
		return errors.NewUnauthorizedError("ID-05 violation: insecure JWT algorithm rejected")
	}
	for _, allowed := range issuer.AllowedAlgs {
		if strings.EqualFold(allowed, claims.Alg) {
			return nil
		}
	}
	return errors.NewUnauthorizedError("ID-05 violation: signing algorithm not in issuer allowlist")
}

func ValidateOIDCTokenClaims(claims contracts.OIDCTokenClaims, issuer contracts.IdentityIssuer, expectedNonce string, skew time.Duration, now time.Time) error {
	if err := ValidateOIDCRefreshedClaims(claims, issuer, skew, now); err != nil {
		return err
	}
	if expectedNonce == "" || claims.Nonce != expectedNonce {
		return errors.NewUnauthorizedError("ID-05 violation: nonce mismatch")
	}
	return nil
}

// ValidateOIDCRefreshedClaims skips the nonce: a refreshed ID token answers no authorize request.
func ValidateOIDCRefreshedClaims(claims contracts.OIDCTokenClaims, issuer contracts.IdentityIssuer, skew time.Duration, now time.Time) error {
	if err := validateOIDCIssuerAndAudience(claims, issuer); err != nil {
		return err
	}
	if err := validateOIDCAlgorithm(claims, issuer); err != nil {
		return err
	}
	if !claims.ExpiresAt.After(now.Add(-skew)) {
		return errors.NewUnauthorizedError("ID-05 violation: token expired")
	}
	if !claims.NotBefore.IsZero() && claims.NotBefore.After(now.Add(skew)) {
		return errors.NewUnauthorizedError("ID-05 violation: token not yet valid")
	}
	return nil
}

func ValidateLogoutSignalClaims(sig contracts.SignalEvent, issuer contracts.IdentityIssuer, maxAge time.Duration, now time.Time) error {
	if strings.TrimSpace(sig.Issuer) != strings.TrimSpace(issuer.IssuerURL) {
		return errors.NewValidationError("ID-14 violation: logout/CAEP signal issuer mismatch")
	}
	if sig.Audience != issuer.ClientID {
		return errors.NewValidationError("ID-14 violation: signal audience mismatch")
	}
	algUpper := strings.ToUpper(strings.TrimSpace(sig.Alg))
	if algUpper == "" || algUpper == "NONE" || strings.HasPrefix(algUpper, "HS") {
		return errors.NewValidationError("ID-14 violation: insecure signal algorithm")
	}
	if sig.EventType == "backchannel_logout" && sig.Nonce != "" {
		return errors.NewValidationError("ID-14 violation: back-channel logout token must not contain nonce")
	}
	if strings.TrimSpace(sig.Subject) == "" && strings.TrimSpace(sig.SessionID) == "" {
		return errors.NewValidationError("ID-14 violation: signal missing sub and sid")
	}
	if sig.IssuedAt.IsZero() {
		return errors.NewValidationError("ID-14 violation: security signal missing iat")
	}
	if now.Sub(sig.IssuedAt) > maxAge {
		return errors.NewValidationError("ID-14 violation: stale security signal rejected")
	}
	return nil
}

func IsPhishingResistantMFA(amr []string) bool {
	for _, method := range amr {
		m := strings.ToLower(strings.TrimSpace(method))
		if m == "hwk" || m == "fido2" || m == "webauthn" || m == "passkey" || m == "smartcard" {
			return true
		}
	}
	return false
}

func ValidateGroupMappingRule(m contracts.GroupRoleMapping) error {
	if strings.TrimSpace(m.GroupID) == "" || strings.TrimSpace(m.RoleName) == "" || strings.TrimSpace(m.Scope) == "" {
		return errors.NewValidationError("ID-08 violation: groupId, roleName, and scope are required").At("groupId", "roleName", "scope")
	}
	lowerRole := strings.ToLower(m.RoleName)
	if strings.Contains(lowerRole, "prod-write") || strings.Contains(lowerRole, "prod_admin") || strings.Contains(lowerRole, "prod-admin") {
		return errors.NewValidationError("ID-09 violation: direct prod write roles forbidden in group mappings; use PAM JIT")
	}
	return nil
}

func ComputeDesiredRoles(userGroups []string, mappings []contracts.GroupRoleMapping) []string {
	groupSet := make(map[string]bool, len(userGroups))
	for _, g := range userGroups {
		groupSet[g] = true
	}
	roleSet := make(map[string]bool)
	for _, m := range mappings {
		if m.Status == "APPROVED" && groupSet[m.GroupID] {
			roleSet[m.RoleName] = true
		}
	}
	out := make([]string, 0, len(roleSet))
	for r := range roleSet {
		out = append(out, r)
	}
	sort.Strings(out)
	return out
}

func ValidateReconciliationRatio(currentCount, previousCount int, minRatio float64) error {
	if previousCount <= 0 || minRatio <= 0 {
		return nil
	}
	ratio := float64(currentCount) / float64(previousCount)
	if ratio < minRatio {
		return errors.NewValidationError("ID-07 violation: reconciliation roster ratio below cfg.recon.min_ratio; halting mass suspension")
	}
	return nil
}

func ValidateCITrustRule(trust contracts.CITrustPolicy, ref string) error {
	if strings.TrimSpace(trust.OwnerIDCondition) == "" || strings.TrimSpace(trust.RepositoryID) == "" {
		return errors.NewValidationError("ID-01 violation: immutable repositoryId and ownerIdCondition required")
	}
	if strings.Contains(strings.ToLower(ref), "pull_request") && strings.Contains(strings.ToLower(ref), "fork") {
		return errors.NewForbiddenError("EC-I11 violation: forked pull requests are denied CI federation")
	}
	return nil
}

func GenerateCITrustTerraformHCL(trust contracts.CITrustPolicy, identityProjectID string) (string, error) {
	if strings.TrimSpace(trust.OwnerIDCondition) == "" {
		return "", errors.NewValidationError("ID-01 violation: attribute_condition required for Terraform WIF provider")
	}
	repoID := strings.TrimSpace(trust.ResolvedRepoID)
	if repoID == "" {
		repoID = strings.TrimSpace(trust.RepositoryID)
	}
	if repoID == "" {
		return "", errors.NewValidationError("ID-10 violation: immutable repository_id required for Terraform IAM binding")
	}
	proj := strings.TrimSpace(identityProjectID)
	if proj == "" {
		proj = "platform-identity-prod"
	}
	return fmt.Sprintf(
		"resource \"google_iam_workload_identity_pool_provider\" \"ci_%s\" {\n  project = %q\n  attribute_condition = %q\n}\n\nresource \"google_service_account_iam_member\" \"ci_deployer_%s_%s\" {\n  role   = \"roles/iam.workloadIdentityUser\"\n  member = \"principalSet://iam.googleapis.com/projects/%s/locations/global/workloadIdentityPools/ci-pool/attribute.repository_id/%s\"\n}\n",
		trust.ServiceName, proj, trust.OwnerIDCondition, trust.ServiceName, trust.Environment, proj, repoID,
	), nil
}

// EarnsPortalToken requires an approved user and a code exchange bound to a state.
func EarnsPortalToken(req contracts.OIDCCallbackRequest, user contracts.IdentityUser) bool {
	return user.Status == contracts.UserStatusActive && req.State != "" && req.Code != ""
}

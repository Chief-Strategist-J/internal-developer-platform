/*
ALGORITHM & ARCHITECTURE BLUEPRINT: TEMPLATE PUBLISHING GATE RULES (§3, P0-01..P0-07)

 1. Role:
    - Evaluates all §3 publishing gates deterministically before a TemplateVersion enters ACTIVE:
      signed tag + allowed platform key, platform & security review, clean secret scan & clean repo URL,
      allowlisted unsafe features, symlink/traversal containment, non-overlapping add-on paths (E-14),
      pinned policy SHA parity, fixture coverage, Golden Path compliance, and sandbox CI pass.
 2. Invariants:
    - Pure domain logic: zero I/O, zero time.Now(), <= 30 lines and <= 5 params per function.
    - Zero comments below the package declaration.
*/
package rules

import (
	"fmt"
	"path/filepath"
	"strings"

	"internal-developer-platform/src/features/service-templates/internal/contracts"
)

func EvaluatePublishGates(tpl contracts.TemplateVersion, cfg contracts.ServiceTemplatesPolicyConfig) error {
	if err := cfg.Validate(); err != nil {
		return err
	}
	if err := validateSigningAndReviews(tpl, cfg); err != nil {
		return err
	}
	if err := validateTemplateHygiene(tpl, cfg); err != nil {
		return err
	}
	return validateVerificationGates(tpl, cfg)
}

func validateSigningAndReviews(tpl contracts.TemplateVersion, cfg contracts.ServiceTemplatesPolicyConfig) error {
	if tpl.TagSignature == "" || tpl.SignedByKeyID == "" {
		return contracts.NewDomainError(contracts.DomainErrRuleViolated, "ST-PUB-01", "template tag must carry a cryptographic signature and signing key id")
	}
	if !containsString(cfg.AllowedSigningKeyIDs, tpl.SignedByKeyID) {
		return contracts.NewDomainError(contracts.DomainErrForbidden, "ST-PUB-02", "template tag signing key is not in allowed platform key set")
	}
	if !tpl.ReviewedByPlatform || !tpl.ReviewedBySecurity {
		return contracts.NewDomainError(contracts.DomainErrRuleViolated, "ST-PUB-03", "template publish requires both platform and security review approvals")
	}
	if !containsString(cfg.AllowedRuntimes, tpl.Runtime) {
		return contracts.NewDomainError(contracts.DomainErrRuleViolated, "ST-PUB-04", "template runtime is not an approved D-LANG runtime")
	}
	return nil
}

func validateTemplateHygiene(tpl contracts.TemplateVersion, cfg contracts.ServiceTemplatesPolicyConfig) error {
	if !tpl.SecretScanClean || hasEmbeddedCredentials(tpl.RepoURL) {
		return contracts.NewDomainError(contracts.DomainErrRuleViolated, "ST-PUB-05", "template failed secret scan or contains embedded credentials in repo URL")
	}
	for _, feat := range tpl.RequestedUnsafe {
		if !containsString(cfg.AllowedUnsafeFeatures, feat) {
			return contracts.NewDomainError(contracts.DomainErrRuleViolated, "ST-PUB-06", fmt.Sprintf("unsafe template engine feature %q is not allowlisted", feat))
		}
	}
	if err := ValidateOutputPathContainment(tpl.TemplateFiles, cfg); err != nil {
		return err
	}
	return validateDisjointOwnedPaths(tpl.OwnedPaths, tpl.PeerTemplatePaths)
}

func validateVerificationGates(tpl contracts.TemplateVersion, cfg contracts.ServiceTemplatesPolicyConfig) error {
	if len(tpl.Fixtures) == 0 {
		return contracts.NewDomainError(contracts.DomainErrRuleViolated, "ST-PUB-07", "template must declare fixture answer sets for verification")
	}
	if tpl.PolicySHA != cfg.RequiredPolicySHA {
		return contracts.NewDomainError(contracts.DomainErrRuleViolated, "ST-PUB-08", "template policy SHA does not match cluster enforced policy SHA")
	}
	if err := EvaluateGoldenPathCompliance(tpl.Variant, tpl.GoldenPathEvidence); err != nil {
		return err
	}
	if !tpl.SandboxBuildPassed {
		return contracts.NewDomainError(contracts.DomainErrRuleViolated, "ST-PUB-09", "rendered template fixtures failed sandbox CI build, test, or attestation")
	}
	return nil
}

func validateDisjointOwnedPaths(owned []string, peerPaths []string) error {
	for _, p := range owned {
		cleanP := filepath.ToSlash(filepath.Clean(p))
		for _, peer := range peerPaths {
			cleanPeer := filepath.ToSlash(filepath.Clean(peer))
			if pathsOverlap(cleanP, cleanPeer) {
				return contracts.NewDomainError(contracts.DomainErrConflict, "ST-PUB-10", fmt.Sprintf("owned path %q overlaps peer template path %q", cleanP, cleanPeer))
			}
		}
	}
	return nil
}

func pathsOverlap(a string, b string) bool {
	if a == b {
		return true
	}
	return strings.HasPrefix(a, strings.TrimSuffix(b, "/")+"/") || strings.HasPrefix(b, strings.TrimSuffix(a, "/")+"/")
}

func hasEmbeddedCredentials(rawURL string) bool {
	lower := strings.ToLower(rawURL)
	if strings.Contains(lower, "@") && strings.Contains(lower, "://") && strings.Contains(strings.SplitN(lower, "@", 2)[0], ":") {
		idx := strings.Index(lower, "://")
		userInfo := lower[idx+3 : strings.Index(lower, "@")]
		if strings.Contains(userInfo, ":") {
			return true
		}
	}
	markers := []string{"token=", "password=", "secret=", "ghp_", "glpat-", "akia"}
	for _, m := range markers {
		if strings.Contains(lower, m) {
			return true
		}
	}
	return false
}

func containsString(slice []string, target string) bool {
	for _, s := range slice {
		if s == target {
			return true
		}
	}
	return false
}

/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IMAGE SECURITY REGISTRY DOMAIN RULES (G-11, BL-03, AP-72)

 1. Role:
    - Pure domain validation, SSRF-safe host checks, If-Match parsing, and merge-patch transition rules
    for container registries.
 2. Invariants:
    - Pure Go only: no context, os, time.Now, uuid.New, or I/O imports.
    - Every function <= 30 non-blank lines; <= 5 parameters; zero inline comments below this header.
*/
package rules

import (
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"internal-developer-platform/src/features/image-security/internal/contracts"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

var (
	registryNameRe = regexp.MustCompile(`^[a-z][a-z0-9-]{1,62}$`)
	registryIDRe   = regexp.MustCompile(`^reg_[0-9a-f]{26}$`)
	imageIDRe      = regexp.MustCompile(`^img_[0-9a-f]{26}$`)
	appIDFilterRe  = regexp.MustCompile(`^app_[0-9a-f]{26}$`)
	digestFilterRe = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
)

func IsValidRegistryID(id string) bool {
	return registryIDRe.MatchString(strings.TrimSpace(id))
}

func IsValidImageID(id string) bool {
	return imageIDRe.MatchString(strings.TrimSpace(id))
}

func IsValidAppID(id string) bool {
	return appIDFilterRe.MatchString(strings.TrimSpace(id))
}

func IsValidDigest(digest string) bool {
	return digestFilterRe.MatchString(strings.TrimSpace(digest))
}

func IsValidRegistryType(t contracts.RegistryType) bool {
	switch t {
	case contracts.RegistryTypeDockerHub, contracts.RegistryTypeGHCR, contracts.RegistryTypeECR,
		contracts.RegistryTypeArtifactRegistry, contracts.RegistryTypeACR,
		contracts.RegistryTypeHarbor, contracts.RegistryTypeGenericV2:
		return true
	default:
		return false
	}
}

func IsValidRegistryAuthType(a contracts.RegistryAuthType) bool {
	switch a {
	case contracts.RegistryAuthAnonymous, contracts.RegistryAuthBasic,
		contracts.RegistryAuthToken, contracts.RegistryAuthCloudIAM:
		return true
	default:
		return false
	}
}

func ValidateCreateRegistry(req contracts.CreateRegistryRequest, allowLoopback bool, allowedHosts []string) error {
	if !registryNameRe.MatchString(req.Name) {
		return sharedErrors.NewValidationError("name must match ^[a-z][a-z0-9-]{1,62}$").At("name")
	}
	if !IsValidRegistryType(req.Type) {
		return sharedErrors.NewValidationError("type must be a supported registry provider").At("type")
	}
	if err := ValidateRegistryURL(req.URL, allowLoopback, allowedHosts); err != nil {
		return err
	}
	if len(strings.TrimSpace(req.Namespace)) > 255 {
		return sharedErrors.NewValidationError("namespace exceeds 255 characters").At("namespace")
	}
	if !IsValidRegistryAuthType(req.AuthType) {
		return sharedErrors.NewValidationError("authType is invalid").At("authType")
	}
	return ValidateRegistryCredentials(req.AuthType, req.Credentials, req.CredentialRef, false)
}

func ValidateRegistryCredentials(auth contracts.RegistryAuthType, creds *contracts.RegistryCredentials, ref string, isPatch bool) error {
	if auth == contracts.RegistryAuthAnonymous {
		if creds != nil {
			return sharedErrors.NewValidationError("credentials must not be supplied for ANONYMOUS authType").At("credentials")
		}
		return nil
	}
	if creds != nil {
		if strings.TrimSpace(creds.Secret) == "" || len(creds.Secret) > 8192 {
			return sharedErrors.NewValidationError("credentials.secret must be between 1 and 8192 characters").At("credentials/secret")
		}
		if auth == contracts.RegistryAuthBasic && strings.TrimSpace(creds.Username) == "" {
			return sharedErrors.NewValidationError("credentials.username is required for BASIC authType").At("credentials/username")
		}
		return nil
	}
	if !isPatch && strings.TrimSpace(ref) == "" && auth != contracts.RegistryAuthCloudIAM {
		return sharedErrors.NewValidationError("credentials or credentialRef is required for authenticated registries").At("credentials", "credentialRef")
	}
	return nil
}

func ValidateRegistryURL(raw string, allowLoopback bool, allowedHosts []string) error {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || len(trimmed) > 512 {
		return sharedErrors.NewValidationError("url must be between 1 and 512 characters").At("url")
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || parsed.Host == "" || parsed.User != nil {
		return sharedErrors.NewValidationError("url must be a valid registry URL without embedded userinfo").At("url")
	}
	return validateRegistryHostAndScheme(parsed, allowLoopback, allowedHosts)
}

func validateRegistryHostAndScheme(parsed *url.URL, allowLoopback bool, allowedHosts []string) error {
	host := strings.ToLower(parsed.Hostname())
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "https" && !(allowLoopback && scheme == "http" && isLoopbackHost(host)) {
		return sharedErrors.NewValidationError("url must use https").At("url")
	}
	if isBlockedRegistryHost(host, allowLoopback) {
		return sharedErrors.NewValidationError("url host points to a blocked internal or metadata address").At("url")
	}
	if len(allowedHosts) > 0 && !hostMatchesAllowlist(host, allowedHosts) {
		return sharedErrors.NewValidationError("url host is not in allowed_registry_hosts").At("url")
	}
	return nil
}

func isLoopbackHost(host string) bool {
	if host == "localhost" {
		return true
	}
	addr, err := netip.ParseAddr(host)
	return err == nil && addr.IsLoopback()
}

func isBlockedRegistryHost(host string, allowLoopback bool) bool {
	if host == "" || strings.HasSuffix(host, ".internal") || host == "metadata.google.internal" {
		return true
	}
	if allowLoopback && isLoopbackHost(host) {
		return false
	}
	if host == "localhost" {
		return true
	}
	addr, err := netip.ParseAddr(host)
	if err != nil {
		return false
	}
	return addr.IsLoopback() || addr.IsPrivate() || addr.IsLinkLocalUnicast() || addr.IsLinkLocalMulticast() || addr.IsUnspecified()
}

func hostMatchesAllowlist(host string, allowed []string) bool {
	for _, entry := range allowed {
		norm := strings.ToLower(strings.TrimSpace(entry))
		if norm == "" {
			continue
		}
		if host == norm || (strings.HasPrefix(norm, "*.") && strings.HasSuffix(host, norm[1:])) {
			return true
		}
	}
	return false
}

func ParseIfMatchVersion(raw string) (int64, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return 0, sharedErrors.NewPreconditionRequiredError("If-Match header with quoted resource version is required")
	}
	unquoted := strings.Trim(strings.TrimPrefix(trimmed, "W/"), "\"")
	v, err := strconv.ParseInt(unquoted, 10, 64)
	if err != nil || v < 1 {
		return 0, sharedErrors.NewPreconditionFailedError("If-Match must contain a valid positive integer ETag version")
	}
	return v, nil
}

func HasRegistryPatchField(req contracts.UpdateRegistryRequest) bool {
	return req.Name != nil || req.URL != nil || req.Namespace != nil ||
		req.AuthType != nil || req.Credentials != nil || req.CredentialRef != nil ||
		req.IsDefault != nil || req.Disabled != nil
}

func ApplyRegistryPatch(cur contracts.Registry, req contracts.UpdateRegistryRequest, allowLoopback bool, allowedHosts []string) (contracts.Registry, bool, error) {
	if !HasRegistryPatchField(req) {
		return cur, false, sharedErrors.NewValidationError("at least one field must be provided")
	}
	next, endpointChanged := copyPatchValues(cur, req)
	if err := validatePatchedRegistry(next, req, allowLoopback, allowedHosts); err != nil {
		return cur, false, err
	}
	applyPatchedStatus(&next, cur.Status, req.Disabled, endpointChanged)
	return next, endpointChanged, nil
}

func copyPatchValues(cur contracts.Registry, req contracts.UpdateRegistryRequest) (contracts.Registry, bool) {
	next := cur
	changed := false
	if req.Name != nil {
		next.Name = *req.Name
	}
	if req.URL != nil {
		next.URL, changed = strings.TrimSpace(*req.URL), true
	}
	if req.Namespace != nil {
		next.Namespace = strings.TrimSpace(*req.Namespace)
	}
	if req.AuthType != nil {
		next.AuthType, changed = *req.AuthType, true
	}
	if req.CredentialRef != nil {
		next.CredentialRef, changed = strings.TrimSpace(*req.CredentialRef), true
	}
	if req.IsDefault != nil {
		next.IsDefault = *req.IsDefault
	}
	return next, changed
}

func validatePatchedRegistry(next contracts.Registry, req contracts.UpdateRegistryRequest, allowLoopback bool, allowedHosts []string) error {
	if !registryNameRe.MatchString(next.Name) {
		return sharedErrors.NewValidationError("name must match ^[a-z][a-z0-9-]{1,62}$").At("name")
	}
	if err := ValidateRegistryURL(next.URL, allowLoopback, allowedHosts); err != nil {
		return err
	}
	if !IsValidRegistryAuthType(next.AuthType) {
		return sharedErrors.NewValidationError("authType is invalid").At("authType")
	}
	return ValidateRegistryCredentials(next.AuthType, req.Credentials, next.CredentialRef, true)
}

func applyPatchedStatus(next *contracts.Registry, prior contracts.RegistryStatus, disabled *bool, endpointChanged bool) {
	if next.AuthType == contracts.RegistryAuthAnonymous {
		next.HasCredentials = false
		next.CredentialRef = ""
	}
	switch {
	case disabled != nil && *disabled:
		next.Status = contracts.RegistryStatusDisabled
	case endpointChanged:
		next.Status = contracts.RegistryStatusUnverified
	case disabled != nil && !*disabled && prior == contracts.RegistryStatusDisabled:
		next.Status = contracts.RegistryStatusUnverified
	}
}

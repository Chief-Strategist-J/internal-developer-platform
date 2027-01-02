/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SERVICE CATALOG DOMAIN & SSL RULES (G-11, BL-03)

 1. Role:
    - Pure domain validation for custom hostnames, ports, ETag If-Match parsing, merge-patch updates,
    domain verification transitions, and TLS certificate issuance/renewal rules.
 2. Invariants:
    - Pure Go only; zero time.Now, os, or I/O imports.
    - Every function <= 30 non-blank lines; <= 5 parameters; zero inline comments below this header.
*/
package rules

import (
	"regexp"
	"strconv"
	"strings"
	"time"

	catalogContracts "internal-developer-platform/src/features/service-catalog/internal/contracts"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

var (
	domainAppIDRe = regexp.MustCompile(`^app_[0-9a-f]{26}$`)
	domainIDRe    = regexp.MustCompile(`^dom_[0-9a-f]{26}$`)
	domainEnvRe   = regexp.MustCompile(`^[a-z][a-z0-9-]{1,30}$`)
	domainHostRe  = regexp.MustCompile(`^(\*\.)?([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$`)
)

func IsValidAppID(id string) bool    { return domainAppIDRe.MatchString(strings.TrimSpace(id)) }
func IsValidDomainID(id string) bool { return domainIDRe.MatchString(strings.TrimSpace(id)) }

func ParseIfMatchVersion(raw string) (int64, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return 0, sharedErrors.NewPreconditionRequiredError("If-Match header with quoted version is required")
	}
	v, err := strconv.ParseInt(strings.Trim(strings.TrimPrefix(trimmed, "W/"), "\""), 10, 64)
	if err != nil || v < 1 {
		return 0, sharedErrors.NewPreconditionFailedError("If-Match must contain a valid positive integer ETag version")
	}
	return v, nil
}

func ValidateCreateDomain(appID string, req catalogContracts.CreateDomainRequest) error {
	if !IsValidAppID(appID) {
		return sharedErrors.NewValidationError("appId must match ^app_[0-9a-f]{26}$").At("appId")
	}
	host := strings.ToLower(strings.TrimSpace(req.Hostname))
	if len(host) > 253 || !domainHostRe.MatchString(host) {
		return sharedErrors.NewValidationError("hostname must be a valid DNS hostname").At("hostname")
	}
	if !domainEnvRe.MatchString(strings.TrimSpace(req.Environment)) {
		return sharedErrors.NewValidationError("environment must match ^[a-z][a-z0-9-]{1,30}$").At("environment")
	}
	if req.TargetPort < 1 || req.TargetPort > 65535 {
		return sharedErrors.NewValidationError("targetPort must be between 1 and 65535").At("targetPort")
	}
	return nil
}

func ApplyDomainPatch(cur catalogContracts.AppDomain, req catalogContracts.UpdateDomainRequest) (catalogContracts.AppDomain, error) {
	if req.TargetPort == nil && req.Primary == nil && req.RedirectToHTTPS == nil {
		return cur, sharedErrors.NewValidationError("at least one field must be provided")
	}
	next := cur
	if req.TargetPort != nil {
		if *req.TargetPort < 1 || *req.TargetPort > 65535 {
			return cur, sharedErrors.NewValidationError("targetPort must be between 1 and 65535").At("targetPort")
		}
		next.TargetPort = *req.TargetPort
	}
	if req.Primary != nil {
		next.Primary = *req.Primary
	}
	if req.RedirectToHTTPS != nil {
		next.RedirectToHTTPS = *req.RedirectToHTTPS
	}
	return next, nil
}

func ValidateIssueCertRequest(dom catalogContracts.AppDomain, req catalogContracts.IssueCertificateRequest) error {
	if dom.Status != "VERIFIED" && dom.Status != "ACTIVE" {
		return sharedErrors.NewRuleViolationError("DOMAIN_NOT_VERIFIED", "domain ownership must be verified before issuing a certificate")
	}
	switch req.Issuer {
	case "LETS_ENCRYPT":
		if req.Challenge != "" && req.Challenge != "HTTP_01" && req.Challenge != "DNS_01" {
			return sharedErrors.NewValidationError("challenge must be HTTP_01 or DNS_01").At("challenge")
		}
		return nil
	case "CUSTOM":
		if strings.TrimSpace(req.CustomCertificateRef) == "" {
			return sharedErrors.NewValidationError("customCertificateRef is required for CUSTOM issuer").At("customCertificateRef")
		}
		return nil
	default:
		return sharedErrors.NewValidationError("issuer must be LETS_ENCRYPT or CUSTOM").At("issuer")
	}
}

func CanRenewCertificate(cert catalogContracts.Certificate, now time.Time, windowDays int, force bool) error {
	if cert.Status == "NONE" || cert.Status == "REVOKED" {
		return sharedErrors.NewRuleViolationError("CERT_NOT_RENEWABLE", "certificate has not been issued or is revoked")
	}
	if force || cert.NotAfter == nil || windowDays <= 0 {
		return nil
	}
	cutoff := cert.NotAfter.Add(-time.Duration(windowDays) * 24 * time.Hour)
	if now.Before(cutoff) {
		return sharedErrors.NewRuleViolationError("CERT_OUTSIDE_RENEWAL_WINDOW", "certificate is not yet inside its renewal window; pass force=true to override").At("force")
	}
	return nil
}

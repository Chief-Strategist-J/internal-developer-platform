package rules

import (
	"net/netip"
	"regexp"
	"slices"
	"strings"
	"unicode"

	contracts "internal-developer-platform/src/features/service-catalog/internal/contracts"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

const (
	DNSProviderRoute53   = "ROUTE53"
	DNSProviderCloudDNS  = "CLOUD_DNS"
	DNSProviderTerraform = "TERRAFORM"

	OwnershipPlatform  = "PLATFORM"
	OwnershipTerraform = "TERRAFORM"

	RecordPending       = "PENDING"
	RecordApplied       = "APPLIED"
	RecordFailed        = "FAILED"
	RecordDeletePending = "DELETE_PENDING"
	RecordUnconfirmed   = "PENDING_CONFIRMATION"

	recordTypeA     = "A"
	recordTypeAAAA  = "AAAA"
	recordTypeCNAME = "CNAME"
	recordTypeTXT   = "TXT"

	maxDNSNameLength  = 253
	maxDNSValueLength = 4096
	maxDNSTTL         = 2147483647
)

var (
	dnsZoneRefRe  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,252}$`)
	dnsNameRe     = regexp.MustCompile(`^(\*\.)?([a-z0-9_]([a-z0-9_-]{0,61}[a-z0-9_])?\.)+[a-z]{2,63}$`)
	gatewayIDRe   = regexp.MustCompile(`^mgw_[0-9a-f]{26}$`)
	recordIDRe    = regexp.MustCompile(`^dnsr_[0-9a-f]{26}$`)
	connectionRef = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)
)

func invalid(message string) error { return sharedErrors.NewValidationError(message) }

func IsValidRecordID(id string) bool { return recordIDRe.MatchString(id) }

func ValidateGatewayID(id string) error {
	if !gatewayIDRe.MatchString(id) {
		return invalid("gatewayId must match ^mgw_[0-9a-f]{26}$")
	}
	return nil
}

func ValidateDNSBinding(provider, zoneRef, connectionID string) error {
	if !slices.Contains([]string{DNSProviderRoute53, DNSProviderCloudDNS, DNSProviderTerraform}, provider) {
		return invalid("dnsProvider must be ROUTE53, CLOUD_DNS or TERRAFORM")
	}
	if !dnsZoneRefRe.MatchString(zoneRef) {
		return invalid("dnsZoneRef must be a hosted zone id or managed zone name")
	}
	if provider == DNSProviderTerraform {
		if connectionID != "" {
			return invalid("cloudConnectionId is not used with TERRAFORM")
		}
		return nil
	}
	if !connectionRef.MatchString(connectionID) {
		return invalid("cloudConnectionId is required for " + provider)
	}
	return nil
}

func ValidateCreateNetworkDomain(req contracts.CreateNetworkDomainRequest) error {
	host := req.Hostname
	if len(host) > maxDNSNameLength || !domainHostRe.MatchString(host) {
		return invalid("hostname must be a valid lower-case DNS hostname")
	}
	if !domainEnvRe.MatchString(req.Environment) {
		return invalid("environment must match ^[a-z][a-z0-9-]{1,30}$")
	}
	if req.TargetPort < 1 || req.TargetPort > 65535 {
		return invalid("targetPort must be between 1 and 65535")
	}
	if req.AppID != "" && !IsValidAppID(req.AppID) {
		return invalid("appId must match ^app_[0-9a-f]{26}$")
	}
	return ValidateDNSBinding(req.DNSProvider, req.DNSZoneRef, req.CloudConnectionID)
}

func ApplyNetworkDomainPatch(cur contracts.NetworkDomain, req contracts.UpdateNetworkDomainRequest) (contracts.NetworkDomain, error) {
	if req == (contracts.UpdateNetworkDomainRequest{}) {
		return cur, invalid("at least one field must be provided")
	}
	next := cur
	patch(&next.TargetPort, req.TargetPort)
	patch(&next.DNSProvider, req.DNSProvider)
	patch(&next.DNSZoneRef, req.DNSZoneRef)
	patch(&next.CloudConnectionID, req.CloudConnectionID)
	patch(&next.Primary, req.Primary)
	patch(&next.RedirectToHTTPS, req.RedirectToHTTPS)
	if next.DNSProvider == DNSProviderTerraform && req.CloudConnectionID == nil {
		next.CloudConnectionID = ""
	}
	if next.TargetPort < 1 || next.TargetPort > 65535 {
		return cur, invalid("targetPort must be between 1 and 65535")
	}
	if BindingChanged(cur, next) {
		return next, ValidateDNSBinding(next.DNSProvider, next.DNSZoneRef, next.CloudConnectionID)
	}
	return next, nil
}

func patch[T any](dst *T, src *T) {
	if src != nil {
		*dst = *src
	}
}

func BindingChanged(a, b contracts.NetworkDomain) bool {
	return a.DNSProvider != b.DNSProvider || a.DNSZoneRef != b.DNSZoneRef || a.CloudConnectionID != b.CloudConnectionID
}

func ValidateRecord(hostname string, rec contracts.DNSRecord) error {
	base := strings.TrimPrefix(hostname, "*.")
	if len(rec.Name) > maxDNSNameLength || !dnsNameRe.MatchString(rec.Name) {
		return invalid("name must be a lower-case DNS name")
	}
	if rec.Name != hostname && !strings.HasSuffix(rec.Name, "."+base) && rec.Name != base {
		return sharedErrors.NewRuleViolationError("RECORD_OUTSIDE_DOMAIN", "record name must be the domain hostname or a name under it").At("name")
	}
	if rec.TTL < 1 || rec.TTL > maxDNSTTL {
		return invalid("ttl must be a positive number of seconds")
	}
	if len(rec.Values) == 0 || (rec.Type == recordTypeCNAME && len(rec.Values) != 1) {
		return invalid("values must hold at least one value, and exactly one for CNAME")
	}
	for _, value := range rec.Values {
		if !validRecordValue(rec.Type, value) {
			return invalid("values hold an entry that is not valid for record type " + rec.Type)
		}
	}
	return nil
}

func validRecordValue(recordType, value string) bool {
	if value == "" || len(value) > maxDNSValueLength || strings.ContainsFunc(value, unicode.IsControl) {
		return false
	}
	switch recordType {
	case recordTypeA, recordTypeAAAA:
		addr, err := netip.ParseAddr(value)
		return err == nil && addr.Is4() == (recordType == recordTypeA) && addr.Zone() == ""
	case recordTypeCNAME:
		return dnsNameRe.MatchString(strings.TrimSuffix(value, "."))
	case recordTypeTXT:
		return true
	}
	return false
}

func SettledState(desired contracts.DNSRecord, existing []contracts.DNSRecord) string {
	if len(existing) == 1 && existing[0].TTL == desired.TTL && SameValues(existing[0].Values, desired.Values) {
		return RecordApplied
	}
	return RecordPending
}

func OwnedAtProvider(prev contracts.DNSRecord) bool {
	return prev.State != RecordFailed && prev.Version > 1
}

func CanOverwrite(prev, desired contracts.DNSRecord, existing []contracts.DNSRecord) bool {
	if OwnedAtProvider(prev) || len(existing) == 0 {
		return true
	}
	return len(existing) == 1 && SameValues(existing[0].Values, desired.Values)
}

func SameValues(a, b []string) bool {
	return slices.Equal(slices.Sorted(slices.Values(a)), slices.Sorted(slices.Values(b)))
}

func RecordWritable(domain contracts.NetworkDomain, rec contracts.DNSRecord) error {
	if domain.DNSProvider == DNSProviderTerraform || rec.Ownership == OwnershipTerraform {
		return sharedErrors.NewConflictError("this record is owned by Terraform and changes only through Terraform")
	}
	if domain.DNSProvider == "" {
		return sharedErrors.NewConflictError("the domain has no DNS provider; set one first")
	}
	return nil
}

func CanAttachGateway(domain contracts.NetworkDomain, gatewayID string) error {
	if domain.Status != "VERIFIED" && domain.Status != "ACTIVE" {
		return sharedErrors.NewConflictError("domain ownership must be verified before it is attached to a gateway")
	}
	if domain.GatewayID != "" && domain.GatewayID != gatewayID {
		return sharedErrors.NewConflictError("domain is attached to another gateway; detach it first")
	}
	return nil
}

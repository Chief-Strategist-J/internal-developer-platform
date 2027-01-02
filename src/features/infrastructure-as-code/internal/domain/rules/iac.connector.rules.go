/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CLOUD CONNECTOR VALIDATION RULES (G-11, INT-003.15, INT-003.20)

 1. Role:
    - Per-provider field rules for creating and patching a cloud connection. Federation only for clouds; a secret reference only for HTTP.
 2. Invariants:
    - Values that become part of a provider URL are pattern-checked. Pure Go; every function <= 30 lines.
*/
package rules

import (
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"internal-developer-platform/src/features/infrastructure-as-code/internal/contracts"
	sharederrors "internal-developer-platform/src/shared/errors"
)

const guidPattern = `^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`

type fieldRule struct {
	name    string
	value   func(contracts.CreateCloudConnectionRequest) string
	pattern *regexp.Regexp
}

type providerRule struct {
	authType string
	regions  bool
	fields   []fieldRule
}

var guidRe = regexp.MustCompile(guidPattern)

var providerRules = map[string]providerRule{
	contracts.ProviderAWS: {authType: contracts.AuthWebIdentity, regions: true, fields: []fieldRule{
		{"accountId", func(r contracts.CreateCloudConnectionRequest) string { return r.AccountID }, regexp.MustCompile(`^\d{12}$`)},
		{"roleArn", func(r contracts.CreateCloudConnectionRequest) string { return r.RoleARN }, regexp.MustCompile(`^arn:aws:iam::\d{12}:role/[\w+=,.@/-]{1,512}$`)},
	}},
	contracts.ProviderGCP: {authType: contracts.AuthWorkloadID, regions: true, fields: []fieldRule{
		{"projectId", func(r contracts.CreateCloudConnectionRequest) string { return r.ProjectID }, regexp.MustCompile(`^[a-z][a-z0-9-]{4,28}[a-z0-9]$`)},
		{"serviceAccount", func(r contracts.CreateCloudConnectionRequest) string { return r.ServiceAccount }, regexp.MustCompile(`^[a-z][a-z0-9-]{4,28}[a-z0-9]@[a-z][a-z0-9-]{4,28}[a-z0-9]\.iam\.gserviceaccount\.com$`)},
		{"credentialReference", func(r contracts.CreateCloudConnectionRequest) string { return r.CredentialReference }, regexp.MustCompile(`^projects/\d+/locations/global/workloadIdentityPools/[a-z0-9-]+/providers/[a-z0-9-]+$`)},
	}},
	contracts.ProviderAzure: {authType: contracts.AuthWorkloadID, regions: true, fields: []fieldRule{
		{"azureTenantId", func(r contracts.CreateCloudConnectionRequest) string { return r.AzureTenantID }, guidRe},
		{"clientId", func(r contracts.CreateCloudConnectionRequest) string { return r.ClientID }, guidRe},
		{"subscriptionId", func(r contracts.CreateCloudConnectionRequest) string { return r.SubscriptionID }, guidRe},
	}},
	contracts.ProviderHTTP: {authType: contracts.AuthBearerToken, fields: []fieldRule{
		{"healthPath", func(r contracts.CreateCloudConnectionRequest) string { return r.HealthPath }, regexp.MustCompile(`^/[^\s#]{0,511}$`)},
		{"credentialReference", func(r contracts.CreateCloudConnectionRequest) string { return r.CredentialReference }, regexp.MustCompile("^" + contracts.ConnectorSecretPrefix + `[a-z0-9][a-z0-9-]{0,127}$`)},
	}},
}

func ValidateCreateCloudConnection(req contracts.CreateCloudConnectionRequest) error {
	if len(strings.TrimSpace(req.Name)) < contracts.ConnectionNameMin || len(req.Name) > contracts.ConnectionNameMax {
		return sharederrors.NewValidationError("name must be between 3 and 64 characters").At("name")
	}
	rule, ok := providerRules[req.Provider]
	if !ok {
		return sharederrors.NewValidationError("provider must be AWS, GCP, AZURE or HTTP").At("provider")
	}
	if req.AuthType != rule.authType {
		return sharederrors.NewValidationError(req.Provider + " connection requires authType " + rule.authType).At("authType")
	}
	if err := validateRegions(rule, req.DefaultRegion, req.AllowedRegions); err != nil {
		return err
	}
	return validateProviderFields(rule, req)
}

func validateRegions(rule providerRule, def string, allowed []string) error {
	if rule.regions && (def == "" || len(allowed) == 0) {
		return sharederrors.NewValidationError("defaultRegion and allowedRegions are required").At("defaultRegion", "allowedRegions")
	}
	if !rule.regions && (def != "" || len(allowed) > 0) {
		return sharederrors.NewValidationError("defaultRegion and allowedRegions must be empty for this provider").At("defaultRegion", "allowedRegions")
	}
	return nil
}

func validateProviderFields(rule providerRule, req contracts.CreateCloudConnectionRequest) error {
	for _, f := range rule.fields {
		if !f.pattern.MatchString(f.value(req)) {
			return sharederrors.NewValidationError(f.name + " is missing or has an invalid format").At(f.name)
		}
	}
	if req.Provider == contracts.ProviderHTTP {
		return validateBaseURL(req.BaseURL)
	}
	return nil
}

func validateBaseURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || len(raw) > contracts.ConnectorURLMax {
		return sharederrors.NewValidationError("baseUrl must be an https URL without credentials, query or fragment").At("baseUrl")
	}
	return nil
}

func ValidatePrivateRange(cur, next contracts.CloudConnection, outer, roles []string) error {
	moved := cur.AllowedPrivateCIDR != next.AllowedPrivateCIDR || cur.BaseURL != next.BaseURL || cur.HealthPath != next.HealthPath
	if next.AllowedPrivateCIDR == "" || !moved {
		return nil
	}
	if !slices.Contains(roles, contracts.RolePlatformAdmin) {
		return sharederrors.NewForbiddenError("only a platform administrator can set or retarget a private address range")
	}
	if next.Provider != contracts.ProviderHTTP || !PrivateRangeWithin(next.AllowedPrivateCIDR, outer) {
		return sharederrors.NewValidationError("allowedPrivateCidr must be an HTTP connection range inside the platform limit").At("allowedPrivateCidr")
	}
	return nil
}

func PrivateRangeWithin(cidr string, outer []string) bool {
	want, err := netip.ParsePrefix(cidr)
	if err != nil || want != want.Masked() {
		return false
	}
	return slices.ContainsFunc(outer, func(raw string) bool {
		limit, err := netip.ParsePrefix(raw)
		return err == nil && limit.Bits() <= want.Bits() && limit.Contains(want.Addr())
	})
}

type patchField struct {
	value    *string
	target   *string
	provider []string
}

func patchFields(next *contracts.CloudConnection, req contracts.UpdateCloudConnectionRequest) []patchField {
	return []patchField{
		{req.RoleARN, &next.RoleARN, []string{contracts.ProviderAWS}},
		{req.ExternalIDReference, &next.ExternalIDReference, nil},
		{req.ServiceAccount, &next.ServiceAccount, []string{contracts.ProviderGCP}},
		{req.CredentialReference, &next.CredentialReference, []string{contracts.ProviderGCP, contracts.ProviderHTTP}},
		{req.AzureTenantID, &next.AzureTenantID, []string{contracts.ProviderAzure}},
		{req.ClientID, &next.ClientID, []string{contracts.ProviderAzure}},
		{req.SubscriptionID, &next.SubscriptionID, []string{contracts.ProviderAzure}},
		{req.BaseURL, &next.BaseURL, []string{contracts.ProviderHTTP}},
		{req.HealthPath, &next.HealthPath, []string{contracts.ProviderHTTP}},
		{req.AllowedPrivateCIDR, &next.AllowedPrivateCIDR, []string{contracts.ProviderHTTP}},
	}
}

func ApplyCloudConnectionPatch(cur contracts.CloudConnection, req contracts.UpdateCloudConnectionRequest) (contracts.CloudConnection, error) {
	next := cur
	if req.Name != nil {
		next.Name = strings.TrimSpace(*req.Name)
	}
	if req.DefaultRegion != nil {
		next.DefaultRegion = strings.TrimSpace(*req.DefaultRegion)
	}
	if len(req.AllowedRegions) > 0 {
		next.AllowedRegions = req.AllowedRegions
	}
	changed, err := patchIdentity(&next, req)
	if err != nil {
		return cur, err
	}
	if err := validatePatched(next, changed); err != nil {
		return cur, err
	}
	return next, nil
}

func patchIdentity(next *contracts.CloudConnection, req contracts.UpdateCloudConnectionRequest) (bool, error) {
	changed := false
	for _, f := range patchFields(next, req) {
		if f.value == nil {
			continue
		}
		if !slices.Contains(f.provider, next.Provider) {
			return false, sharederrors.NewValidationError("a field of another provider cannot be set on a " + next.Provider + " connection")
		}
		*f.target, changed = *f.value, true
	}
	if changed {
		next.Status, next.Identity = contracts.ConnectionPendingValidation, nil
	}
	return changed, nil
}

func validatePatched(c contracts.CloudConnection, identityChanged bool) error {
	if !identityChanged {
		return validateRegions(providerRules[c.Provider], c.DefaultRegion, c.AllowedRegions)
	}
	return ValidateCreateCloudConnection(contracts.CreateCloudConnectionRequest{
		Name: c.Name, Provider: c.Provider, AuthType: c.AuthType, AccountID: c.AccountID, RoleARN: c.RoleARN,
		ProjectID: c.ProjectID, ServiceAccount: c.ServiceAccount, CredentialReference: c.CredentialReference,
		AzureTenantID: c.AzureTenantID, ClientID: c.ClientID, SubscriptionID: c.SubscriptionID,
		BaseURL: c.BaseURL, HealthPath: c.HealthPath, AllowedPrivateCIDR: c.AllowedPrivateCIDR, DefaultRegion: c.DefaultRegion, AllowedRegions: c.AllowedRegions,
	})
}

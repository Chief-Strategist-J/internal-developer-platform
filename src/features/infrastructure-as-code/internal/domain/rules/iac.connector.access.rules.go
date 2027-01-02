/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CONNECTOR ACCESS RULES (G-11, DM-13, INT-003.15, I-56)

 1. Role:
    - Who may approve a cloud connection, when one is usable, and which address an HTTP token may be sent to.
 2. Invariants:
    - A cloud connection is unusable until a platform administrator who neither created nor last changed its identity approves it.
    - A token is sent only to the origin it was first bound to, and only when its host is on the allowed list.
*/
package rules

import (
	"net/url"
	"slices"
	"strings"

	"internal-developer-platform/src/features/infrastructure-as-code/internal/contracts"
	sharederrors "internal-developer-platform/src/shared/errors"
)

func IsCloudProvider(provider string) bool {
	return provider == contracts.ProviderAWS || provider == contracts.ProviderGCP || provider == contracts.ProviderAzure
}

func RequirePlatformAdmin(roles []string) error {
	if !slices.Contains(roles, contracts.RolePlatformAdmin) {
		return sharederrors.NewForbiddenError("a platform administrator is required")
	}
	return nil
}

func RequireUsable(c contracts.CloudConnection) error {
	if IsCloudProvider(c.Provider) && c.ApprovedBy == "" {
		return sharederrors.NewForbiddenError("the connection awaits approval by a platform administrator")
	}
	return nil
}

func ValidateSession(c contracts.CloudConnection) error {
	if !IsCloudProvider(c.Provider) {
		return sharederrors.NewValidationError("only AWS, GCP and AZURE connections issue cloud sessions")
	}
	if err := RequireUsable(c); err != nil {
		return err
	}
	if c.Status != contracts.ConnectionConnected {
		return sharederrors.NewValidationError("the connection must be validated before it is used")
	}
	return nil
}

func ValidateApproval(c contracts.CloudConnection, approver string) error {
	if !IsCloudProvider(c.Provider) || c.Status == contracts.ConnectionDisconnected {
		return sharederrors.NewValidationError("only an active AWS, GCP or AZURE connection can be approved")
	}
	if approver == c.CreatedBy || approver == c.ChangedBy {
		return sharederrors.NewForbiddenError("the creator or last editor of a connection cannot approve it")
	}
	if c.ApprovedBy != "" {
		return sharederrors.NewConflictError("the connection is already approved")
	}
	return nil
}

func RecordIdentityChange(cur, next contracts.CloudConnection, actor string) contracts.CloudConnection {
	before := []string{cur.RoleARN, cur.ServiceAccount, cur.CredentialReference, cur.AzureTenantID, cur.ClientID, cur.SubscriptionID, cur.BaseURL}
	after := []string{next.RoleARN, next.ServiceAccount, next.CredentialReference, next.AzureTenantID, next.ClientID, next.SubscriptionID, next.BaseURL}
	if !slices.Equal(before, after) {
		next.ChangedBy, next.ApprovedBy, next.ApprovedAt = actor, "", nil
	}
	return next
}

func CheckExpectedVersion(current, want int64) error {
	if current != want {
		return sharederrors.NewPreconditionFailedError("If-Match version mismatch")
	}
	return nil
}

func NormalizeHost(raw string) (string, error) {
	host := strings.ToLower(strings.TrimSpace(raw))
	u, err := url.Parse("https://" + host)
	if err != nil || host == "" || len(host) > contracts.ConnectorHostMax || u.Host != host || strings.ContainsAny(host, "*%") {
		return "", sharederrors.NewValidationError("host must be a plain host or host:port, without scheme, path or wildcard").At("host")
	}
	return host, nil
}

func Origin(baseURL string) (string, error) {
	u, err := url.Parse(baseURL)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return "", sharederrors.NewValidationError("baseUrl must be an https URL").At("baseUrl")
	}
	return strings.ToLower(u.Host), nil
}

func CheckHostAllowed(origin string, allowed []contracts.AllowedHost) error {
	if !slices.ContainsFunc(allowed, func(h contracts.AllowedHost) bool { return h.Host == origin }) {
		return sharederrors.NewForbiddenError("the host " + origin + " is not on the platform's allowed list")
	}
	return nil
}

func CheckTokenBinding(origin, bound string) error {
	if bound != origin {
		return sharederrors.NewValidationError("this token was entered for another address; enter a new token")
	}
	return nil
}

func CheckStoredRange(c contracts.CloudConnection, outer []string) error {
	if c.AllowedPrivateCIDR != "" && !PrivateRangeWithin(c.AllowedPrivateCIDR, outer) {
		return sharederrors.NewValidationError("the private address range is no longer inside the platform limit")
	}
	return nil
}

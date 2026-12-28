package utils

import "github.com/google/uuid"

// TenantUUID keeps a UUID or empty tenant ID and maps a text ID from sign-in to one stable UUID.
func TenantUUID(tenantID string) string {
	if _, err := uuid.Parse(tenantID); err == nil || tenantID == "" {
		return tenantID
	}
	return uuid.NewSHA1(uuid.NameSpaceOID, []byte("idp:tenant:"+tenantID)).String()
}

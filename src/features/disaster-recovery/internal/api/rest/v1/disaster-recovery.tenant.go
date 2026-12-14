package restv1

import (
	"net/http"

	"github.com/google/uuid"

	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/utils"
)

// The disaster recovery tables key tenants by UUID while sign-in issues text IDs, so a text ID maps to one stable UUID.
func dbTenant(tenantID string) string {
	if _, err := uuid.Parse(tenantID); err == nil || tenantID == "" {
		return tenantID
	}
	return uuid.NewSHA1(uuid.NameSpaceOID, []byte("idp:tenant:"+tenantID)).String()
}

func ingress(r *http.Request) utils.IngressMetadata {
	meta := middleware.ExtractIngressMetadata(r)
	meta.TenantID = dbTenant(meta.TenantID)
	return meta
}

// claimTenant checks the tenant as the caller wrote it, then stores its database key.
func claimTenant(r *http.Request, claimed *string) error {
	raw := *claimed
	if raw == "" {
		raw = middleware.ExtractIngressMetadata(r).TenantID
	}
	if err := middleware.VerifyPrincipalMatch(r, raw); err != nil {
		return err
	}
	*claimed = dbTenant(raw)
	return nil
}

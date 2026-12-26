package restv1

import (
	"net/http"

	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/utils"
)

// The disaster recovery tables key tenants by UUID while sign-in issues text IDs.
func ingress(r *http.Request) utils.IngressMetadata {
	meta := middleware.ExtractIngressMetadata(r)
	meta.TenantID = utils.TenantUUID(meta.TenantID)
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
	*claimed = utils.TenantUUID(raw)
	return nil
}

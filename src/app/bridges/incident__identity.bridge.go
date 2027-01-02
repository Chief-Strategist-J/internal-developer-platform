/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INCIDENT MANAGEMENT <-> IDENTITY AND SECRETS BRIDGE (X-03, BR-INC-04, BR-ONC-01)

 1. Role:
    - Answers whether a token subject is an active member of the tenant and stores the on-call provider token.
 2. Invariants:
    - Root index imports only (X-05); zero retries (X-06); a provider error is returned, never "not a member".
    - Zero inline comments below header.
*/
package bridges

import (
	"context"
	"time"

	identityintegration "internal-developer-platform/src/features/identity-integration"
	secretsmanagement "internal-developer-platform/src/features/secrets-management"
)

type IncidentMemberBridge struct {
	identity *identityintegration.IdentityModule
}

func NewIncidentMemberBridge(identity *identityintegration.IdentityModule) IncidentMemberBridge {
	return IncidentMemberBridge{identity: identity}
}

func (b IncidentMemberBridge) IsActiveMember(ctx context.Context, tenantID, subject string) (bool, error) {
	members, err := b.identity.ActiveMembersBySubject(ctx, tenantID, []string{subject})
	return len(members) > 0, err
}

func NewIncidentSecretsBridge(secrets secretsmanagement.Secrets, hopTimeout time.Duration) *ObservabilitySecretsBridge {
	return &ObservabilitySecretsBridge{secrets: secrets, hopTimeout: hopTimeout, id: "incident-management-secrets-management",
		actor: "incident-management", subject: "idp-system/incident-management", prefix: "incident-management/"}
}

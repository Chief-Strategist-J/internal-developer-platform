/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CLOUD CONNECTOR VOCABULARY (V.3 role 04)

 1. Role:
    - Closed sets of providers and auth types, the secret path prefix a connection may reference, and the trust-setup view.
 2. Invariants:
    - Only secrets under ConnectorSecretPrefix may be referenced, so a connection can never send another secret to its base URL.
*/
package contracts

const (
	ProviderAWS   = "AWS"
	ProviderGCP   = "GCP"
	ProviderAzure = "AZURE"
	ProviderHTTP  = "HTTP"

	AuthWebIdentity = "WEB_IDENTITY_FEDERATION"
	AuthWorkloadID  = "WORKLOAD_IDENTITY_FEDERATION"
	AuthBearerToken = "BEARER_TOKEN"
	AuthAssumeRole  = "ASSUME_ROLE"

	RolePlatformAdmin = "PlatformAdmin"

	ConnectionPendingValidation = "PENDING_VALIDATION"
	ConnectionConnected         = "CONNECTED"
	ConnectionInvalid           = "INVALID"
	ConnectionDisconnected      = "DISCONNECTED"

	ConnectorSecretPrefix = "connectors/"

	PathCloudConnectionTrustSetup = "/api/v1/cloud-connections/trust-setup"
)

type TrustSetup struct {
	Provider string `json:"provider"`
	Issuer   string `json:"issuer"`
	Subject  string `json:"subject"`
	Audience string `json:"audience"`
}

type TrustSetupView struct {
	Providers               []TrustSetup `json:"providers"`
	HTTPAllowedPrivateCIDRs []string     `json:"httpAllowedPrivateCidrs"`
	SecretPathPrefix        string       `json:"secretPathPrefix"`
}

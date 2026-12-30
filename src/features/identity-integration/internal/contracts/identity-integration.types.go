/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IDENTITY INTEGRATION CONTRACTS (V.3 role 03)

 1. Role:
    - Strictly typed request, domain entity, and bridge models for identity-integration.
 2. Invariants:
    - Zero untyped maps or floats for money; zero inline comments below header.
*/
package contracts

import "time"

type UserStatus string

const (
	UserStatusPendingApproval UserStatus = "PENDING_APPROVAL"
	UserStatusActive          UserStatus = "ACTIVE"
	UserStatusSuspended       UserStatus = "SUSPENDED"
)

type IdentityIssuer struct {
	ID              string   `json:"id"`
	PublicID        string   `json:"publicId"`
	TenantID        string   `json:"tenantId"`
	IssuerURL       string   `json:"issuerUrl"`
	ClientID        string   `json:"clientId"`
	JWKSURI         string   `json:"jwksUri,omitempty"`
	AllowedAlgs     []string `json:"allowedAlgs"`
	MFARequiredProd bool     `json:"mfaRequiredProd"`
	ExternalParty   bool     `json:"externalParty"`
	Version         int64    `json:"version"`
}

type IdentityUser struct {
	ID             string     `json:"id"`
	PublicID       string     `json:"publicId"`
	TenantID       string     `json:"tenantId"`
	Issuer         string     `json:"issuer"`
	Subject        string     `json:"subject"`
	Email          string     `json:"email"`
	DisplayName    string     `json:"displayName"`
	Status         UserStatus `json:"status"`
	Groups         []string   `json:"groups"`
	Roles          []string   `json:"roles"`
	ApprovedBy     string     `json:"approvedBy,omitempty"`
	IdempotencyKey string     `json:"idempotencyKey,omitempty"`
	Version        int64      `json:"version"`
}

type IdentitySession struct {
	ID             string     `json:"id"`
	PublicID       string     `json:"publicId"`
	TenantID       string     `json:"tenantId"`
	UserID         string     `json:"userId"`
	Issuer         string     `json:"issuer"`
	Subject        string     `json:"subject"`
	ACR            string     `json:"acr"`
	AMR            []string   `json:"amr"`
	GroupsSnapshot []string   `json:"groupsSnapshot"`
	StepUpAt       *time.Time `json:"stepUpAt,omitempty"`
	RevokedAt      *time.Time `json:"revokedAt,omitempty"`
	RevokeReason   string     `json:"revokeReason,omitempty"`
	IDToken        string     `json:"-"`
	RefreshToken   string     `json:"-"`
	ExpiresAt      time.Time  `json:"expiresAt"`
	Version        int64      `json:"version"`
}

type GroupRoleMapping struct {
	ID         string `json:"id"`
	PublicID   string `json:"publicId"`
	TenantID   string `json:"tenantId"`
	GroupID    string `json:"groupId"`
	RoleName   string `json:"roleName"`
	Scope      string `json:"scope"`
	Status     string `json:"status"`
	ApprovedBy string `json:"approvedBy,omitempty"`
	CreatedBy  string `json:"createdBy,omitempty"`
	Version    int64  `json:"version"`
}

type CITrustPolicy struct {
	ID                string   `json:"id"`
	PublicID          string   `json:"publicId"`
	TenantID          string   `json:"tenantId"`
	ServiceName       string   `json:"serviceName"`
	Environment       string   `json:"environment"`
	RepositoryID      string   `json:"repositoryId"`
	ResolvedRepoID    string   `json:"resolvedRepoId,omitempty"`
	OwnerIDCondition  string   `json:"ownerIdCondition"`
	ProtectedRefs     []string `json:"protectedRefs"`
	Status            string   `json:"status"`
	ApprovedBy        string   `json:"approvedBy,omitempty"`
	TerraformStackHCL string   `json:"terraformStackHcl,omitempty"`
	PRRef             string   `json:"prRef,omitempty"`
	Version           int64    `json:"version"`
}

type WorkloadIdentityBinding struct {
	ID       string `json:"id"`
	PublicID string `json:"publicId"`
	TenantID string `json:"tenantId"`
	AppName  string `json:"appName"`
	EnvUID   string `json:"envUid"`
	K8sSA    string `json:"k8sSa"`
	GCPSA    string `json:"gcpSa"`
	SPIFFEID string `json:"spiffeId"`
	Version  int64  `json:"version"`
}

type IdentityAuditEvent struct {
	ID        string    `json:"id"`
	PublicID  string    `json:"publicId"`
	TenantID  string    `json:"tenantId"`
	ActorID   string    `json:"actorId"`
	EventType string    `json:"eventType"`
	TargetRef string    `json:"targetRef"`
	Detail    string    `json:"detail"`
	CreatedAt time.Time `json:"createdAt"`
}

type OIDCTokenClaims struct {
	RefreshToken string    `json:"-"`
	Issuer       string    `json:"iss"`
	Subject      string    `json:"sub"`
	Audiences    []string  `json:"aud"`
	AZP          string    `json:"azp"`
	Alg          string    `json:"alg"`
	Kid          string    `json:"kid"`
	Nonce        string    `json:"nonce"`
	ACR          string    `json:"acr"`
	AMR          []string  `json:"amr"`
	Email        string    `json:"email"`
	Groups       []string  `json:"groups"`
	ExpiresAt    time.Time `json:"exp"`
	IssuedAt     time.Time `json:"iat"`
	NotBefore    time.Time `json:"nbf"`
	RawToken     string    `json:"-"`
}

type SignalEvent struct {
	Issuer      string    `json:"iss"`
	Audience    string    `json:"aud"`
	Alg         string    `json:"alg"`
	Subject     string    `json:"sub"`
	SessionID   string    `json:"sid"`
	Nonce       string    `json:"nonce"`
	EventType   string    `json:"eventType"`
	IssuedAt    time.Time `json:"iat"`
	Source      string    `json:"source"`
	RawToken    string    `json:"rawToken,omitempty"`
	LogoutToken string    `json:"logout_token,omitempty"`
	Token       string    `json:"token,omitempty"`
}

type TokenExchangeRequest struct {
	TenantID          string `json:"tenantId"`
	SessionID         string `json:"sessionId"`
	AgentID           string `json:"agentId"`
	DelegatingSubject string `json:"delegatingSubject"`
	TargetAudience    string `json:"targetAudience"`
	RequestedTTLSec   int    `json:"requestedTtlSec"`
}

type TokenExchangeResult struct {
	AccessToken       string    `json:"accessToken"`
	TokenType         string    `json:"tokenType"`
	Audience          string    `json:"audience"`
	AgentID           string    `json:"agentId,omitempty"`
	DelegatingSubject string    `json:"delegatingSubject,omitempty"`
	ExpiresAt         time.Time `json:"expiresAt"`
}

type ReconciliationRoster struct {
	ActiveUsers []IdentityUser `json:"activeUsers"`
	LastCount   int            `json:"lastCount"`
}

// PrincipalID namespaces a provider subject by its issuer, so it cannot collide with another principal.
func PrincipalID(issuer, subject string) string {
	if subject == "" {
		return ""
	}
	return issuer + "|" + subject
}

type RevocationMarker struct {
	TenantID  string    `json:"tenantId"`
	MarkerKey string    `json:"markerKey"`
	Issuer    string    `json:"issuer"`
	Subject   string    `json:"subject"`
	SessionID string    `json:"sessionId"`
	Reason    string    `json:"reason"`
	IssuedAt  time.Time `json:"issuedAt"`
	ExpiresAt time.Time `json:"expiresAt"`
}

type OIDCAuthState struct {
	TenantID    string    `json:"tenantId"`
	StateToken  string    `json:"stateToken"`
	IssuerURL   string    `json:"issuerUrl"`
	Nonce       string    `json:"nonce"`
	RedirectURI string    `json:"redirectUri"`
	Consumed    bool      `json:"consumed"`
	ExpiresAt   time.Time `json:"expiresAt"`
}

type RevokeSubjectSessionsRequest struct {
	TenantID  string
	Issuer    string
	Subject   string
	Reason    string
	RevokedAt time.Time
}

type OIDCCodeExchangeRequest struct {
	IssuerURL    string
	ClientID     string
	Code         string
	RedirectURI  string
	PKCEVerifier string
}

type OIDCRefreshRequest struct {
	IssuerURL    string
	ClientID     string
	RefreshToken string `json:"-"`
}

type OIDCTokens struct {
	IDToken      string `json:"id_token"`
	RefreshToken string `json:"refresh_token"`
}

type OIDCCallbackRequest struct {
	TenantID     string
	IssuerURL    string
	Code         string
	RedirectURI  string
	PKCEVerifier string
	State        string
}

type SuspendUserRequest struct {
	TenantID        string
	UserID          string
	Actor           string
	Reason          string
	ExpectedVersion int64
}

type CallerVerificationRequest struct {
	TenantID          string
	SessionID         string
	Environment       string
	ServiceName       string
	RepositoryID      string
	Ref               string
	AgentID           string
	DelegatingSubject string
}

type OIDCAuthorizeResult struct {
	IssuerURL           string `json:"issuerUrl"`
	ClientID            string `json:"clientId"`
	RedirectURI         string `json:"redirectUri"`
	State               string `json:"state"`
	Nonce               string `json:"nonce"`
	CodeChallenge       string `json:"codeChallenge"`
	CodeChallengeMethod string `json:"codeChallengeMethod"`
	CodeVerifier        string `json:"codeVerifier"`
}

type ServiceConfig struct {
	UserTokenTTLSeconds   int
	CITokenTTLSeconds     int
	SessionMaxSeconds     int
	StepUpMaxAgeSeconds   int
	ClockSkewSeconds      int
	JWKSMinRefreshSeconds int
	ReconMinRatio         float64
	IdentityProjectID     string
	AllowDeployWithoutID  bool
}

const (
	SpanServicePrefix     = "identity.service."
	SpanPortRevokeGrants  = "identity.port.downstream_revocation"
	SpanRulesOIDCClaims   = "identity.rules.oidc_token_claims"
	SpanRulesLogoutSignal = "identity.rules.logout_signal_claims"
	SpanRulesGroupMapping = "identity.rules.group_mapping"
	SpanRulesCITrust      = "identity.rules.ci_trust"
	SpanUserTransition    = "identity.machine.transition"
	SpanRulesDesiredRoles = "identity.rules.desired_roles"
	SpanRulesReconRatio   = "identity.rules.reconciliation_ratio"
	SpanRulesCITrustHCL   = "identity.rules.ci_trust_terraform"
	SpanRulesMFA          = "identity.rules.phishing_resistant_mfa"
	SpanMiddlewareBody    = "middleware.read_body"
	SpanMiddlewareOwnID   = "middleware.own_identity"

	EventRuleDecision    = "rule.decision"
	EventStateTransition = "state.transition"
	EventOutboxAppended  = "outbox.appended"
	EventErrorRecovered  = "error.recovered"

	DecisionAllow = "allow"
	DecisionDeny  = "deny"
)

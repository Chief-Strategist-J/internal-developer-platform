/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IDENTITY INTEGRATION PORTS (V.3 role 08)

 1. Role:
    - Defines persistence and external IdP/WIF boundary ports for identity-integration.
 2. Invariants:
    - Zero vendor SDK types in port signatures; zero inline comments below header.
*/
package ports

import (
	"context"
	"crypto"
	"time"

	"internal-developer-platform/src/features/identity-integration/internal/contracts"
)

type MemberDirectoryPort interface {
	ListMembers(ctx context.Context, filter contracts.MemberFilter) ([]contracts.Member, error)
	ListDirectory(ctx context.Context, tenantID, cursor string, limit int) ([]contracts.DirectoryEntry, error)
	SummarizeMembers(ctx context.Context, tenantID string) (contracts.MemberSummary, error)
	GetMemberSettings(ctx context.Context, tenantID string) (contracts.MemberSettings, error)
	SaveMemberSettings(ctx context.Context, tenantID, actor string, settings contracts.MemberSettings) (int64, bool, error)
	FindMemberID(ctx context.Context, tenantID, principal string) (string, error)
	SaveMemberPhoto(ctx context.Context, tenantID, userID string, photo contracts.MemberPhoto) error
	GetMemberPhoto(ctx context.Context, tenantID, userID string) (*contracts.MemberPhoto, error)
	DeleteMemberPhoto(ctx context.Context, tenantID, userID string) error
}

type IdentityRepositoryPort interface {
	MemberDirectoryPort
	OrgRepositoryPort
	OffboardingRepositoryPort
	SaveIssuer(ctx context.Context, issuer contracts.IdentityIssuer) error
	GetIssuerByURL(ctx context.Context, tenantID, issuerURL string) (*contracts.IdentityIssuer, error)
	ListIssuers(ctx context.Context, tenantID string) ([]contracts.IdentityIssuer, error)

	GetUserBySubject(ctx context.Context, tenantID, issuer, subject string) (*contracts.IdentityUser, error)
	GetUserByID(ctx context.Context, tenantID, userID string) (*contracts.IdentityUser, error)
	SaveUser(ctx context.Context, user contracts.IdentityUser, expectedVersion int64, eventTopic, eventPayload string) error
	ListActiveUsers(ctx context.Context, tenantID string) ([]contracts.IdentityUser, error)

	SaveSession(ctx context.Context, session contracts.IdentitySession) error
	GetSession(ctx context.Context, tenantID, sessionID string) (*contracts.IdentitySession, error)
	ListUserSessions(ctx context.Context, tenantID, userID string) ([]contracts.IdentitySession, error)
	RevokeSession(ctx context.Context, tenantID, sessionID, reason string, revokedAt time.Time) error
	RevokeSubjectSessions(ctx context.Context, req contracts.RevokeSubjectSessionsRequest) ([]string, error)

	SaveGroupMapping(ctx context.Context, mapping contracts.GroupRoleMapping, expectedVersion int64) error
	GetGroupMapping(ctx context.Context, tenantID, id string) (*contracts.GroupRoleMapping, error)
	ListGroupMappings(ctx context.Context, tenantID string) ([]contracts.GroupRoleMapping, error)

	SaveCITrust(ctx context.Context, trust contracts.CITrustPolicy, expectedVersion int64) error
	GetCITrust(ctx context.Context, tenantID, id string) (*contracts.CITrustPolicy, error)
	ListCITrustsPage(ctx context.Context, tenantID, cursor string, limit int) ([]contracts.CITrustPolicy, error)
	FindApprovedCITrust(ctx context.Context, tenantID, serviceName, env, repoID string) (*contracts.CITrustPolicy, error)

	SaveWorkloadIdentity(ctx context.Context, binding contracts.WorkloadIdentityBinding) error
	ResolveWorkloadIdentity(ctx context.Context, tenantID, appName, envUID string) (*contracts.WorkloadIdentityBinding, error)

	RecordAuditEvent(ctx context.Context, event contracts.IdentityAuditEvent) error
	ListAuditEvents(ctx context.Context, tenantID string) ([]contracts.IdentityAuditEvent, error)

	SaveRevocationMarker(ctx context.Context, m contracts.RevocationMarker) error
	GetRevocationMarker(ctx context.Context, tenantID, markerKey string) (*contracts.RevocationMarker, error)

	SaveOIDCState(ctx context.Context, st contracts.OIDCAuthState) error
	ConsumeOIDCState(ctx context.Context, tenantID, stateToken string, now time.Time) (*contracts.OIDCAuthState, error)
}

type JWKSClientPort interface {
	FetchJWKS(ctx context.Context, jwksURL string) (map[string]crypto.PublicKey, error)
}

type GitHostResolverPort interface {
	ResolveRepositoryID(ctx context.Context, repoSlug string) (string, error)
}

type DownstreamRevocationPort interface {
	RevokeSessionAndPAMGrants(ctx context.Context, tenantID, subjectID, sessionID, reason string) error
	RevokeSignedOutSessions(ctx context.Context, tenantID, subjectID string, sessionIDs []string, reason string) error
}

type OIDCProviderPort interface {
	ExchangeCode(ctx context.Context, req contracts.OIDCCodeExchangeRequest) (contracts.OIDCTokens, error)
	RefreshTokens(ctx context.Context, req contracts.OIDCRefreshRequest) (contracts.OIDCTokens, error)
}

type SessionTokenPort interface {
	IssueSessionToken(ctx context.Context, tenantID, subjectID, sessionID string, roles []string, ttlSeconds int) (string, error)
}

type DirectoryClientPort interface {
	FetchActiveRoster(ctx context.Context, tenantID string) (contracts.ReconciliationRoster, error)
}

type GCPWIFClientPort interface {
	MintScopedToken(ctx context.Context, k8sSA, gcpSA, audience string, ttlSeconds int) (contracts.TokenExchangeResult, error)
}

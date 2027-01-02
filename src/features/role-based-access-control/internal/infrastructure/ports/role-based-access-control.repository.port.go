package ports

import (
	"context"
	rbacContracts "internal-developer-platform/src/features/role-based-access-control/internal/contracts"
	"time"
)

type RevocationStorePort interface {
	IsRevoked(ctx context.Context, subjectID string, jti string) (bool, error)
	RevokeSubject(ctx context.Context, subjectID string) error
	RevokeJTI(ctx context.Context, jti string) error
}

type InvalidationAckPort interface {
	PublishInvalidationWithAck(ctx context.Context, subjectID string, expectedNodes int, ackTimeout time.Duration) (int, error)
}

type TokenVerifierPort interface {
	VerifyToken(ctx context.Context, rawToken string) (*rbacContracts.Subject, error)
	IssueToken(subject rbacContracts.Subject) (string, error)
}

type AccessGrantRepositoryPort interface {
	SaveGrant(ctx context.Context, grant rbacContracts.AccessGrantRecord) error
	GetGrant(ctx context.Context, tenantID string, id string) (*rbacContracts.AccessGrantRecord, error)
	RevokeGrant(ctx context.Context, tenantID string, id string) error
	ListActiveGrants(ctx context.Context, tenantID string, subjectID string) ([]rbacContracts.AccessGrantRecord, error)
}

type UserBindingRepositoryPort interface {
	BindUserRole(ctx context.Context, binding rbacContracts.UserBindingRecord) error
	UnbindUserRole(ctx context.Context, tenantID string, subjectID string, role rbacContracts.RoleName) error
	GetUserRoles(ctx context.Context, tenantID string, subjectID string) ([]rbacContracts.RoleName, error)
}

type RBACAuditOutboxPort interface {
	EnqueueAuditEvent(ctx context.Context, event rbacContracts.RBACAuditEvent) error
}

type UnitOfWorkPort interface {
	Run(ctx context.Context, fn func(txCtx context.Context) error) error
}

type BreakGlassTicketVerifierPort interface {
	VerifyTicketApproval(ctx context.Context, ticketID string) (bool, error)
}

type SIEMAlertEmitterPort interface {
	EmitSecurityAlert(ctx context.Context, event rbacContracts.RBACAuditEvent) error
}

type RoleDefinitionRepositoryPort interface {
	LoadRolePermissions(ctx context.Context) (map[rbacContracts.RoleName][]rbacContracts.Permission, error)
	GetRoleHierarchyEdges(ctx context.Context) (map[string][]string, error)
}

type OIDCIntrospectorPort interface {
	IntrospectToken(ctx context.Context, rawToken string) (bool, error)
}

type ExclusiveClaimPort interface {
	ClaimExclusiveRoleBinding(ctx context.Context, tenantID string, subjectID string, role rbacContracts.RoleName) error
}

type SidecarPDPPort interface {
	EvaluateSidecar(ctx context.Context, req rbacContracts.SidecarDecisionRequest) (rbacContracts.SidecarDecisionResult, error)
	HealthCheck(ctx context.Context) error
}

type CustomRoleRepositoryPort interface {
	ListRoles(ctx context.Context, tenantID string) ([]rbacContracts.RoleRecord, error)
	InsertRole(ctx context.Context, tenantID string, role rbacContracts.RoleRecord) error
	UpdateRole(ctx context.Context, tenantID string, role rbacContracts.RoleRecord) error
	DeleteRole(ctx context.Context, tenantID string, name rbacContracts.RoleName, version int64) error
	BoundCustomPermissions(ctx context.Context, tenantID string, subjectID string) ([]rbacContracts.Permission, error)
}

type AccessRequestRepositoryPort interface {
	GetAccessRequest(ctx context.Context, tenantID, id string) (rbacContracts.AccessRequest, error)
	ListAccessRequests(ctx context.Context, tenantID, requesterID, status, cursor string, limit int) ([]rbacContracts.AccessRequest, error)
	CountAccessRequests(ctx context.Context, tenantID, requesterID string) (map[string]int, error)
	InsertAccessRequest(ctx context.Context, tenantID string, request rbacContracts.AccessRequest) error
	DecideAccessRequest(ctx context.Context, tenantID, id, status, actor, reason string, version int64) (bool, error)
	GetAccessSettings(ctx context.Context, tenantID string) (rbacContracts.AccessSettings, error)
	SaveAccessSettings(ctx context.Context, tenantID, actor string, settings rbacContracts.AccessSettings) (bool, error)
	ListGuestGrants(ctx context.Context, tenantID, cursor string, limit int) ([]rbacContracts.GuestGrant, error)
	ExtendGrant(ctx context.Context, tenantID, batchID, actor string, grant rbacContracts.GuestGrant, next time.Time, undoUntil *time.Time) (bool, error)
	UndoExtensions(ctx context.Context, tenantID, batchID string) (int64, error)
	RevokeGuestGrant(ctx context.Context, tenantID, id, actor string) (bool, error)
}

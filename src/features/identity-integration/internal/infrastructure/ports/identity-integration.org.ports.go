/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ORGANISATION PORTS (V.3 role 08)

 1. Role:
    - Persistence, identity provider administration and secret storage boundaries for members and the org directory.
 2. Invariants:
    - Zero vendor SDK types in port signatures; zero inline comments below header.
*/
package ports

import (
	"context"

	"internal-developer-platform/src/features/identity-integration/internal/contracts"
)

type OrgRepositoryPort interface {
	GetAdminConnection(ctx context.Context, tenantID string) (*contracts.AdminConnection, error)
	SaveAdminConnection(ctx context.Context, tenantID, actor string, conn contracts.AdminConnection) (int64, bool, error)
	ListInvites(ctx context.Context, tenantID, cursor string, limit int) ([]contracts.Invite, error)
	GetInvite(ctx context.Context, tenantID, id string) (*contracts.Invite, error)
	FindEmailUse(ctx context.Context, tenantID, email string) (member, invited bool, err error)
	InsertInvite(ctx context.Context, invite contracts.Invite) error
	UpdateInvite(ctx context.Context, invite contracts.Invite) (bool, error)
	DeleteInvite(ctx context.Context, tenantID, id string) error
	ListOrg(ctx context.Context, tenantID, principal, cursor string, limit int) ([]contracts.OrgPerson, error)
	GetManagerID(ctx context.Context, tenantID, userID string) (string, error)
	SaveProfile(ctx context.Context, tenantID, actor, userID string, profile contracts.MemberProfile) (int64, bool, error)
}

type IdentityAdminPort interface {
	Open(ctx context.Context, conn contracts.AdminConnection, clientSecret string) (IdentityAdminSession, error)
}

type IdentityAdminSession interface {
	CreateUser(ctx context.Context, email string) (string, error)
	DeleteUser(ctx context.Context, userID string) error
	SendInvite(ctx context.Context, userID string, lifetimeSeconds int) error
	FindGroup(ctx context.Context, name string) (contracts.AdminGroup, error)
	UserGroups(ctx context.Context, userID string) ([]contracts.AdminGroup, error)
	SetMembership(ctx context.Context, userID, groupID string, member bool) error
	Offboard(ctx context.Context, userID string) error
}

type SecretStorePort interface {
	Store(ctx context.Context, tenantID, name, value string) (ref string, err error)
	Reveal(ctx context.Context, tenantID, ref string) (string, error)
	Revoke(ctx context.Context, tenantID, ref string) error
}

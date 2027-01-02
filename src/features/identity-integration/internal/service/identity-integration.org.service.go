/*
ALGORITHM & ARCHITECTURE BLUEPRINT: MEMBER ADMINISTRATION SERVICE (V.3 role 05)

 1. Role:
    - Admin connection, invite, resend, revoke and role change through the identity provider.
 2. Invariants:
    - Fail closed while the connection or secret store is missing; nothing is recorded unless the provider accepted it.
    - Roles change only by moving provider group membership; zero inline comments below header.
*/
package service

import (
	"context"
	"net/mail"
	"net/url"
	"slices"
	"strings"
	"time"

	"internal-developer-platform/src/features/identity-integration/internal/contracts"
	"internal-developer-platform/src/features/identity-integration/internal/domain/rules"
	"internal-developer-platform/src/features/identity-integration/internal/infrastructure/ports"
	"internal-developer-platform/src/shared/errors"
)

const (
	errAdminUnset       = "the identity provider admin connection is not set: an admin must enter it on the Members screen"
	errSecretsMissing   = "secret storage is not available"
	errConnectionFields = "an http or https server URL, a realm and a client id are required"
	errSecretRequired   = "the client secret is required"
	errLifetime         = "the invite link lifetime must be positive when set"
	errConnectionStale  = "the connection changed since it was read; reload and save again"
	errEmail            = "a valid email address is required"
	errAlreadyMember    = "this email already belongs to a member"
	errAlreadyInvited   = "this email is already invited; use Resend"
	errRoleUnmapped     = "no approved group mapping grants this role"
	errInviteMissing    = "invite not found"
	errInviteStale      = "the invite changed since it was read; reload and try again"
	errOwnRole          = "you cannot change your own role"
	errForeignIssuer    = "this member signs in through another identity provider than the configured realm"
	errMemberStale      = "the member changed since it was read; reload and try again"
)

func (s *IdentityService) SetMemberAdmin(admin ports.IdentityAdminPort, secrets ports.SecretStorePort) {
	s.admin, s.secrets = admin, secrets
}

func (s *IdentityService) AdminConnection(ctx context.Context, tenantID string) (contracts.AdminConnection, error) {
	conn, err := s.repo.GetAdminConnection(ctx, tenantID)
	if err != nil || conn == nil {
		return contracts.AdminConnection{}, err
	}
	return *conn, nil
}

func checkConnection(in contracts.AdminConnectionInput) error {
	u, err := url.Parse(in.BaseURL)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || in.Realm == "" || in.ClientID == "" {
		return errors.NewValidationError(errConnectionFields)
	}
	if in.InviteLifetimeHours != nil && *in.InviteLifetimeHours <= 0 {
		return errors.NewValidationError(errLifetime).At("inviteLifetimeHours")
	}
	return nil
}

func (s *IdentityService) SaveAdminConnection(ctx context.Context, tenantID, actor string, in contracts.AdminConnectionInput) (contracts.AdminConnection, error) {
	return observed(ctx, "save_admin_connection", func(ctx context.Context) (contracts.AdminConnection, error) {
		if err := checkConnection(in); err != nil {
			return contracts.AdminConnection{}, err
		}
		current, err := s.AdminConnection(ctx, tenantID)
		if err != nil {
			return current, err
		}
		next := contracts.AdminConnection{BaseURL: strings.TrimRight(in.BaseURL, "/"), Realm: in.Realm, ClientID: in.ClientID,
			InviteLifetimeHours: in.InviteLifetimeHours, Version: in.Version, SecretRef: current.SecretRef, Configured: true}
		if next.SecretRef, err = s.storeSecret(ctx, tenantID, current, in); err != nil {
			return next, err
		}
		return s.persistConnection(ctx, tenantID, actor, current.SecretRef, next)
	})
}

func (s *IdentityService) storeSecret(ctx context.Context, tenantID string, current contracts.AdminConnection, in contracts.AdminConnectionInput) (string, error) {
	if in.ClientSecret == "" {
		if current.SecretRef == "" || current.BaseURL != strings.TrimRight(in.BaseURL, "/") {
			return "", errors.NewValidationError(errSecretRequired).At("clientSecret")
		}
		return current.SecretRef, nil
	}
	if s.secrets == nil {
		return "", errors.NewDownstreamUnavailableError(errSecretsMissing)
	}
	return s.secrets.Store(ctx, tenantID, newID("idpadmin"), in.ClientSecret)
}

func (s *IdentityService) persistConnection(ctx context.Context, tenantID, actor, oldRef string, next contracts.AdminConnection) (contracts.AdminConnection, error) {
	version, saved, err := s.repo.SaveAdminConnection(ctx, tenantID, actor, next)
	if err == nil && !saved {
		err = errors.NewConflictError(errConnectionStale)
	}
	stale := oldRef
	if err != nil {
		stale = next.SecretRef
	}
	if stale != "" && oldRef != next.SecretRef {
		if revokeErr := s.secrets.Revoke(ctx, tenantID, stale); revokeErr != nil {
			s.audit(ctx, auditRecordInput{tenantID: tenantID, actor: actor, evType: "idp_admin.secret_revoke_failed", target: stale})
		}
	}
	if err != nil {
		return next, err
	}
	next.Version = version
	s.audit(ctx, auditRecordInput{tenantID: tenantID, actor: actor, evType: "idp_admin.saved", target: next.BaseURL, detail: next.Realm})
	return next, nil
}

func (s *IdentityService) adminSession(ctx context.Context, tenantID string) (ports.IdentityAdminSession, contracts.AdminConnection, error) {
	conn, err := s.AdminConnection(ctx, tenantID)
	if err != nil {
		return nil, conn, err
	}
	if !conn.Configured {
		return nil, conn, errors.NewConflictError(errAdminUnset)
	}
	if s.secrets == nil || s.admin == nil {
		return nil, conn, errors.NewDownstreamUnavailableError(errSecretsMissing)
	}
	secret, err := s.secrets.Reveal(ctx, tenantID, conn.SecretRef)
	if err != nil {
		return nil, conn, err
	}
	session, err := s.admin.Open(ctx, conn, secret)
	return session, conn, err
}

func lifetimeSeconds(conn contracts.AdminConnection) int {
	if conn.InviteLifetimeHours == nil {
		return 0
	}
	return int((time.Duration(*conn.InviteLifetimeHours) * time.Hour).Seconds())
}

func withExpiry(invite contracts.Invite, conn contracts.AdminConnection) contracts.Invite {
	if seconds := lifetimeSeconds(conn); seconds > 0 {
		at := invite.SentAt.Add(time.Duration(seconds) * time.Second)
		invite.ExpiresAt = &at
	}
	return invite
}

func (s *IdentityService) ListInvites(ctx context.Context, tenantID, cursor string, limit int) ([]contracts.Invite, error) {
	return observed(ctx, "list_invites", func(ctx context.Context) ([]contracts.Invite, error) {
		conn, err := s.AdminConnection(ctx, tenantID)
		if err != nil {
			return nil, err
		}
		invites, err := s.repo.ListInvites(ctx, tenantID, cursor, limit)
		for i := range invites {
			invites[i] = withExpiry(invites[i], conn)
		}
		return invites, err
	})
}

func (s *IdentityService) roleGroup(ctx context.Context, tenantID, role string) (string, []contracts.GroupRoleMapping, error) {
	mappings, err := s.repo.ListGroupMappings(ctx, tenantID)
	if err != nil {
		return "", nil, err
	}
	for _, m := range mappings {
		if m.Status == "APPROVED" && m.RoleName == role {
			return m.GroupID, mappings, nil
		}
	}
	return "", nil, errors.NewValidationError(errRoleUnmapped).At("role")
}

func mappedGroup(mappings []contracts.GroupRoleMapping, g contracts.AdminGroup) bool {
	return slices.ContainsFunc(mappings, func(m contracts.GroupRoleMapping) bool {
		return m.Status == "APPROVED" && (m.GroupID == g.ID || m.GroupID == g.Name || m.GroupID == g.Path)
	})
}

func moveRoleGroup(ctx context.Context, session ports.IdentityAdminSession, userID, groupName string, mappings []contracts.GroupRoleMapping) error {
	target, err := session.FindGroup(ctx, groupName)
	if err != nil {
		return err
	}
	current, err := session.UserGroups(ctx, userID)
	if err != nil {
		return err
	}
	if err := session.SetMembership(ctx, userID, target.ID, true); err != nil {
		return err
	}
	for _, g := range current {
		if g.ID != target.ID && mappedGroup(mappings, g) {
			if err := session.SetMembership(ctx, userID, g.ID, false); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *IdentityService) checkNewEmail(ctx context.Context, tenantID, email string) error {
	if parsed, err := mail.ParseAddress(email); err != nil || parsed.Address != email {
		return errors.NewValidationError(errEmail).At("email")
	}
	member, invited, err := s.repo.FindEmailUse(ctx, tenantID, email)
	switch {
	case err != nil:
		return err
	case member:
		return errors.NewConflictError(errAlreadyMember)
	case invited:
		return errors.NewConflictError(errAlreadyInvited)
	}
	return s.requireFreeSeat(ctx, tenantID)
}

func (s *IdentityService) Invite(ctx context.Context, tenantID, actor, email, role string) (contracts.Invite, error) {
	return observed(ctx, "invite_member", func(ctx context.Context) (contracts.Invite, error) {
		invite := contracts.Invite{ID: newID("inv"), TenantID: tenantID, Email: strings.ToLower(strings.TrimSpace(email)),
			Role: role, InvitedBy: actor, InvitedByName: actor, InvitedAt: s.currentTime().UTC(), Version: 1}
		invite.SentAt = invite.InvitedAt
		if err := s.checkNewEmail(ctx, tenantID, invite.Email); err != nil {
			return invite, err
		}
		group, mappings, err := s.roleGroup(ctx, tenantID, role)
		if err != nil {
			return invite, err
		}
		session, conn, err := s.adminSession(ctx, tenantID)
		if err != nil {
			return invite, err
		}
		if invite.IDPUserID, err = session.CreateUser(ctx, invite.Email); err != nil {
			return invite, err
		}
		move := func() error { return moveRoleGroup(ctx, session, invite.IDPUserID, group, mappings) }
		if err := s.completeInvite(ctx, session, invite, lifetimeSeconds(conn), move); err != nil {
			return invite, s.undoCreate(ctx, session, invite, err)
		}
		s.audit(ctx, auditRecordInput{tenantID: tenantID, actor: actor, evType: "member.invited", target: invite.ID, detail: role})
		return withExpiry(invite, conn), nil
	})
}

func (s *IdentityService) completeInvite(ctx context.Context, session ports.IdentityAdminSession, invite contracts.Invite,
	lifetime int, assignRole func() error) error {
	if err := assignRole(); err != nil {
		return err
	}
	if err := session.SendInvite(ctx, invite.IDPUserID, lifetime); err != nil {
		return err
	}
	return s.repo.InsertInvite(ctx, invite)
}

func (s *IdentityService) undoCreate(ctx context.Context, session ports.IdentityAdminSession, invite contracts.Invite, cause error) error {
	if err := session.DeleteUser(ctx, invite.IDPUserID); err != nil {
		s.audit(ctx, auditRecordInput{tenantID: invite.TenantID, actor: invite.InvitedBy, evType: "member.invite_orphaned", target: invite.IDPUserID})
	}
	return cause
}

func (s *IdentityService) pendingInvite(ctx context.Context, tenantID, id string) (contracts.Invite, error) {
	invite, err := s.repo.GetInvite(ctx, tenantID, id)
	if err != nil {
		return contracts.Invite{}, err
	}
	if invite == nil {
		return contracts.Invite{}, errors.NewNotFoundError(errInviteMissing)
	}
	return *invite, nil
}

func (s *IdentityService) saveInvite(ctx context.Context, invite contracts.Invite, actor, event string) (contracts.Invite, error) {
	saved, err := s.repo.UpdateInvite(ctx, invite)
	if err != nil {
		return invite, err
	}
	if !saved {
		return invite, errors.NewConflictError(errInviteStale)
	}
	invite.Version++
	s.audit(ctx, auditRecordInput{tenantID: invite.TenantID, actor: actor, evType: event, target: invite.ID, detail: invite.Role})
	return invite, nil
}

func (s *IdentityService) ResendInvite(ctx context.Context, tenantID, actor, id string) (contracts.Invite, error) {
	return observed(ctx, "resend_invite", func(ctx context.Context) (contracts.Invite, error) {
		invite, err := s.pendingInvite(ctx, tenantID, id)
		if err != nil {
			return invite, err
		}
		session, conn, err := s.adminSession(ctx, tenantID)
		if err != nil {
			return invite, err
		}
		if err := session.SendInvite(ctx, invite.IDPUserID, lifetimeSeconds(conn)); err != nil {
			return invite, err
		}
		invite.SentAt = s.currentTime().UTC()
		invite, err = s.saveInvite(ctx, invite, actor, "member.invite_resent")
		return withExpiry(invite, conn), err
	})
}

func (s *IdentityService) RevokeInvite(ctx context.Context, tenantID, actor, id string) error {
	return s.observe(ctx, "revoke_invite", func(ctx context.Context) error {
		invite, err := s.pendingInvite(ctx, tenantID, id)
		if err != nil {
			return err
		}
		session, _, err := s.adminSession(ctx, tenantID)
		if err != nil {
			return err
		}
		if err := session.DeleteUser(ctx, invite.IDPUserID); err != nil {
			return err
		}
		if err := s.repo.DeleteInvite(ctx, tenantID, id); err != nil {
			return err
		}
		s.audit(ctx, auditRecordInput{tenantID: tenantID, actor: actor, evType: "member.invite_revoked", target: id})
		return nil
	})
}

func (s *IdentityService) ChangeInviteRole(ctx context.Context, tenantID, actor, id, role string) (contracts.Invite, error) {
	return observed(ctx, "change_invite_role", func(ctx context.Context) (contracts.Invite, error) {
		invite, err := s.pendingInvite(ctx, tenantID, id)
		if err != nil {
			return invite, err
		}
		group, mappings, err := s.roleGroup(ctx, tenantID, role)
		if err != nil {
			return invite, err
		}
		session, conn, err := s.adminSession(ctx, tenantID)
		if err != nil {
			return invite, err
		}
		if err := moveRoleGroup(ctx, session, invite.IDPUserID, group, mappings); err != nil {
			return invite, err
		}
		invite.Role = role
		invite, err = s.saveInvite(ctx, invite, actor, "member.invite_role_changed")
		return withExpiry(invite, conn), err
	})
}

type RoleChange struct {
	TenantID string
	Actor    string
	UserID   string
	Role     string
	Version  int64
}

func (s *IdentityService) changeableMember(ctx context.Context, in RoleChange) (contracts.IdentityUser, error) {
	u, err := s.repo.GetUserByID(ctx, in.TenantID, in.UserID)
	switch {
	case err != nil:
		return contracts.IdentityUser{}, err
	case u == nil:
		return contracts.IdentityUser{}, errors.NewNotFoundError("user not found")
	case in.Actor == u.ID || in.Actor == contracts.PrincipalID(u.Issuer, u.Subject):
		return *u, errors.NewForbiddenError(errOwnRole)
	case in.Version != 0 && in.Version != u.Version:
		return *u, errors.NewPreconditionFailedError(errMemberStale)
	}
	return *u, nil
}

func (s *IdentityService) ChangeMemberRole(ctx context.Context, in RoleChange) (contracts.IdentityUser, error) {
	return observed(ctx, "change_member_role", func(ctx context.Context) (contracts.IdentityUser, error) {
		u, err := s.changeableMember(ctx, in)
		if err != nil {
			return u, err
		}
		group, mappings, err := s.roleGroup(ctx, in.TenantID, in.Role)
		if err != nil {
			return u, err
		}
		session, conn, err := s.adminSession(ctx, in.TenantID)
		if err != nil {
			return u, err
		}
		if !strings.HasSuffix(strings.TrimRight(u.Issuer, "/"), "/realms/"+conn.Realm) {
			return u, errors.NewConflictError(errForeignIssuer)
		}
		if err := moveRoleGroup(ctx, session, u.Subject, group, mappings); err != nil {
			return u, err
		}
		return s.recordRole(ctx, in, u, group, mappings)
	})
}

func (s *IdentityService) recordRole(ctx context.Context, in RoleChange, u contracts.IdentityUser, group string,
	mappings []contracts.GroupRoleMapping) (contracts.IdentityUser, error) {
	before := strings.Join(u.Roles, ",")
	u.Groups = append(slices.DeleteFunc(u.Groups, func(g string) bool {
		return slices.ContainsFunc(mappings, func(m contracts.GroupRoleMapping) bool { return m.GroupID == g })
	}), group)
	u.Roles = rules.ComputeDesiredRoles(u.Groups, mappings)
	if err := s.repo.SaveUser(ctx, u, u.Version, "", ""); err != nil {
		return u, err
	}
	u.Version++
	if err := s.revokeAccess(ctx, in.TenantID, u.Issuer, u.Subject, "role_changed"); err != nil {
		return u, err
	}
	s.audit(ctx, auditRecordInput{tenantID: in.TenantID, actor: in.Actor, evType: "member.role_changed", target: u.ID,
		detail: before + " -> " + strings.Join(u.Roles, ",")})
	return u, nil
}

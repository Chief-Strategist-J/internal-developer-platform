/*
ALGORITHM & ARCHITECTURE BLUEPRINT: MEMBER ADMINISTRATION REST HANDLER (V.3 role 02)

 1. Role:
    - Admin connection, invite, role change and org directory endpoints.
 2. Invariants:
    - The client secret is accepted and never returned; zero inline comments below header.
*/
package restv1

import (
	"context"
	"net/http"
	"strings"

	"internal-developer-platform/src/features/identity-integration/internal/contracts"
	"internal-developer-platform/src/features/identity-integration/internal/service"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/constants"
	"internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/utils"
)

const (
	roleSuffix   = "/role"
	resendSuffix = ":resend"
)

type inviteRequest struct {
	Email string `json:"email"`
	Role  string `json:"role"`
}

type roleRequest struct {
	Role string `json:"role"`
}

func respond[T any](w http.ResponseWriter, r *http.Request, data T, version int64, err error) error {
	if err != nil {
		return writeEnvelopeError(w, r, utils.IngressMetadata{}, 0, err)
	}
	writeEnvelopeSuccess(w, r, http.StatusOK, data, version)
	return nil
}

func orgSpan(w http.ResponseWriter, r *http.Request, name string, fn func(context.Context, *http.Request, utils.IngressMetadata) error) {
	meta := extractIngressMeta(r)
	_ = instrument.Span(r.Context(), "identity."+name+".handler", func(ctx context.Context) error {
		return fn(ctx, r.WithContext(ctx), meta)
	})
}

func (h *IdentityHandler) HandleAdminConnection(w http.ResponseWriter, r *http.Request) {
	orgSpan(w, r, "idp_admin", func(ctx context.Context, r *http.Request, meta utils.IngressMetadata) error {
		if r.Method == http.MethodGet {
			conn, err := h.svc.AdminConnection(ctx, meta.TenantID)
			return respond(w, r, conn, conn.Version, err)
		}
		var in contracts.AdminConnectionInput
		if err := decodeClosedJSON(r, &in); err != nil {
			return writeEnvelopeError(w, r, meta, 0, err)
		}
		if v, ok := parseIfMatchVersion(meta.IfMatch); ok {
			in.Version = v
		}
		conn, err := h.svc.SaveAdminConnection(ctx, meta.TenantID, meta.UserID, in)
		return respond(w, r, conn, conn.Version, err)
	})
}

func (h *IdentityHandler) HandleInvites(w http.ResponseWriter, r *http.Request) {
	orgSpan(w, r, "invites", func(ctx context.Context, r *http.Request, meta utils.IngressMetadata) error {
		if r.Method == http.MethodGet {
			return writePagedIdentityList(w, r, meta, pagedIdentityListSpec[contracts.Invite]{
				filterHash: middleware.BuildFilterHash("tenantId=" + meta.TenantID),
				load: func(cursor string, limit int) ([]contracts.Invite, error) {
					return h.svc.ListInvites(ctx, meta.TenantID, cursor, limit)
				},
				idFn: func(i contracts.Invite) string { return i.ID },
			})
		}
		var in inviteRequest
		if err := decodeClosedJSON(r, &in); err != nil {
			return writeEnvelopeError(w, r, meta, 0, err)
		}
		invite, err := h.svc.Invite(ctx, meta.TenantID, meta.UserID, in.Email, in.Role)
		return respond(w, r, invite, invite.Version, err)
	})
}

func (h *IdentityHandler) HandleInviteByID(w http.ResponseWriter, r *http.Request) {
	orgSpan(w, r, "invite", func(ctx context.Context, r *http.Request, meta utils.IngressMetadata) error {
		path := strings.TrimPrefix(r.URL.Path, constants.EndpointIdentityInvitesPrefix)
		if id, ok := strings.CutSuffix(path, resendSuffix); ok && r.Method == http.MethodPost {
			invite, err := h.svc.ResendInvite(ctx, meta.TenantID, meta.UserID, id)
			return respond(w, r, invite, invite.Version, err)
		}
		if id, ok := strings.CutSuffix(path, roleSuffix); ok && r.Method == http.MethodPut {
			var in roleRequest
			if err := decodeClosedJSON(r, &in); err != nil {
				return writeEnvelopeError(w, r, meta, 0, err)
			}
			invite, err := h.svc.ChangeInviteRole(ctx, meta.TenantID, meta.UserID, id, in.Role)
			return respond(w, r, invite, invite.Version, err)
		}
		if r.Method != http.MethodDelete {
			return writeEnvelopeError(w, r, meta, 0, errors.NewNotFoundError("resource not found"))
		}
		err := h.svc.RevokeInvite(ctx, meta.TenantID, meta.UserID, path)
		return respond(w, r, photoChangedPayload{Changed: true}, 0, err)
	})
}

func (h *IdentityHandler) HandleMemberRole(w http.ResponseWriter, r *http.Request) {
	orgSpan(w, r, "member_role", func(ctx context.Context, r *http.Request, meta utils.IngressMetadata) error {
		id, found := strings.CutSuffix(strings.TrimPrefix(r.URL.Path, constants.EndpointIdentityMembersPrefix), roleSuffix)
		if !found {
			return writeEnvelopeError(w, r, meta, 0, errors.NewNotFoundError("resource not found"))
		}
		var in roleRequest
		if err := decodeClosedJSON(r, &in); err != nil {
			return writeEnvelopeError(w, r, meta, 0, err)
		}
		version, _ := parseIfMatchVersion(meta.IfMatch)
		user, err := h.svc.ChangeMemberRole(ctx, service.RoleChange{
			TenantID: meta.TenantID, Actor: meta.UserID, UserID: id, Role: in.Role, Version: version,
		})
		return respond(w, r, user, user.Version, err)
	})
}

func (h *IdentityHandler) HandleOrg(w http.ResponseWriter, r *http.Request) {
	orgSpan(w, r, "org", func(ctx context.Context, r *http.Request, meta utils.IngressMetadata) error {
		return writePagedIdentityList(w, r, meta, pagedIdentityListSpec[contracts.OrgPerson]{
			filterHash: middleware.BuildFilterHash("tenantId=" + meta.TenantID),
			load: func(cursor string, limit int) ([]contracts.OrgPerson, error) {
				return h.svc.ListOrg(ctx, meta.TenantID, meta.UserID, cursor, limit)
			},
			idFn: func(p contracts.OrgPerson) string { return p.ID },
		})
	})
}

func (h *IdentityHandler) HandleOrgProfile(w http.ResponseWriter, r *http.Request) {
	orgSpan(w, r, "org_profile", func(ctx context.Context, r *http.Request, meta utils.IngressMetadata) error {
		var in contracts.MemberProfile
		if err := decodeClosedJSON(r, &in); err != nil {
			return writeEnvelopeError(w, r, meta, 0, err)
		}
		if v, ok := parseIfMatchVersion(meta.IfMatch); ok {
			in.Version = v
		}
		userID := strings.TrimPrefix(r.URL.Path, constants.EndpointIdentityOrgPrefix)
		profile, err := h.svc.SaveProfile(ctx, meta.TenantID, meta.UserID, userID, in)
		return respond(w, r, profile, profile.Version, err)
	})
}

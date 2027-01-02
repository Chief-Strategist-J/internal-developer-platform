/*
ALGORITHM & ARCHITECTURE BLUEPRINT: STATUS PAGE SERVICE (V.3 role 10, BR-STS-01..04)

 1. Role:
    - Status page and share link use cases and the public view.
 2. Invariants:
    - Admins only for writes; only the hash of a link token is stored. Zero inline comments below this header.
*/
package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"time"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	"internal-developer-platform/src/features/centralized-observability/internal/domain/rules"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

func newPublicID(prefix string) (string, error) {
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return "", err
	}
	return prefix + hex.EncodeToString(random[:]), nil
}

func adminOnly(access ViewAccess) error {
	if !access.Admin {
		return sharedErrors.NewForbiddenError(contracts.MsgPageAdminOnly)
	}
	return nil
}

func (s *OperationsService) listPages(ctx context.Context, tenantID, afterID string, limit int) ([]contracts.StatusPage, error) {
	return s.d.Store.Pages(ctx, tenantID, afterID, limit)
}

func (s *OperationsService) createPage(ctx context.Context, who Actor, access ViewAccess, spec contracts.StatusPageSpec) (contracts.StatusPage, error) {
	var none contracts.StatusPage
	if err := adminOnly(access); err != nil {
		return none, err
	}
	if err := rules.CheckStatusPage(spec, access.Cap); err != nil {
		return none, err
	}
	existing, err := s.d.Store.Pages(ctx, who.TenantID, "", access.Cap)
	if err != nil {
		return none, err
	}
	if len(existing) >= access.Cap {
		return none, sharedErrors.NewPlanLimitReachedError("DM-30", contracts.MsgPageLimit)
	}
	id, err := newPublicID(contracts.PagePublicIDPrefix)
	if err != nil {
		return none, err
	}
	page := contracts.StatusPage{ID: id, StatusPageSpec: spec}
	created := entry(who, contracts.KindStatusPage+"_create_requested", contracts.KindStatusPage, page.ID)
	if err = s.d.Store.InsertPage(ctx, who.TenantID, page, access.Cap, created); err != nil {
		return none, err
	}
	return s.d.Store.Page(ctx, who.TenantID, page.ID)
}

// ReplacePage takes the id, expected version and new spec in next.
func (s *OperationsService) replacePage(ctx context.Context, who Actor, access ViewAccess, next contracts.StatusPage) (contracts.StatusPage, error) {
	var none contracts.StatusPage
	id, expected, spec := next.ID, next.Version, next.StatusPageSpec
	if err := adminOnly(access); err != nil {
		return none, err
	}
	if err := rules.CheckStatusPage(spec, access.Cap); err != nil {
		return none, err
	}
	updated := entry(who, contracts.KindStatusPage+"_update_requested", contracts.KindStatusPage, id)
	if err := s.d.Store.UpdatePage(ctx, who.TenantID, contracts.StatusPage{ID: id, StatusPageSpec: spec}, expected, updated); err != nil {
		return none, err
	}
	return s.d.Store.Page(ctx, who.TenantID, id)
}

func (s *OperationsService) deletePage(ctx context.Context, who Actor, access ViewAccess, id string, expected int64) error {
	if err := adminOnly(access); err != nil {
		return err
	}
	deleted := entry(who, contracts.KindStatusPage+"_delete_requested", contracts.KindStatusPage, id)
	return s.d.Store.DeletePage(ctx, who.TenantID, id, expected, deleted)
}

func (s *OperationsService) listLinks(ctx context.Context, access ViewAccess, q contracts.LinkQuery) ([]contracts.ShareLink, error) {
	if err := adminOnly(access); err != nil {
		return nil, err
	}
	return s.d.Store.Links(ctx, q.TenantID, q.PageID, q.AfterID, q.Limit)
}

func (s *OperationsService) createLink(ctx context.Context, who Actor, access ViewAccess, pageID string, spec contracts.ShareLinkSpec) (contracts.ShareLink, error) {
	var none contracts.ShareLink
	if err := adminOnly(access); err != nil {
		return none, err
	}
	now := time.Now().UTC()
	if !spec.ExpiresAt.After(now) {
		return none, sharedErrors.NewValidationError(contracts.MsgLinkExpiry).At("expiresAt")
	}
	if secret, err := base64.RawURLEncoding.DecodeString(spec.Token); err != nil || len(secret) != sha256.Size {
		return none, sharedErrors.NewValidationError(contracts.MsgLinkToken).At("token")
	}
	if _, err := s.d.Store.Page(ctx, who.TenantID, pageID); err != nil {
		return none, err
	}
	id, err := newPublicID(contracts.LinkPublicIDPrefix)
	if err != nil {
		return none, err
	}
	link := contracts.ShareLink{ID: id, PageID: pageID, ExpiresAt: spec.ExpiresAt.UTC(), CreatedAt: now}
	hash := sha256.Sum256([]byte(spec.Token))
	created := entry(who, contracts.KindShareLink+"_create_requested", contracts.KindShareLink, link.ID)
	return link, s.d.Store.InsertLink(ctx, who.TenantID, link, hash[:], created)
}

func (s *OperationsService) revokeLink(ctx context.Context, who Actor, access ViewAccess, pageID, linkID string) error {
	if err := adminOnly(access); err != nil {
		return err
	}
	revoked := entry(who, contracts.KindShareLink+"_revoke_requested", contracts.KindShareLink, linkID)
	return s.d.Store.RevokeLink(ctx, who.TenantID, pageID, linkID, revoked)
}

func (s *OperationsService) pageView(ctx context.Context, tenantID, pageID string) (contracts.StatusView, error) {
	page, err := s.d.Store.Page(ctx, tenantID, pageID)
	if err != nil {
		return contracts.StatusView{}, err
	}
	status, err := s.ServiceStatus(ctx, tenantID)
	if err != nil {
		return contracts.StatusView{}, err
	}
	uptime, err := s.Uptime(ctx, tenantID, s.d.Settings.Overview.UptimeDays)
	if err != nil {
		return contracts.StatusView{}, err
	}
	return rules.PublicView(page, status, uptime), nil
}

func (s *OperationsService) sharedView(ctx context.Context, token string) (contracts.StatusView, error) {
	hash := sha256.Sum256([]byte(token))
	tenantID, pageID, err := s.d.Store.ResolveLink(ctx, hash[:])
	if err != nil {
		return contracts.StatusView{}, err
	}
	return s.PageView(ctx, tenantID, pageID)
}

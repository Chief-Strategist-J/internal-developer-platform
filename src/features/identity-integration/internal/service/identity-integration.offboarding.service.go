/*
ALGORITHM & ARCHITECTURE BLUEPRINT: OFFBOARDING SERVICE (V.3 role 05)

 1. Role:
    - Previews owned assets, schedules, cancels and executes offboarding: transfer, provider disable, suspend.
 2. Invariants:
    - No step runs while an owned asset has no active receiver; there is no override.
    - A failed step leaves PARTIAL_FAILED and every step is safe to repeat; zero inline comments below header.
*/
package service

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"internal-developer-platform/src/features/identity-integration/internal/contracts"
	"internal-developer-platform/src/features/identity-integration/internal/infrastructure/ports"
	"internal-developer-platform/src/shared/errors"
)

const (
	errOffboardSelf      = "you cannot offboard yourself"
	errOffboardMode      = "mode must be NOW, or SCHEDULED with a future executeAt"
	errBlockers          = "BLOCKERS_REMAINING: every owned item needs an active receiver with an email: "
	errOffboardExists    = "an offboarding is already scheduled for this member; cancel it first"
	errOffboardStale     = "the offboarding changed since it was read; reload and try again"
	errOffboardClosed    = "only a scheduled offboarding can be cancelled"
	errCancelReason      = "a cancel reason is required"
	errOffboardMissing   = "offboarding not found"
	errOwnershipMissing  = "no ownership source for category "
	errOwnedBeforeRemove = "this member is the sole owner of items; use Offboard to hand them over first"
	offboardReason       = "offboarded"
)

type OffboardCommand struct {
	TenantID string
	Actor    string
	UserID   string
	Request  contracts.OffboardingRequest
}

func (s *IdentityService) SetOwnership(source ports.OwnershipPort) {
	s.ownership = append(s.ownership, source)
}

func (s *IdentityService) offboardUser(ctx context.Context, tenantID, userID string) (contracts.IdentityUser, error) {
	u, err := s.repo.GetUserByID(ctx, tenantID, userID)
	if err != nil {
		return contracts.IdentityUser{}, err
	}
	if u == nil {
		return contracts.IdentityUser{}, errors.NewNotFoundError("user not found")
	}
	return *u, nil
}

func ownerKeys(u contracts.IdentityUser) []string {
	keys := []string{}
	for _, v := range []string{u.Email, u.Subject, u.ID, contracts.PrincipalID(u.Issuer, u.Subject)} {
		if v != "" {
			keys = append(keys, strings.ToLower(v))
		}
	}
	return keys
}

func (s *IdentityService) ownershipSource(category string) ports.OwnershipPort {
	i := slices.IndexFunc(s.ownership, func(p ports.OwnershipPort) bool { return p.Category() == category })
	if i < 0 {
		return nil
	}
	return s.ownership[i]
}

func (s *IdentityService) ownedBy(ctx context.Context, u contracts.IdentityUser) ([]contracts.OwnershipCategory, error) {
	out := []contracts.OwnershipCategory{}
	for _, key := range contracts.OwnershipCategories {
		category := contracts.OwnershipCategory{Key: key, Items: []contracts.OwnedAsset{}}
		if source := s.ownershipSource(key); source != nil {
			items, err := source.Owned(ctx, u.TenantID, ownerKeys(u))
			if err != nil {
				return nil, err
			}
			category.Recorded, category.Items = true, items
		}
		out = append(out, category)
	}
	return out, nil
}

func (s *IdentityService) PreviewOffboarding(ctx context.Context, tenantID, userID string) (contracts.OffboardingPreview, error) {
	return observed(ctx, "preview_offboarding", func(ctx context.Context) (contracts.OffboardingPreview, error) {
		u, err := s.offboardUser(ctx, tenantID, userID)
		if err != nil {
			return contracts.OffboardingPreview{}, err
		}
		out := contracts.OffboardingPreview{UserID: u.ID, DisplayName: u.DisplayName, Email: u.Email,
			Groups: append([]string{}, u.Groups...), Roles: append([]string{}, u.Roles...)}
		if out.Categories, err = s.ownedBy(ctx, u); err != nil {
			return out, err
		}
		return out, s.describeOffboarding(ctx, u, &out)
	})
}

func (s *IdentityService) describeOffboarding(ctx context.Context, u contracts.IdentityUser, out *contracts.OffboardingPreview) error {
	var err error
	if out.Title, out.ManagerID, err = s.repo.GetMemberTitle(ctx, u.TenantID, u.ID); err != nil {
		return err
	}
	if out.ActiveSessions, err = s.activeSessions(ctx, u.TenantID, u.ID); err != nil {
		return err
	}
	conn, err := s.AdminConnection(ctx, u.TenantID)
	if err != nil {
		return err
	}
	out.IdentityProviderConnected = conn.Configured
	out.Offboarding, err = s.repo.GetOffboarding(ctx, u.TenantID, u.ID)
	return err
}

func (s *IdentityService) activeSessions(ctx context.Context, tenantID, userID string) (int, error) {
	sessions, err := s.ListUserSessions(ctx, tenantID, userID)
	now, count := s.currentTime(), 0
	for _, sess := range sessions {
		if sess.RevokedAt == nil && sess.ExpiresAt.After(now) {
			count++
		}
	}
	return count, err
}

func (s *IdentityService) receiver(ctx context.Context, leaving contracts.IdentityUser, id string) (string, error) {
	if id == "" || id == leaving.ID {
		return "", nil
	}
	u, err := s.repo.GetUserByID(ctx, leaving.TenantID, id)
	if err != nil || u == nil || u.Status != contracts.UserStatusActive {
		return "", err
	}
	return u.Email, nil
}

type plannedTransfer struct {
	source ports.OwnershipPort
	move   contracts.OwnerTransfer
}

func (s *IdentityService) planTransfers(ctx context.Context, u contracts.IdentityUser,
	chosen []contracts.OffboardingTransfer) ([]plannedTransfer, error) {
	categories, err := s.ownedBy(ctx, u)
	if err != nil {
		return nil, err
	}
	plan, blocked := []plannedTransfer{}, []string{}
	for _, c := range categories {
		for _, item := range c.Items {
			to, err := s.receiver(ctx, u, receiverFor(chosen, c.Key, item.ID))
			if err != nil {
				return nil, err
			}
			if to == "" {
				blocked = append(blocked, item.Name)
				continue
			}
			plan = append(plan, plannedTransfer{s.ownershipSource(c.Key), contracts.OwnerTransfer{AssetID: item.ID, From: ownerKeys(u), To: to}})
		}
	}
	if len(blocked) > 0 {
		return nil, errors.NewConflictError(errBlockers + strings.Join(blocked, ", "))
	}
	return plan, nil
}

func receiverFor(chosen []contracts.OffboardingTransfer, category, assetID string) string {
	for _, t := range chosen {
		if t.Category == category && t.AssetID == assetID {
			return t.ReceiverID
		}
	}
	return ""
}

func (s *IdentityService) offboardingRecord(cmd OffboardCommand) (contracts.Offboarding, error) {
	now := s.currentTime().UTC()
	record := contracts.Offboarding{TenantID: cmd.TenantID, ID: newID("off"), UserID: cmd.UserID, CreatedBy: cmd.Actor,
		Transfers: append([]contracts.OffboardingTransfer{}, cmd.Request.Transfers...)}
	at := cmd.Request.ExecuteAt
	switch {
	case cmd.Request.Mode == contracts.OffboardingNow:
		record.Status, record.ExecuteAt = contracts.OffboardingRunning, now
	case cmd.Request.Mode == contracts.OffboardingAt && at != nil && at.After(now):
		record.Status, record.ExecuteAt = contracts.OffboardingScheduled, at.UTC().Truncate(time.Second)
	default:
		return record, errors.NewValidationError(errOffboardMode).At("mode")
	}
	return record, nil
}

func (s *IdentityService) ScheduleOffboarding(ctx context.Context, cmd OffboardCommand) (contracts.Offboarding, error) {
	return observed(ctx, "schedule_offboarding", func(ctx context.Context) (contracts.Offboarding, error) {
		record, err := s.offboardingRecord(cmd)
		if err != nil {
			return record, err
		}
		u, err := s.offboardUser(ctx, cmd.TenantID, cmd.UserID)
		if err != nil {
			return record, err
		}
		if cmd.Actor == u.ID || cmd.Actor == contracts.PrincipalID(u.Issuer, u.Subject) {
			return record, errors.NewForbiddenError(errOffboardSelf)
		}
		if _, err := s.planTransfers(ctx, u, record.Transfers); err != nil {
			return record, err
		}
		if record, err = s.storeOffboarding(ctx, record); err != nil || record.Status != contracts.OffboardingRunning {
			return record, err
		}
		return s.executeOffboarding(ctx, record)
	})
}

func (s *IdentityService) storeOffboarding(ctx context.Context, record contracts.Offboarding) (contracts.Offboarding, error) {
	version, saved, err := s.repo.SaveOffboarding(ctx, record)
	if err != nil {
		return record, err
	}
	if !saved {
		return record, errors.NewConflictError(errOffboardExists)
	}
	record.Version = version
	s.audit(ctx, auditRecordInput{tenantID: record.TenantID, actor: record.CreatedBy, evType: "offboarding.scheduled",
		target: record.UserID, detail: record.ExecuteAt.Format(time.RFC3339)})
	return record, nil
}

func (s *IdentityService) updateOffboarding(ctx context.Context, record contracts.Offboarding) (contracts.Offboarding, error) {
	version, saved, err := s.repo.UpdateOffboarding(ctx, record)
	if err != nil {
		return record, err
	}
	if !saved {
		return record, errors.NewPreconditionFailedError(errOffboardStale)
	}
	record.Version = version
	return record, nil
}

func (s *IdentityService) CancelOffboarding(ctx context.Context, cmd OffboardCommand, reason string, version int64) (contracts.Offboarding, error) {
	return observed(ctx, "cancel_offboarding", func(ctx context.Context) (contracts.Offboarding, error) {
		if strings.TrimSpace(reason) == "" {
			return contracts.Offboarding{}, errors.NewValidationError(errCancelReason).At("reason")
		}
		found, err := s.repo.GetOffboarding(ctx, cmd.TenantID, cmd.UserID)
		switch {
		case err != nil:
			return contracts.Offboarding{}, err
		case found == nil:
			return contracts.Offboarding{}, errors.NewNotFoundError(errOffboardMissing)
		case found.Status != contracts.OffboardingScheduled:
			return *found, errors.NewConflictError(errOffboardClosed)
		}
		found.Status, found.CancelReason, found.Version = contracts.OffboardingCancelled, strings.TrimSpace(reason), version
		record, err := s.updateOffboarding(ctx, *found)
		if err == nil {
			s.audit(ctx, auditRecordInput{tenantID: cmd.TenantID, actor: cmd.Actor, evType: "offboarding.cancelled", target: cmd.UserID, detail: reason})
		}
		return record, err
	})
}

func (s *IdentityService) RunDueOffboardings(ctx context.Context) error {
	return s.observe(ctx, "run_due_offboardings", func(ctx context.Context) error {
		due, err := s.repo.DueOffboardings(ctx)
		if err != nil {
			return err
		}
		var failed error
		for _, d := range due {
			if err := s.runDue(ctx, d.TenantID, d.UserID); err != nil {
				failed = err
			}
		}
		return failed
	})
}

func (s *IdentityService) runDue(ctx context.Context, tenantID, userID string) error {
	record, err := s.repo.GetOffboarding(ctx, tenantID, userID)
	if err != nil || record == nil || record.Status != contracts.OffboardingScheduled {
		return err
	}
	record.Status = contracts.OffboardingRunning
	claimed, err := s.updateOffboarding(ctx, *record)
	if err != nil {
		return err
	}
	_, err = s.executeOffboarding(ctx, claimed)
	return err
}

func (s *IdentityService) executeOffboarding(ctx context.Context, record contracts.Offboarding) (contracts.Offboarding, error) {
	step, err := s.offboardingSteps(ctx, record)
	record.Status = contracts.OffboardingCompleted
	event := auditRecordInput{tenantID: record.TenantID, actor: record.CreatedBy, evType: "offboarding.completed", target: record.UserID}
	if err != nil {
		record.Status, record.FailedStep, record.Failure = contracts.OffboardingPartialFailed, step, err.Error()
		event.evType, event.detail = "offboarding.partial_failed", step+": "+err.Error()
	}
	s.audit(ctx, event)
	return s.updateOffboarding(ctx, record)
}

func (s *IdentityService) offboardingSteps(ctx context.Context, record contracts.Offboarding) (string, error) {
	u, err := s.offboardUser(ctx, record.TenantID, record.UserID)
	if err != nil {
		return "member", err
	}
	plan, err := s.planTransfers(ctx, u, record.Transfers)
	if err != nil {
		return "blockers", err
	}
	if step, err := s.applyTransfers(ctx, record, plan); err != nil {
		return step, err
	}
	if err := s.disableAtProvider(ctx, record.CreatedBy, u); err != nil {
		return "identity_provider", err
	}
	return "suspend", s.endAccess(ctx, record.CreatedBy, u)
}

func (s *IdentityService) applyTransfers(ctx context.Context, record contracts.Offboarding, plan []plannedTransfer) (string, error) {
	for _, p := range plan {
		step := fmt.Sprintf("transfer %s %s", p.source.Category(), p.move.AssetID)
		if err := p.source.Transfer(ctx, record.TenantID, p.move); err != nil {
			return step, err
		}
		s.audit(ctx, auditRecordInput{tenantID: record.TenantID, actor: record.CreatedBy, evType: "offboarding.transferred", target: p.move.AssetID, detail: p.move.To})
	}
	return "", nil
}

func (s *IdentityService) disableAtProvider(ctx context.Context, actor string, u contracts.IdentityUser) error {
	conn, err := s.AdminConnection(ctx, u.TenantID)
	if err != nil || !conn.Configured || !strings.HasSuffix(strings.TrimRight(u.Issuer, "/"), "/realms/"+conn.Realm) {
		return err
	}
	session, _, err := s.adminSession(ctx, u.TenantID)
	if err != nil {
		return err
	}
	if err := session.Offboard(ctx, u.Subject); err != nil {
		return err
	}
	s.audit(ctx, auditRecordInput{tenantID: u.TenantID, actor: actor, evType: "offboarding.provider_disabled", target: u.ID})
	return nil
}

func (s *IdentityService) endAccess(ctx context.Context, actor string, u contracts.IdentityUser) error {
	if u.Status == contracts.UserStatusSuspended {
		return s.revokeAccess(ctx, u.TenantID, u.Issuer, u.Subject, offboardReason)
	}
	return s.SuspendUser(ctx, contracts.SuspendUserRequest{TenantID: u.TenantID, UserID: u.ID, Actor: actor, Reason: offboardReason})
}

func (s *IdentityService) RemoveUser(ctx context.Context, req contracts.SuspendUserRequest) error {
	return s.observe(ctx, "remove_user", func(ctx context.Context) error {
		u, err := s.offboardUser(ctx, req.TenantID, req.UserID)
		if err != nil {
			return err
		}
		categories, err := s.ownedBy(ctx, u)
		if err != nil {
			return err
		}
		if slices.ContainsFunc(categories, func(c contracts.OwnershipCategory) bool { return len(c.Items) > 0 }) {
			return errors.NewConflictError(errOwnedBeforeRemove)
		}
		return s.SuspendUser(ctx, req)
	})
}

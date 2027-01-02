package service

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"go.opentelemetry.io/otel/attribute"

	rbacContracts "internal-developer-platform/src/features/role-based-access-control/internal/contracts"
	"internal-developer-platform/src/features/role-based-access-control/internal/domain/rules"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/ids"
)

const errNoRequestRepo = "access request repository is not configured"

func accessOp[T any](ctx context.Context, s *RBACService, op string, caller rbacContracts.Subject, fn func(ctx context.Context) (T, error)) (T, error) {
	return instrument.SpanResult(ctx, rbacSpanPrefix+"."+op, func(ctx context.Context) (T, error) {
		if s.requests == nil || caller.TenantID == "" || caller.ID == "" {
			var zero T
			return zero, errors.NewInternalError(errNoRequestRepo)
		}
		return fn(ctx)
	}, attribute.String("tenant_id", caller.TenantID))
}

func (s *RBACService) canApprove(ctx context.Context, caller rbacContracts.Subject) bool {
	return s.holder(ctx, caller)(rbacContracts.Permission{Resource: rbacContracts.ResourceAuth, Action: rbacContracts.ActionWrite})
}

// requestScope limits people who cannot approve to their own requests.
func (s *RBACService) requestScope(ctx context.Context, caller rbacContracts.Subject) string {
	if s.canApprove(ctx, caller) {
		return ""
	}
	return caller.ID
}

func (s *RBACService) rolePermissions(ctx context.Context, tenantID string, name rbacContracts.RoleName) ([]rbacContracts.Permission, error) {
	roles, err := s.listRoles(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(roles, func(r rbacContracts.RoleRecord) bool { return r.Name == name })
	if i < 0 {
		return nil, errors.NewValidationError("role does not exist").At("roleName")
	}
	return roles[i].Permissions, nil
}

func (s *RBACService) FileAccessRequest(ctx context.Context, caller rbacContracts.Subject, in rbacContracts.FileAccessRequest) (rbacContracts.AccessRequest, error) {
	return accessOp(ctx, s, "file_access_request", caller, func(ctx context.Context) (rbacContracts.AccessRequest, error) {
		var none rbacContracts.AccessRequest
		in.Target, in.Reason = strings.TrimSpace(in.Target), strings.TrimSpace(in.Reason)
		if err := rules.ValidateAccessRequest(in); err != nil {
			return none, err
		}
		if _, err := s.rolePermissions(ctx, caller.TenantID, in.RoleName); err != nil {
			return none, err
		}
		settings, err := s.requests.GetAccessSettings(ctx, caller.TenantID)
		if err != nil {
			return none, err
		}
		held := make([]string, len(caller.Roles))
		for i, role := range caller.Roles {
			held[i] = string(role)
		}
		record := rbacContracts.AccessRequest{
			ID: "areq-" + ids.Hex(13), RequesterID: caller.ID, CurrentRoles: strings.Join(held, ", "), RoleName: in.RoleName,
			Target: in.Target, Reason: in.Reason, DurationSeconds: in.DurationSeconds, Status: rbacContracts.RequestPending,
			Version: 1, CreatedAt: time.Now().UTC(),
		}
		if days := settings.RequestExpiryDays; days != nil {
			expires := record.CreatedAt.AddDate(0, 0, *days)
			record.ExpiresAt = &expires
		}
		err = s.runInUnitOfWork(ctx, caller.TenantID, func(txCtx context.Context) error {
			if err := s.requests.InsertAccessRequest(txCtx, caller.TenantID, record); err != nil {
				return err
			}
			return s.auditRole(txCtx, caller, rbacContracts.ActionWrite, fmt.Sprintf("access request %s filed for role %s", record.ID, record.RoleName))
		})
		return record, err
	})
}

// DecideAccessRequest moves a pending request to status; approval grants the access in the same transaction.
func (s *RBACService) DecideAccessRequest(ctx context.Context, caller rbacContracts.Subject, id, status, reason string, version int64) (rbacContracts.AccessRequest, error) {
	return accessOp(ctx, s, "decide_access_request", caller, func(ctx context.Context) (rbacContracts.AccessRequest, error) {
		req, err := s.requests.GetAccessRequest(ctx, caller.TenantID, id)
		if err != nil {
			return req, err
		}
		if err := s.checkDecision(ctx, caller, req, status); err != nil {
			return req, err
		}
		err = s.runInUnitOfWork(ctx, caller.TenantID, func(txCtx context.Context) error {
			changed, err := s.requests.DecideAccessRequest(txCtx, caller.TenantID, id, status, caller.ID, strings.TrimSpace(reason), version)
			if err != nil {
				return err
			}
			if !changed {
				return errors.NewPreconditionFailedError("the request changed, expired or was already decided")
			}
			if status == rbacContracts.RequestApproved {
				if err := s.grantRequested(txCtx, caller, req); err != nil {
					return err
				}
			}
			return s.auditRole(txCtx, caller, rbacContracts.ActionWrite, fmt.Sprintf("access request %s of %s for role %s: %s to %s", id, req.RequesterID, req.RoleName, req.Status, status))
		})
		if err != nil {
			return req, err
		}
		if s.permitCache != nil {
			s.permitCache.invalidateSubject(req.RequesterID)
		}
		req.Status, req.DecidedBy, req.Version = status, caller.ID, version+1
		return req, nil
	})
}

func (s *RBACService) checkDecision(ctx context.Context, caller rbacContracts.Subject, req rbacContracts.AccessRequest, status string) error {
	if status == rbacContracts.RequestCancelled {
		if req.RequesterID != caller.ID {
			return errors.NewForbiddenError("only the requester can cancel a request")
		}
		return nil
	}
	permissions, err := s.rolePermissions(ctx, caller.TenantID, req.RoleName)
	if err != nil {
		return err
	}
	return rules.CheckAccessDecision(caller, req, permissions, s.holder(ctx, caller))
}

// grantRequested writes the grant directly: the second person has been checked, so the one-person refusals do not apply.
func (s *RBACService) grantRequested(ctx context.Context, approver rbacContracts.Subject, req rbacContracts.AccessRequest) error {
	if req.DurationSeconds == nil {
		return s.persistUserBinding(ctx, rbacContracts.UserBindingRecord{
			SubjectID: req.RequesterID, TenantID: approver.TenantID, RoleName: req.RoleName, CreatedAt: time.Now().UTC(),
		})
	}
	record := buildInitialGrantRecord(rbacContracts.AccessGrantRequest{
		ID: "grant-" + ids.Hex(13), TenantID: approver.TenantID, SubjectID: req.RequesterID, TargetNamespace: req.Target,
		Role: string(req.RoleName), Reason: req.Reason, DurationSeconds: *req.DurationSeconds, IdempotencyKey: req.ID,
	}, time.Now().UTC())
	record.ApprovedBy = approver.ID
	return s.persistGrant(ctx, record)
}

func (s *RBACService) ListAccessRequests(ctx context.Context, caller rbacContracts.Subject, status, cursor string, limit int) ([]rbacContracts.AccessRequest, error) {
	return accessOp(ctx, s, "list_access_requests", caller, func(ctx context.Context) ([]rbacContracts.AccessRequest, error) {
		return s.requests.ListAccessRequests(ctx, caller.TenantID, s.requestScope(ctx, caller), status, cursor, limit)
	})
}

func (s *RBACService) AccessSummary(ctx context.Context, caller rbacContracts.Subject) (rbacContracts.AccessSummary, error) {
	return accessOp(ctx, s, "access_summary", caller, func(ctx context.Context) (rbacContracts.AccessSummary, error) {
		scope := s.requestScope(ctx, caller)
		counts, err := s.requests.CountAccessRequests(ctx, caller.TenantID, scope)
		if err != nil {
			return rbacContracts.AccessSummary{}, err
		}
		settings, err := s.requests.GetAccessSettings(ctx, caller.TenantID)
		return rbacContracts.AccessSummary{
			Pending: counts[rbacContracts.RequestPending], Approved: counts[rbacContracts.RequestApproved],
			Declined: counts[rbacContracts.RequestDeclined], CanApprove: scope == "", Settings: settings,
		}, err
	})
}

func (s *RBACService) SaveAccessSettings(ctx context.Context, caller rbacContracts.Subject, in rbacContracts.AccessSettings) (rbacContracts.AccessSettings, error) {
	return accessOp(ctx, s, "save_access_settings", caller, func(ctx context.Context) (rbacContracts.AccessSettings, error) {
		for field, v := range map[string]*int{"requestExpiryDays": in.RequestExpiryDays, "guestMaxLifetimeDays": in.GuestMaxLifetimeDays,
			"endingSoonDays": in.EndingSoonDays, "undoWindowMinutes": in.UndoWindowMinutes} {
			if v != nil && *v <= 0 {
				return in, errors.NewValidationError("a setting must be a positive number or empty").At(field)
			}
		}
		err := s.runInUnitOfWork(ctx, caller.TenantID, func(txCtx context.Context) error {
			changed, err := s.requests.SaveAccessSettings(txCtx, caller.TenantID, caller.ID, in)
			if err != nil {
				return err
			}
			if !changed {
				return errors.NewPreconditionFailedError("the settings changed since they were read")
			}
			return s.auditRole(txCtx, caller, rbacContracts.ActionWrite, "access settings saved")
		})
		if err != nil {
			return in, err
		}
		return s.requests.GetAccessSettings(ctx, caller.TenantID)
	})
}

func (s *RBACService) ListGuestGrants(ctx context.Context, caller rbacContracts.Subject, cursor string, limit int) ([]rbacContracts.GuestGrant, error) {
	return accessOp(ctx, s, "list_guest_grants", caller, func(ctx context.Context) ([]rbacContracts.GuestGrant, error) {
		return s.requests.ListGuestGrants(ctx, caller.TenantID, cursor, limit)
	})
}

// ExtendGuests previews when apply is false; each grant reports its own outcome.
func (s *RBACService) ExtendGuests(ctx context.Context, caller rbacContracts.Subject, in rbacContracts.BulkGrantsRequest, apply bool) (rbacContracts.ExtensionResult, error) {
	return accessOp(ctx, s, "extend_guests", caller, func(ctx context.Context) (rbacContracts.ExtensionResult, error) {
		var none rbacContracts.ExtensionResult
		if len(in.GrantIDs) == 0 || in.Days <= 0 {
			return none, errors.NewValidationError("grantIds and a positive number of days are required").At("grantIds", "days")
		}
		settings, err := s.requests.GetAccessSettings(ctx, caller.TenantID)
		if err != nil {
			return none, err
		}
		if settings.GuestMaxLifetimeDays == nil {
			return none, errors.NewConflictError("set the maximum guest lifetime before extending access")
		}
		if in.Days > *settings.GuestMaxLifetimeDays {
			return none, errors.NewValidationError(fmt.Sprintf("days must be at most %d, the maximum guest lifetime", *settings.GuestMaxLifetimeDays)).At("days")
		}
		guests, err := s.requests.ListGuestGrants(ctx, caller.TenantID, "", 0)
		if err != nil {
			return none, err
		}
		plan := rules.PlanExtension(guests, in.GrantIDs, in.Days, *settings.GuestMaxLifetimeDays, caller.ID)
		if !apply || plan.Renewed == 0 {
			return plan, nil
		}
		plan.BatchID = "gext-" + ids.Hex(13)
		if minutes := settings.UndoWindowMinutes; minutes != nil {
			until := time.Now().UTC().Add(time.Duration(*minutes) * time.Minute)
			plan.UndoUntil = &until
		}
		err = s.runInUnitOfWork(ctx, caller.TenantID, func(txCtx context.Context) error {
			return s.applyExtension(txCtx, caller, guests, &plan)
		})
		return plan, err
	})
}

func (s *RBACService) applyExtension(ctx context.Context, caller rbacContracts.Subject, guests []rbacContracts.GuestGrant, plan *rbacContracts.ExtensionResult) error {
	for i := range plan.Items {
		item := &plan.Items[i]
		if item.Outcome != rbacContracts.ExtensionRenewed {
			continue
		}
		g := guests[slices.IndexFunc(guests, func(g rbacContracts.GuestGrant) bool { return g.ID == item.GrantID })]
		changed, err := s.requests.ExtendGrant(ctx, caller.TenantID, plan.BatchID, caller.ID, g, *item.NewExpiresAt, plan.UndoUntil)
		if err != nil {
			return err
		}
		if !changed {
			item.Outcome, item.NewExpiresAt = rbacContracts.ExtensionStale, nil
			plan.Renewed--
			plan.StillEnding++
			continue
		}
		if err := s.auditRole(ctx, caller, rbacContracts.ActionWrite, fmt.Sprintf("grant %s of %s extended: %s to %s", g.ID, g.SubjectID, g.ExpiresAt.Format(time.RFC3339), item.NewExpiresAt.Format(time.RFC3339))); err != nil {
			return err
		}
	}
	return nil
}

func (s *RBACService) UndoExtension(ctx context.Context, caller rbacContracts.Subject, batchID string) (int64, error) {
	return accessOp(ctx, s, "undo_extension", caller, func(ctx context.Context) (restored int64, err error) {
		err = s.runInUnitOfWork(ctx, caller.TenantID, func(txCtx context.Context) error {
			restored, err = s.requests.UndoExtensions(txCtx, caller.TenantID, batchID)
			if err != nil {
				return err
			}
			if restored == 0 {
				return errors.NewConflictError("nothing left to undo for this batch")
			}
			return s.auditRole(txCtx, caller, rbacContracts.ActionWrite, fmt.Sprintf("extension batch %s undone for %d grants", batchID, restored))
		})
		return restored, err
	})
}

func (s *RBACService) RevokeGuests(ctx context.Context, caller rbacContracts.Subject, grantIDs []string) (rbacContracts.ExtensionResult, error) {
	return accessOp(ctx, s, "revoke_guests", caller, func(ctx context.Context) (rbacContracts.ExtensionResult, error) {
		out := rbacContracts.ExtensionResult{Items: []rbacContracts.ExtensionItem{}}
		if len(grantIDs) == 0 {
			return out, errors.NewValidationError("grantIds are required").At("grantIds")
		}
		err := s.runInUnitOfWork(ctx, caller.TenantID, func(txCtx context.Context) error {
			for _, id := range grantIDs {
				changed, err := s.requests.RevokeGuestGrant(txCtx, caller.TenantID, id, caller.ID)
				if err != nil {
					return err
				}
				item := rbacContracts.ExtensionItem{GrantID: id, Outcome: rbacContracts.ExtensionStale}
				if changed {
					item.Outcome = rbacContracts.ExtensionRevoked
					out.Revoked++
					if err := s.auditRole(txCtx, caller, rbacContracts.ActionDelete, fmt.Sprintf("grant %s revoked", id)); err != nil {
						return err
					}
				}
				out.Items = append(out.Items, item)
			}
			return nil
		})
		return out, err
	})
}

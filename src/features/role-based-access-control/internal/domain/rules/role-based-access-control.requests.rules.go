package rules

import (
	"fmt"
	"slices"
	"strings"
	"time"

	rbacContracts "internal-developer-platform/src/features/role-based-access-control/internal/contracts"
	"internal-developer-platform/src/shared/errors"
)

const (
	maxRequestTargetLength = 64
	hoursPerDay            = 24
)

// RequireRequestQueue refuses every one-person way of granting PlatformAdmin.
func RequireRequestQueue(role rbacContracts.RoleName) error {
	if role == rbacContracts.RolePlatformAdmin {
		return errors.NewForbiddenError("PlatformAdmin needs a second person: file an access request and let another administrator approve it")
	}
	return nil
}

func ValidateAccessRequest(in rbacContracts.FileAccessRequest) error {
	if in.RoleName == "" || strings.TrimSpace(in.Reason) == "" {
		return errors.NewValidationError("roleName and reason are required").At("roleName", "reason")
	}
	if len(in.Target) > maxRequestTargetLength {
		return errors.NewValidationError(fmt.Sprintf("target allows at most %d characters", maxRequestTargetLength)).At("target")
	}
	if d := in.DurationSeconds; d != nil && (*d <= 0 || *d > MaxJITSessionDurationSeconds || strings.TrimSpace(in.Target) == "") {
		return errors.NewValidationError("a temporary request needs a target and a duration of at most 4 hours").At("target", "durationSeconds")
	}
	return nil
}

// CheckAccessDecision lets another person decide only a role whose permissions that person holds.
func CheckAccessDecision(approver rbacContracts.Subject, req rbacContracts.AccessRequest, permissions []rbacContracts.Permission, holds func(rbacContracts.Permission) bool) error {
	if approver.ID == "" || approver.ID == req.RequesterID {
		return errors.NewForbiddenError("you cannot decide your own access request")
	}
	if req.RoleName == rbacContracts.RolePlatformAdmin && !slices.Contains(approver.Roles, rbacContracts.RolePlatformAdmin) {
		return errors.NewForbiddenError("only a PlatformAdmin can decide a PlatformAdmin request")
	}
	if !holds(rbacContracts.Permission{Resource: rbacContracts.ResourceAuth, Action: rbacContracts.ActionWrite}) ||
		slices.ContainsFunc(permissions, func(p rbacContracts.Permission) bool { return !holds(p) }) {
		return errors.NewForbiddenError("you cannot grant more access than you hold")
	}
	return nil
}

// PlanExtension says what adding days to each selected guest grant would do, without changing anything.
func PlanExtension(guests []rbacContracts.GuestGrant, selected []string, days int, maxLifetimeDays int, actor string) rbacContracts.ExtensionResult {
	out := rbacContracts.ExtensionResult{Items: []rbacContracts.ExtensionItem{}}
	active := 0
	for _, g := range guests {
		if g.Status == "ACTIVE" {
			active++
		} else {
			out.Revoked++
		}
	}
	for _, id := range slices.Compact(slices.Sorted(slices.Values(selected))) {
		item := rbacContracts.ExtensionItem{GrantID: id, Outcome: rbacContracts.ExtensionNotActive}
		if i := slices.IndexFunc(guests, func(g rbacContracts.GuestGrant) bool { return g.ID == id }); i >= 0 {
			g := guests[i]
			next := g.ExpiresAt.Add(time.Duration(days*hoursPerDay) * time.Hour)
			switch {
			case g.Status != "ACTIVE":
				item.Outcome = rbacContracts.ExtensionRevoked
			case g.SubjectID == actor:
				item.Outcome = rbacContracts.ExtensionOwnGrant
			case next.Sub(g.CreatedAt) > time.Duration(maxLifetimeDays*hoursPerDay)*time.Hour:
				item.Outcome = rbacContracts.ExtensionTooLong
			default:
				item.Outcome, item.NewExpiresAt = rbacContracts.ExtensionRenewed, &next
				out.Renewed++
			}
		}
		out.Items = append(out.Items, item)
	}
	out.StillEnding = active - out.Renewed
	return out
}

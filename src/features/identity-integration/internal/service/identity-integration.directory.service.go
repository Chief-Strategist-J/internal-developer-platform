/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ORG DIRECTORY SERVICE (V.3 role 05)

 1. Role:
    - Reads the org directory and saves the profile fields people enter about a member.
 2. Invariants:
    - Reporting lines never loop; versioned writes; zero inline comments below header.
*/
package service

import (
	"context"
	"time"

	"internal-developer-platform/src/features/identity-integration/internal/contracts"
	"internal-developer-platform/src/shared/errors"
)

const (
	errTimezone     = "the time zone must be an IANA name such as Europe/Paris"
	errJoinedOn     = "the join date must be written as YYYY-MM-DD"
	errManagerLoop  = "this manager would make the reporting line loop"
	errProfileStale = "the profile changed since it was read; reload and save again"
)

func (s *IdentityService) ListOrg(ctx context.Context, tenantID, principal, cursor string, limit int) ([]contracts.OrgPerson, error) {
	return observed(ctx, "list_org", func(ctx context.Context) ([]contracts.OrgPerson, error) {
		return s.repo.ListOrg(ctx, tenantID, principal, cursor, limit)
	})
}

func checkProfile(p contracts.MemberProfile) error {
	if p.Timezone != "" {
		if _, err := time.LoadLocation(p.Timezone); err != nil {
			return errors.NewValidationError(errTimezone).At("timezone")
		}
	}
	if p.JoinedOn != "" {
		if _, err := time.Parse(time.DateOnly, p.JoinedOn); err != nil {
			return errors.NewValidationError(errJoinedOn).At("joinedOn")
		}
	}
	return nil
}

func (s *IdentityService) checkManager(ctx context.Context, tenantID, userID, managerID string) error {
	seen := map[string]bool{userID: true}
	for id := managerID; id != ""; {
		if seen[id] {
			return errors.NewValidationError(errManagerLoop).At("managerId")
		}
		seen[id] = true
		next, err := s.repo.GetManagerID(ctx, tenantID, id)
		if err != nil {
			return err
		}
		id = next
	}
	return nil
}

func (s *IdentityService) SaveProfile(ctx context.Context, tenantID, actor, userID string, p contracts.MemberProfile) (contracts.MemberProfile, error) {
	return observed(ctx, "save_profile", func(ctx context.Context) (contracts.MemberProfile, error) {
		if err := checkProfile(p); err != nil {
			return p, err
		}
		if err := s.checkManager(ctx, tenantID, userID, p.ManagerID); err != nil {
			return p, err
		}
		version, saved, err := s.repo.SaveProfile(ctx, tenantID, actor, userID, p)
		if err != nil {
			return p, err
		}
		if !saved {
			return p, errors.NewConflictError(errProfileStale)
		}
		p.Version = version
		s.audit(ctx, auditRecordInput{tenantID: tenantID, actor: actor, evType: "member.profile_saved", target: userID})
		return p, nil
	})
}

/*
ALGORITHM & ARCHITECTURE BLUEPRINT: MEMBER DIRECTORY SERVICE (V.3 role 05)

 1. Role:
    - Member list and summary, tenant member settings, seat limit and own profile photo.
 2. Invariants:
    - No default for any tenant setting; photo type decided by content; zero inline comments below header.
*/
package service

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"internal-developer-platform/src/features/identity-integration/internal/contracts"
	"internal-developer-platform/src/shared/errors"
)

const (
	errPhotoSizeUnset  = "photo upload is disabled: an admin must set the maximum photo size in member settings"
	errPhotoType       = "the photo must be a PNG, JPEG or WebP image"
	errNoMemberRecord  = "no member record for the signed-in user"
	errPhotoNotFound   = "photo not found"
	errSettingsChanged = "member settings changed since they were read; reload and save again"
	errSettingsValue   = "seat limit and maximum photo size must be positive when set"
)

func (s *IdentityService) ListMembers(ctx context.Context, f contracts.MemberFilter) ([]contracts.Member, error) {
	return observed(ctx, "list_members", func(ctx context.Context) ([]contracts.Member, error) {
		return s.repo.ListMembers(ctx, f)
	})
}

func (s *IdentityService) ListDirectory(ctx context.Context, tenantID, cursor string, limit int) ([]contracts.DirectoryEntry, error) {
	return observed(ctx, "list_directory", func(ctx context.Context) ([]contracts.DirectoryEntry, error) {
		return s.repo.ListDirectory(ctx, tenantID, cursor, limit)
	})
}

func (s *IdentityService) SummarizeMembers(ctx context.Context, tenantID string) (contracts.MemberSummary, error) {
	return observed(ctx, "summarize_members", func(ctx context.Context) (contracts.MemberSummary, error) {
		return s.repo.SummarizeMembers(ctx, tenantID)
	})
}

func (s *IdentityService) SaveMemberSettings(ctx context.Context, tenantID, actor string, in contracts.MemberSettings) (contracts.MemberSettings, error) {
	return observed(ctx, "save_member_settings", func(ctx context.Context) (contracts.MemberSettings, error) {
		if (in.SeatLimit != nil && *in.SeatLimit <= 0) || (in.MaxPhotoBytes != nil && *in.MaxPhotoBytes <= 0) {
			return in, errors.NewValidationError(errSettingsValue)
		}
		version, saved, err := s.repo.SaveMemberSettings(ctx, tenantID, actor, in)
		if err != nil {
			return in, err
		}
		if !saved {
			return in, errors.NewConflictError(errSettingsChanged)
		}
		in.Version = version
		s.audit(ctx, auditRecordInput{tenantID: tenantID, actor: actor, evType: "member.settings_saved", target: tenantID})
		return in, nil
	})
}

func (s *IdentityService) requireFreeSeat(ctx context.Context, tenantID string) error {
	summary, err := s.repo.SummarizeMembers(ctx, tenantID)
	if err != nil {
		return err
	}
	if limit := summary.Settings.SeatLimit; limit != nil && summary.Active+summary.Invited >= *limit {
		return errors.NewConflictError(fmt.Sprintf("seat limit reached: %d of %d seats used", summary.Active+summary.Invited, *limit))
	}
	return nil
}

func (s *IdentityService) ownMemberID(ctx context.Context, tenantID, principal string) (string, error) {
	id, err := s.repo.FindMemberID(ctx, tenantID, principal)
	if err == nil && id == "" {
		err = errors.NewNotFoundError(errNoMemberRecord)
	}
	return id, err
}

func (s *IdentityService) checkPhoto(ctx context.Context, tenantID string, data []byte) (string, error) {
	settings, err := s.repo.GetMemberSettings(ctx, tenantID)
	if err != nil {
		return "", err
	}
	if settings.MaxPhotoBytes == nil {
		return "", errors.NewConflictError(errPhotoSizeUnset)
	}
	if int64(len(data)) > *settings.MaxPhotoBytes {
		return "", errors.NewValidationError(fmt.Sprintf("the photo is %d bytes; the limit is %d bytes", len(data), *settings.MaxPhotoBytes))
	}
	contentType := photoContentType(data)
	if !slices.Contains(contracts.PhotoContentTypes, contentType) {
		return "", errors.NewValidationError(errPhotoType)
	}
	return contentType, nil
}

func (s *IdentityService) SaveOwnPhoto(ctx context.Context, tenantID, principal string, data []byte) error {
	return s.observe(ctx, "save_own_photo", func(ctx context.Context) error {
		id, err := s.ownMemberID(ctx, tenantID, principal)
		if err != nil {
			return err
		}
		contentType, err := s.checkPhoto(ctx, tenantID, data)
		if err != nil {
			return err
		}
		if err := s.repo.SaveMemberPhoto(ctx, tenantID, id, contracts.MemberPhoto{ContentType: contentType, Data: data}); err != nil {
			return err
		}
		s.audit(ctx, auditRecordInput{tenantID: tenantID, actor: principal, evType: "member.photo_saved", target: id})
		return nil
	})
}

func (s *IdentityService) DeleteOwnPhoto(ctx context.Context, tenantID, principal string) error {
	return s.observe(ctx, "delete_own_photo", func(ctx context.Context) error {
		id, err := s.ownMemberID(ctx, tenantID, principal)
		if err != nil {
			return err
		}
		if err := s.repo.DeleteMemberPhoto(ctx, tenantID, id); err != nil {
			return err
		}
		s.audit(ctx, auditRecordInput{tenantID: tenantID, actor: principal, evType: "member.photo_removed", target: id})
		return nil
	})
}

func (s *IdentityService) Photo(ctx context.Context, tenantID, userID string) (*contracts.MemberPhoto, error) {
	return observed(ctx, "get_photo", func(ctx context.Context) (*contracts.MemberPhoto, error) {
		photo, err := s.repo.GetMemberPhoto(ctx, tenantID, userID)
		if err == nil && photo == nil {
			err = errors.NewNotFoundError(errPhotoNotFound)
		}
		return photo, err
	})
}

func (s *IdentityService) OwnPhoto(ctx context.Context, tenantID, principal string) (*contracts.MemberPhoto, error) {
	id, err := s.ownMemberID(ctx, tenantID, principal)
	if err != nil {
		return nil, err
	}
	return s.Photo(ctx, tenantID, id)
}

func photoContentType(data []byte) string {
	head := string(data[:min(len(data), 16)])
	switch {
	case strings.HasPrefix(head, "\x89PNG\r\n\x1a\n"):
		return "image/png"
	case strings.HasPrefix(head, "\xff\xd8\xff"):
		return "image/jpeg"
	case len(head) >= 14 && head[:4] == "RIFF" && head[8:14] == "WEBPVP":
		return "image/webp"
	}
	return ""
}

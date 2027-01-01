/*
ALGORITHM & ARCHITECTURE BLUEPRINT: MEMBER DIRECTORY REST HANDLER (V.3 role 02)

 1. Role:
    - Member list and summary, tenant member settings and profile photo endpoints.
 2. Invariants:
    - Photos travel as base64 in JSON on the way in and as nosniff image bytes on the way out; zero inline comments below header.
*/
package restv1

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"strings"

	"internal-developer-platform/src/features/identity-integration/internal/contracts"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/constants"
	"internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/utils"
)

const (
	memberPhotoSuffix = "/photo"
	errPhotoCeiling   = "the maximum photo size cannot exceed %d bytes, the platform request size limit allows no more"
)

type photoUploadRequest struct {
	Data []byte `json:"data"`
}

type photoChangedPayload struct {
	Changed bool `json:"changed"`
}

func (h *IdentityHandler) HandleMembers(w http.ResponseWriter, r *http.Request) {
	meta := extractIngressMeta(r)
	_ = instrument.Span(r.Context(), "identity.members.list.handler", func(ctx context.Context) error {
		q := r.URL.Query()
		filter := contracts.MemberFilter{
			TenantID: meta.TenantID, Principal: meta.UserID,
			Status: q.Get("status"), Role: q.Get("role"), Search: strings.TrimSpace(q.Get("q")),
		}
		return writePagedIdentityList(w, r.WithContext(ctx), meta, pagedIdentityListSpec[contracts.Member]{
			filterHash: middleware.BuildFilterHash("tenantId="+meta.TenantID, "status="+filter.Status, "role="+filter.Role, "q="+filter.Search),
			load: func(cursor string, limit int) ([]contracts.Member, error) {
				filter.Cursor, filter.Limit = cursor, limit
				return h.svc.ListMembers(ctx, filter)
			},
			idFn: func(m contracts.Member) string { return m.ID },
		})
	})
}

func (h *IdentityHandler) HandleDirectory(w http.ResponseWriter, r *http.Request) {
	meta := extractIngressMeta(r)
	_ = instrument.Span(r.Context(), "identity.directory.list.handler", func(ctx context.Context) error {
		return writePagedIdentityList(w, r.WithContext(ctx), meta, pagedIdentityListSpec[contracts.DirectoryEntry]{
			filterHash: middleware.BuildFilterHash("tenantId=" + meta.TenantID),
			load: func(cursor string, limit int) ([]contracts.DirectoryEntry, error) {
				return h.svc.ListDirectory(ctx, meta.TenantID, cursor, limit)
			},
			idFn: func(e contracts.DirectoryEntry) string { return e.UserID },
		})
	})
}

func (h *IdentityHandler) HandleMemberSummary(w http.ResponseWriter, r *http.Request) {
	meta := extractIngressMeta(r)
	_ = instrument.Span(r.Context(), "identity.members.summary.handler", func(ctx context.Context) error {
		summary, err := h.svc.SummarizeMembers(ctx, meta.TenantID)
		if err != nil {
			return writeEnvelopeError(w, r.WithContext(ctx), meta, 0, err)
		}
		writeEnvelopeSuccess(w, r.WithContext(ctx), http.StatusOK, summary, summary.Settings.Version)
		return nil
	})
}

func checkPhotoCeiling(in contracts.MemberSettings) error {
	ceiling := int64(base64.StdEncoding.DecodedLen(int(middleware.CurrentAPIConfig().Limits.MaxBodyBytes)))
	if in.MaxPhotoBytes != nil && *in.MaxPhotoBytes > ceiling {
		return errors.NewValidationError(fmt.Sprintf(errPhotoCeiling, ceiling))
	}
	return nil
}

func (h *IdentityHandler) HandleMemberSettings(w http.ResponseWriter, r *http.Request) {
	meta := extractIngressMeta(r)
	_ = instrument.Span(r.Context(), "identity.members.settings.handler", func(ctx context.Context) error {
		var in contracts.MemberSettings
		if err := decodeClosedJSON(r, &in); err != nil {
			return writeEnvelopeError(w, r.WithContext(ctx), meta, http.StatusBadRequest, err)
		}
		if err := checkPhotoCeiling(in); err != nil {
			return writeEnvelopeError(w, r.WithContext(ctx), meta, http.StatusBadRequest, err)
		}
		status := 0
		if v, ok := parseIfMatchVersion(meta.IfMatch); ok {
			in.Version, status = v, http.StatusPreconditionFailed
		}
		saved, err := h.svc.SaveMemberSettings(ctx, meta.TenantID, meta.UserID, in)
		if err != nil {
			if !errors.IsConflictError(err) {
				status = 0
			}
			return writeEnvelopeError(w, r.WithContext(ctx), meta, status, err)
		}
		writeEnvelopeSuccess(w, r.WithContext(ctx), http.StatusOK, saved, saved.Version)
		return nil
	})
}

func writePhoto(w http.ResponseWriter, photo *contracts.MemberPhoto) error {
	w.Header().Set(constants.HeaderContentType, photo.ContentType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, no-store")
	_, err := w.Write(photo.Data)
	return instrument.FromExternal(err)
}

func (h *IdentityHandler) HandleMemberPhoto(w http.ResponseWriter, r *http.Request) {
	meta := extractIngressMeta(r)
	_ = instrument.Span(r.Context(), "identity.members.photo.handler", func(ctx context.Context) error {
		path := strings.TrimPrefix(r.URL.Path, constants.EndpointIdentityMembersPrefix)
		id, found := strings.CutSuffix(path, memberPhotoSuffix)
		if !found {
			return writeEnvelopeError(w, r.WithContext(ctx), meta, 0, errors.NewNotFoundError("resource not found"))
		}
		photo, err := h.svc.Photo(ctx, meta.TenantID, id)
		if err != nil {
			return writeEnvelopeError(w, r.WithContext(ctx), meta, 0, err)
		}
		return writePhoto(w, photo)
	})
}

func (h *IdentityHandler) HandleOwnPhoto(w http.ResponseWriter, r *http.Request) {
	meta := extractIngressMeta(r)
	_ = instrument.Span(r.Context(), "identity.members.own_photo.handler", func(ctx context.Context) error {
		switch r.Method {
		case http.MethodPut:
			return h.putOwnPhoto(w, r.WithContext(ctx), meta)
		case http.MethodDelete:
			if err := h.svc.DeleteOwnPhoto(ctx, meta.TenantID, meta.UserID); err != nil {
				return writeEnvelopeError(w, r.WithContext(ctx), meta, 0, err)
			}
			writeEnvelopeSuccess(w, r.WithContext(ctx), http.StatusOK, photoChangedPayload{Changed: true}, 0)
			return nil
		}
		photo, err := h.svc.OwnPhoto(ctx, meta.TenantID, meta.UserID)
		if err != nil {
			return writeEnvelopeError(w, r.WithContext(ctx), meta, 0, err)
		}
		return writePhoto(w, photo)
	})
}

func (h *IdentityHandler) putOwnPhoto(w http.ResponseWriter, r *http.Request, meta utils.IngressMetadata) error {
	var in photoUploadRequest
	if err := decodeClosedJSON(r, &in); err != nil {
		return writeEnvelopeError(w, r, meta, 0, err)
	}
	if err := h.svc.SaveOwnPhoto(r.Context(), meta.TenantID, meta.UserID, in.Data); err != nil {
		return writeEnvelopeError(w, r, meta, 0, err)
	}
	writeEnvelopeSuccess(w, r, http.StatusOK, photoChangedPayload{Changed: true}, 0)
	return nil
}

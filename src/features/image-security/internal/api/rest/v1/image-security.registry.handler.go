/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IMAGE SECURITY REGISTRY & CATALOG HANDLER (V.3 role 02, AP-72)

 1. Role:
    - Exposes HTTP handlers for container registry CRUD, connectivity tests, and image catalog listings.
 2. Invariants:
    - Principal tenant comes solely from verified auth context; rejects conflicting X-Tenant-Id/user headers.
    - Closed JSON schema decoding; ETag/If-Match on PATCH/DELETE; cursor pagination on collection GETs.
    - Every function <= 30 non-blank lines; <= 5 parameters; zero inline comments below this header.
*/
package restv1

import (
	"context"
	"net/http"
	"strings"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/image-security/internal/contracts"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/constants"
	"internal-developer-platform/src/shared/errors"
)

func resolvePrincipalTenant(w http.ResponseWriter, r *http.Request) (string, error) {
	if err := middleware.VerifyPrincipalMatch(r, ""); err != nil {
		return "", writeDomainError(w, r, err)
	}
	sub := middleware.GetSubjectFromContext(r.Context())
	if sub == nil || strings.TrimSpace(sub.TenantID) == "" {
		return "", writeDomainError(w, r, errors.NewUnauthorizedError("authenticated tenant context is required"))
	}
	return sub.TenantID, nil
}

func (h *ImageSecurityHandler) HandleCreateRegistry(w http.ResponseWriter, r *http.Request) {
	_ = instrument.Span(r.Context(), "image-security.create_registry.handler", func(ctx context.Context) error {
		reqCtx := r.WithContext(ctx)
		tenantID, err := resolvePrincipalTenant(w, reqCtx)
		if err != nil {
			return err
		}
		var req contracts.CreateRegistryRequest
		if err := decodeClosedJSON(w, reqCtx, &req); err != nil {
			return err
		}
		created, err := h.svc.CreateRegistry(ctx, tenantID, req)
		if err != nil {
			return writeDomainError(w, reqCtx, err)
		}
		setSpanHeader(w, reqCtx)
		middleware.WriteVersionedSuccessEnvelope(w, reqCtx, http.StatusCreated, created, created.Version)
		return nil
	}, attribute.String("app.feature", "image-security"), attribute.String("app.role", "handler"))
}

func (h *ImageSecurityHandler) HandleListRegistries(w http.ResponseWriter, r *http.Request) {
	_ = instrument.Span(r.Context(), "image-security.list_registries.handler", func(ctx context.Context) error {
		reqCtx := r.WithContext(ctx)
		tenantID, err := resolvePrincipalTenant(w, reqCtx)
		if err != nil {
			return err
		}
		regType := strings.TrimSpace(r.URL.Query().Get("type"))
		pageReq, err := middleware.ParsePageRequest(reqCtx, middleware.BuildFilterHash("type="+regType))
		if err != nil {
			return writeDomainError(w, reqCtx, err)
		}
		items, err := h.svc.ListRegistries(ctx, contracts.RegistryListFilter{
			TenantID: tenantID, Type: regType, LastID: pageReq.LastID, Limit: pageReq.Limit,
		})
		if err != nil {
			return writeDomainError(w, reqCtx, err)
		}
		paged, pagedReq := middleware.FinalizeCursorPage(reqCtx, pageReq, items, func(x contracts.Registry) string { return x.ID })
		setSpanHeader(w, pagedReq)
		middleware.WriteSuccessEnvelope(w, pagedReq, http.StatusOK, contracts.RegistryPage{Items: paged, Truncated: false, Partial: false})
		return nil
	}, attribute.String("app.feature", "image-security"), attribute.String("app.role", "handler"))
}

func (h *ImageSecurityHandler) HandleGetRegistry(w http.ResponseWriter, r *http.Request) {
	_ = instrument.Span(r.Context(), "image-security.get_registry.handler", func(ctx context.Context) error {
		reqCtx := r.WithContext(ctx)
		tenantID, err := resolvePrincipalTenant(w, reqCtx)
		if err != nil {
			return err
		}
		reg, err := h.svc.GetRegistry(ctx, tenantID, r.PathValue("registryId"))
		if err != nil {
			return writeDomainError(w, reqCtx, err)
		}
		setSpanHeader(w, reqCtx)
		middleware.WriteVersionedSuccessEnvelope(w, reqCtx, http.StatusOK, reg, reg.Version)
		return nil
	}, attribute.String("app.feature", "image-security"), attribute.String("app.role", "handler"))
}

func (h *ImageSecurityHandler) HandleUpdateRegistry(w http.ResponseWriter, r *http.Request) {
	_ = instrument.Span(r.Context(), "image-security.update_registry.handler", func(ctx context.Context) error {
		reqCtx := r.WithContext(ctx)
		tenantID, err := resolvePrincipalTenant(w, reqCtx)
		if err != nil {
			return err
		}
		var req contracts.UpdateRegistryRequest
		if err := decodeClosedJSON(w, reqCtx, &req); err != nil {
			return err
		}
		updated, err := h.svc.UpdateRegistry(ctx, tenantID, r.PathValue("registryId"), r.Header.Get(constants.HeaderIfMatch), req)
		if err != nil {
			return writeDomainError(w, reqCtx, err)
		}
		setSpanHeader(w, reqCtx)
		middleware.WriteVersionedSuccessEnvelope(w, reqCtx, http.StatusOK, updated, updated.Version)
		return nil
	}, attribute.String("app.feature", "image-security"), attribute.String("app.role", "handler"))
}

func (h *ImageSecurityHandler) HandleDeleteRegistry(w http.ResponseWriter, r *http.Request) {
	_ = instrument.Span(r.Context(), "image-security.delete_registry.handler", func(ctx context.Context) error {
		reqCtx := r.WithContext(ctx)
		tenantID, err := resolvePrincipalTenant(w, reqCtx)
		if err != nil {
			return err
		}
		if err := h.svc.DeleteRegistry(ctx, tenantID, r.PathValue("registryId"), r.Header.Get(constants.HeaderIfMatch)); err != nil {
			return writeDomainError(w, reqCtx, err)
		}
		setSpanHeader(w, reqCtx)
		w.WriteHeader(http.StatusNoContent)
		return nil
	}, attribute.String("app.feature", "image-security"), attribute.String("app.role", "handler"))
}

func (h *ImageSecurityHandler) HandleTestRegistry(w http.ResponseWriter, r *http.Request) {
	_ = instrument.Span(r.Context(), "image-security.test_registry.handler", func(ctx context.Context) error {
		reqCtx := r.WithContext(ctx)
		tenantID, err := resolvePrincipalTenant(w, reqCtx)
		if err != nil {
			return err
		}
		res, err := h.svc.TestRegistry(ctx, tenantID, r.PathValue("registryId"))
		if err != nil {
			return writeDomainError(w, reqCtx, err)
		}
		setSpanHeader(w, reqCtx)
		middleware.WriteSuccessEnvelope(w, reqCtx, http.StatusOK, res)
		return nil
	}, attribute.String("app.feature", "image-security"), attribute.String("app.role", "handler"))
}

func (h *ImageSecurityHandler) HandleListImages(w http.ResponseWriter, r *http.Request) {
	_ = instrument.Span(r.Context(), "image-security.list_images.handler", func(ctx context.Context) error {
		reqCtx := r.WithContext(ctx)
		tenantID, err := resolvePrincipalTenant(w, reqCtx)
		if err != nil {
			return err
		}
		filter, err := extractImageFilter(reqCtx, tenantID)
		if err != nil {
			return writeDomainError(w, reqCtx, err)
		}
		pageReq, err := buildImagePageReq(reqCtx, filter)
		if err != nil {
			return writeDomainError(w, reqCtx, err)
		}
		filter.LastID, filter.Limit = pageReq.LastID, pageReq.Limit
		return h.writeImagePage(w, reqCtx, pageReq, filter)
	}, attribute.String("app.feature", "image-security"), attribute.String("app.role", "handler"))
}

func extractImageFilter(r *http.Request, tenantID string) (contracts.ImageListFilter, error) {
	q := r.URL.Query()
	return contracts.ImageListFilter{
		TenantID: tenantID, RegistryID: strings.TrimSpace(q.Get("registryId")),
		Repository: strings.TrimSpace(q.Get("repository")), AppID: strings.TrimSpace(q.Get("appId")),
		Digest: strings.TrimSpace(q.Get("digest")),
	}, nil
}

func buildImagePageReq(r *http.Request, f contracts.ImageListFilter) (middleware.PageRequest, error) {
	hash := middleware.BuildFilterHash("reg="+f.RegistryID, "repo="+f.Repository, "app="+f.AppID, "dig="+f.Digest)
	return middleware.ParsePageRequest(r, hash)
}

func (h *ImageSecurityHandler) writeImagePage(w http.ResponseWriter, r *http.Request, pageReq middleware.PageRequest, filter contracts.ImageListFilter) error {
	items, err := h.svc.ListImages(r.Context(), filter)
	if err != nil {
		return writeDomainError(w, r, err)
	}
	paged, pagedReq := middleware.FinalizeCursorPage(r, pageReq, items, func(x contracts.RegistryImage) string { return x.ID })
	setSpanHeader(w, pagedReq)
	middleware.WriteSuccessEnvelope(w, pagedReq, http.StatusOK, contracts.RegistryImagePage{Items: paged, Truncated: false, Partial: false})
	return nil
}

func (h *ImageSecurityHandler) HandleGetImage(w http.ResponseWriter, r *http.Request) {
	_ = instrument.Span(r.Context(), "image-security.get_image.handler", func(ctx context.Context) error {
		reqCtx := r.WithContext(ctx)
		tenantID, err := resolvePrincipalTenant(w, reqCtx)
		if err != nil {
			return err
		}
		img, err := h.svc.GetImage(ctx, tenantID, r.PathValue("imageId"))
		if err != nil {
			return writeDomainError(w, reqCtx, err)
		}
		setSpanHeader(w, reqCtx)
		middleware.WriteSuccessEnvelope(w, reqCtx, http.StatusOK, img)
		return nil
	}, attribute.String("app.feature", "image-security"), attribute.String("app.role", "handler"))
}

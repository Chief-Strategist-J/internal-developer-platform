/*
ALGORITHM & ARCHITECTURE BLUEPRINT: TENANT SETTINGS ROUTES

  - Reads need observability:read; writes need observability:update and If-Match once a value is stored.
  - Telemetry addresses make the server call out, so saving them also needs a tenant admin.
*/
package restv1

import (
	"context"
	"net/http"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	"internal-developer-platform/src/features/centralized-observability/internal/service"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/constants"
	sharedErrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

func versionedReply(w http.ResponseWriter, r *http.Request, call func(ctx context.Context, tenantID, actorID string) (any, int64, error)) {
	w.Header().Set("Cache-Control", "no-store")
	opsReply(w, r, http.StatusOK, func(ctx context.Context, tenantID, actorID string) (any, error) {
		out, version, err := call(ctx, tenantID, actorID)
		if err == nil && version > 0 {
			w.Header().Set(constants.HeaderETag, contracts.ConnectionETag(version))
		}
		return out, err
	})
}

func (h *OperationsHandler) telemetryAddresses(w http.ResponseWriter, r *http.Request) {
	versionedReply(w, r, func(ctx context.Context, t, _ string) (any, int64, error) {
		out, err := h.svc.TelemetryAddresses(ctx, t)
		return out, out.Version, err
	})
}

func (h *OperationsHandler) saveTelemetryAddresses(w http.ResponseWriter, r *http.Request) {
	if !h.tenantAdmin(r.Context()) {
		middleware.WriteDomainError(w, r, sharedErrors.NewForbiddenError(contracts.MsgTelemetryAdminOnly), http.StatusForbidden)
		return
	}
	var in contracts.TelemetryAddressesInput
	if !monitoringBody(w, r, &in) {
		return
	}
	versionedReply(w, r, func(ctx context.Context, t, a string) (any, int64, error) {
		out, err := h.svc.SaveTelemetryAddresses(ctx, service.Actor{TenantID: t, ActorID: a}, r.Header.Get(constants.HeaderIfMatch), in, h.privateRanges)
		return out, out.Version, err
	})
}

func (h *OperationsHandler) checkDefaults(w http.ResponseWriter, r *http.Request) {
	versionedReply(w, r, func(ctx context.Context, t, _ string) (any, int64, error) {
		out, err := h.svc.CheckDefaults(ctx, t)
		return out, out.Version, err
	})
}

func (h *OperationsHandler) saveCheckDefaults(w http.ResponseWriter, r *http.Request) {
	var in contracts.CheckDefaultsInput
	if !monitoringBody(w, r, &in) {
		return
	}
	versionedReply(w, r, func(ctx context.Context, t, a string) (any, int64, error) {
		out, err := h.svc.SaveCheckDefaults(ctx, service.Actor{TenantID: t, ActorID: a}, r.Header.Get(constants.HeaderIfMatch), in)
		return out, out.Version, err
	})
}

func (h *OperationsHandler) tenantSettingsRoutes() []opsRoute {
	read, write := authz.ActionRead, authz.ActionUpdate
	return []opsRoute{
		{http.MethodGet, contracts.RouteTelemetryAddresses, read, h.telemetryAddresses, nil},
		{http.MethodPut, contracts.RouteTelemetryAddresses, write, h.saveTelemetryAddresses, nil},
		{http.MethodGet, contracts.RouteCheckDefaults, read, h.checkDefaults, nil},
		{http.MethodPut, contracts.RouteCheckDefaults, write, h.saveCheckDefaults, nil},
	}
}

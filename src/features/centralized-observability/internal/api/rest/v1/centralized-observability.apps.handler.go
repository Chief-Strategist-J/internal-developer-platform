/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY APPS & DOCKER HANDLER (V.3 role 02)

 1. Role:
    - Exposes HTTP handlers for /api/v1/apps/{appId}/{health,metrics,logs,alerts}
    and /api/v1/docker/hosts/{hostId}/metrics.
 2. Invariants:
    - Every function <= 28 lines; <= 5 parameters; zero inline comments below header.
*/
package restv1

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	"internal-developer-platform/src/features/centralized-observability/internal/service"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/errors"
)

type appObservabilityPort interface {
	GetAppHealth(ctx context.Context, tenantID, appID string) (contracts.AppHealth, error)
	GetAppMetrics(ctx context.Context, q service.AppMetricsQuery) (contracts.AppMetrics, error)
	ListAppLogs(ctx context.Context, q service.AppLogsQuery) ([]contracts.AppLogLine, error)
	ListAppAlerts(ctx context.Context, tenantID, appID, status string) ([]contracts.AppAlert, error)
	GetDockerHostMetrics(ctx context.Context, tenantID, hostID string, w contracts.MetricWindow) (contracts.HostMetrics, error)
}

func (h *ObservabilityHandler) appSvc() (appObservabilityPort, bool) {
	svc, ok := h.svc.(appObservabilityPort)
	return svc, ok
}

func obsTenant(r *http.Request) (string, int, error) {
	if err := middleware.VerifyPrincipalMatch(r, ""); err != nil {
		return "", http.StatusForbidden, instrument.Originate("denied", err)
	}
	sub := middleware.GetSubjectFromContext(r.Context())
	if sub == nil || strings.TrimSpace(sub.TenantID) == "" {
		return "", http.StatusUnauthorized, instrument.Originate("denied", errors.NewUnauthorizedError("authenticated tenant context is required"))
	}
	return sub.TenantID, http.StatusOK, nil
}

func resolveObsPrincipal(w http.ResponseWriter, r *http.Request) (string, bool) {
	var tenantID string
	var status int
	err := instrument.Span(r.Context(), spanPrefix+"resolve_principal", func(context.Context) (e error) {
		tenantID, status, e = obsTenant(r)
		return
	})
	if err != nil {
		middleware.WriteDomainError(w, r, err, status)
		return "", false
	}
	return tenantID, true
}

func paginate[T any](r *http.Request, items []T, key func(T) string, hash string) (paged []T, pagedReq *http.Request, err error) {
	err = instrument.Span(r.Context(), spanPrefix+"paginate", func(context.Context) error {
		var e error
		paged, pagedReq, e = middleware.PaginateSlice(r, items, key, hash)
		return instrument.Originate("validation", e)
	})
	return
}

func (h *ObservabilityHandler) HandleGetAppHealth(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := resolveObsPrincipal(w, r)
	svc, hasApp := h.appSvc()
	if !ok || !hasApp {
		return
	}
	out, err := svc.GetAppHealth(r.Context(), tenantID, r.PathValue("appId"))
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	middleware.WriteSuccessEnvelope(w, r, http.StatusOK, out)
}

func parseMetricsWindow(r *http.Request, lims contracts.Limits) (time.Time, time.Time, int, error) {
	now := time.Now().UTC()
	defLookback := lims.DefaultLookback
	if defLookback <= 0 {
		defLookback = time.Hour
	}
	from, to := now.Add(-defLookback), now
	if raw := strings.TrimSpace(r.URL.Query().Get("from")); raw != "" {
		parsed, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			return from, to, 0, errors.NewValidationError("from must be an RFC3339 timestamp").AtQuery("from")
		}
		from = parsed
	}
	if raw := strings.TrimSpace(r.URL.Query().Get("to")); raw != "" {
		parsed, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			return from, to, 0, errors.NewValidationError("to must be an RFC3339 timestamp").AtQuery("to")
		}
		to = parsed
	}
	step, err := parseStepSeconds(r.URL.Query().Get("stepSeconds"), lims.DefaultStepSeconds)
	return from, to, step, err
}

func parseStepSeconds(raw string, defStep int) (int, error) {
	if strings.TrimSpace(raw) == "" {
		return defStep, nil
	}
	v, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil {
		return 0, errors.NewValidationError("stepSeconds must be a valid integer").AtQuery("stepSeconds")
	}
	return v, nil
}

func (h *ObservabilityHandler) HandleGetAppMetrics(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := resolveObsPrincipal(w, r)
	svc, hasApp := h.appSvc()
	if !ok || !hasApp {
		return
	}
	var from, to time.Time
	var step int
	err := fromAPI(r.Context(), func() (e error) {
		from, to, step, e = parseMetricsWindow(r, h.limits)
		return
	})
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusBadRequest)
		return
	}
	out, err := svc.GetAppMetrics(r.Context(), service.AppMetricsQuery{
		TenantID: tenantID, AppID: r.PathValue("appId"), Environment: r.URL.Query().Get("environment"),
		From: from, To: to, StepSeconds: step,
	})
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	middleware.WriteSuccessEnvelope(w, r, http.StatusOK, out)
}

func (h *ObservabilityHandler) HandleGetAppLogs(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := resolveObsPrincipal(w, r)
	svc, hasApp := h.appSvc()
	if !ok || !hasApp {
		return
	}
	var from, to time.Time
	err := fromAPI(r.Context(), func() (e error) {
		from, to, _, e = parseMetricsWindow(r, h.limits)
		return
	})
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusBadRequest)
		return
	}
	lines, err := svc.ListAppLogs(r.Context(), service.AppLogsQuery{
		TenantID: tenantID, AppID: r.PathValue("appId"), Environment: r.URL.Query().Get("environment"), From: from, To: to,
	})
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	paged, pagedReq, pErr := paginate(r, lines, func(l contracts.AppLogLine) string { return strconv.FormatInt(l.Sequence, 10) }, middleware.BuildFilterHash("app="+r.PathValue("appId")))
	if pErr != nil {
		middleware.WriteDomainError(w, r, pErr, http.StatusBadRequest)
		return
	}
	middleware.WriteSuccessEnvelope(w, pagedReq, http.StatusOK, contracts.AppListPage[contracts.AppLogLine]{Items: paged})
}

func (h *ObservabilityHandler) HandleListAppAlerts(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := resolveObsPrincipal(w, r)
	svc, hasApp := h.appSvc()
	if !ok || !hasApp {
		return
	}
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	items, err := svc.ListAppAlerts(r.Context(), tenantID, r.PathValue("appId"), status)
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	paged, pagedReq, pErr := paginate(r, items, func(a contracts.AppAlert) string { return a.ID }, middleware.BuildFilterHash("app="+r.PathValue("appId"), "s="+status))
	if pErr != nil {
		middleware.WriteDomainError(w, r, pErr, http.StatusBadRequest)
		return
	}
	middleware.WriteSuccessEnvelope(w, pagedReq, http.StatusOK, contracts.AppListPage[contracts.AppAlert]{Items: paged})
}

func (h *ObservabilityHandler) HandleGetDockerHostMetrics(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := resolveObsPrincipal(w, r)
	svc, hasApp := h.appSvc()
	if !ok || !hasApp {
		return
	}
	var from, to time.Time
	var step int
	err := fromAPI(r.Context(), func() (e error) {
		from, to, step, e = parseMetricsWindow(r, h.limits)
		return
	})
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusBadRequest)
		return
	}
	if step == 0 {
		step = h.limits.DefaultStepSeconds
	}
	out, err := svc.GetDockerHostMetrics(r.Context(), tenantID, r.PathValue("hostId"), contracts.MetricWindow{From: from, To: to, StepSeconds: step})
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	middleware.WriteSuccessEnvelope(w, r, http.StatusOK, out)
}

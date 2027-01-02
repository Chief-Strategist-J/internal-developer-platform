/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY MONITORING HANDLER (V.3 role 02)

 1. Role:
    - HTTP handlers of /api/v1/monitoring.
 2. Invariants:
    - Tenant and actor come from the verified principal only. Request bodies are strict JSON. Lists are paged.
    - Zero inline comments below this header.
*/
package restv1

import (
	"context"
	"net/http"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	"internal-developer-platform/src/features/centralized-observability/internal/service"
	"internal-developer-platform/src/infra/middleware"
)

type MonitoringHandler struct {
	svc *service.MonitoringService
}

func monitoringReply[T any](w http.ResponseWriter, r *http.Request, status int, fn func(ctx context.Context, tenantID string) (T, error)) {
	tenantID, ok := resolveObsPrincipal(w, r)
	if !ok {
		return
	}
	out, err := fn(r.Context(), tenantID)
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	middleware.WriteSuccessEnvelope(w, r, status, out)
}

func monitoringList[T any](w http.ResponseWriter, r *http.Request, key func(T) string, fn func(ctx context.Context, tenantID string) ([]T, error)) {
	tenantID, ok := resolveObsPrincipal(w, r)
	if !ok {
		return
	}
	items, err := fn(r.Context(), tenantID)
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	paged, pagedReq, err := paginate(r, items, key, middleware.BuildFilterHash(r.URL.Path))
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusBadRequest)
		return
	}
	middleware.WriteSuccessEnvelope(w, pagedReq, http.StatusOK, paged)
}

func monitoringBody(w http.ResponseWriter, r *http.Request, dst any) bool {
	status, code, err := middleware.DecodeStrictJSON(r, dst)
	if err != nil {
		middleware.WriteProblem(w, r, status, code, contracts.MsgInvalidQuery)
		return false
	}
	return true
}

func (h *MonitoringHandler) window(w http.ResponseWriter, r *http.Request) (contracts.MetricWindow, bool) {
	limits := h.svc.Limits()
	from, to, step, err := parseMetricsWindow(r, limits)
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusBadRequest)
		return contracts.MetricWindow{}, false
	}
	if step == 0 {
		step = limits.DefaultStepSeconds
	}
	return contracts.MetricWindow{From: from.UTC(), To: to.UTC(), StepSeconds: step}, true
}

func (h *MonitoringHandler) Catalog(w http.ResponseWriter, r *http.Request) {
	monitoringReply(w, r, http.StatusOK, h.svc.Catalog)
}

func (h *MonitoringHandler) Overview(w http.ResponseWriter, r *http.Request) {
	monitoringReply(w, r, http.StatusOK, h.svc.Overview)
}

func (h *MonitoringHandler) Integrations(w http.ResponseWriter, r *http.Request) {
	monitoringReply(w, r, http.StatusOK, h.svc.Integrations)
}

func (h *MonitoringHandler) Health(w http.ResponseWriter, r *http.Request) {
	monitoringReply(w, r, http.StatusOK, func(ctx context.Context, tenantID string) (contracts.SourceHealth, error) {
		return h.svc.Health(ctx, tenantID, r.PathValue("id"))
	})
}

func (h *MonitoringHandler) Source(w http.ResponseWriter, r *http.Request) {
	monitoringReply(w, r, http.StatusOK, func(ctx context.Context, tenantID string) (contracts.SourceResponse, error) {
		return h.svc.Run(ctx, tenantID, r.PathValue("source"), r.PathValue("operation"), r.URL.Query())
	})
}

func (h *MonitoringHandler) Alerts(w http.ResponseWriter, r *http.Request) {
	monitoringList(w, r, func(a contracts.MonitoringAlert) string { return a.ID }, h.svc.Alerts)
}

func (h *MonitoringHandler) Dashboards(w http.ResponseWriter, r *http.Request) {
	monitoringList(w, r, func(d contracts.MonitoringDashboard) string { return d.UID }, h.svc.Dashboards)
}

func (h *MonitoringHandler) Targets(w http.ResponseWriter, r *http.Request) {
	monitoringList(w, r, func(t contracts.MonitoringTarget) string { return t.Job + "/" + t.Instance }, h.svc.Targets)
}

func (h *MonitoringHandler) Networks(w http.ResponseWriter, r *http.Request) {
	monitoringList(w, r, func(n contracts.MonitoringNetwork) string { return n.ID }, h.svc.Networks)
}

func (h *MonitoringHandler) Alert(w http.ResponseWriter, r *http.Request) {
	monitoringReply(w, r, http.StatusOK, func(ctx context.Context, tenantID string) (contracts.MonitoringAlert, error) {
		return h.svc.Alert(ctx, tenantID, r.PathValue("id"))
	})
}

func (h *MonitoringHandler) HostMetrics(w http.ResponseWriter, r *http.Request) {
	window, ok := h.window(w, r)
	if !ok {
		return
	}
	monitoringReply(w, r, http.StatusOK, func(ctx context.Context, tenantID string) (contracts.HostMetrics, error) {
		return h.svc.HostMetrics(ctx, tenantID, r.PathValue("id"), window)
	})
}

func (h *MonitoringHandler) NetworkMetrics(w http.ResponseWriter, r *http.Request) {
	window, ok := h.window(w, r)
	if !ok {
		return
	}
	monitoringReply(w, r, http.StatusOK, func(ctx context.Context, tenantID string) (contracts.NetworkMetrics, error) {
		return h.svc.NetworkMetrics(ctx, tenantID, r.PathValue("id"), window)
	})
}

func (h *MonitoringHandler) Acknowledge(w http.ResponseWriter, r *http.Request) {
	var in contracts.AcknowledgeRequest
	if !monitoringBody(w, r, &in) {
		return
	}
	monitoringReply(w, r, http.StatusOK, func(ctx context.Context, tenantID string) (contracts.MonitoringAlert, error) {
		return h.svc.Acknowledge(ctx, tenantID, middleware.GetSubjectFromContext(r.Context()).ID, r.PathValue("id"), in)
	})
}

func (h *MonitoringHandler) Silence(w http.ResponseWriter, r *http.Request) {
	var in contracts.SilenceRequest
	if !monitoringBody(w, r, &in) {
		return
	}
	monitoringReply(w, r, http.StatusCreated, func(ctx context.Context, tenantID string) (contracts.SilenceResult, error) {
		return h.svc.Silence(ctx, tenantID, middleware.GetSubjectFromContext(r.Context()).ID, r.PathValue("id"), in)
	})
}

func (h *MonitoringHandler) Query(w http.ResponseWriter, r *http.Request) {
	var in contracts.MetricNameQuery
	if !monitoringBody(w, r, &in) {
		return
	}
	monitoringReply(w, r, http.StatusOK, func(ctx context.Context, tenantID string) (contracts.SourceResponse, error) {
		return h.svc.Query(ctx, tenantID, in)
	})
}

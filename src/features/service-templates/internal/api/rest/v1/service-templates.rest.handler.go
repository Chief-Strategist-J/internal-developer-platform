/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SERVICE TEMPLATES REST HANDLER (V.3 role 02, AP-01..88, DM-34, P1-2, OB-03)

 1. Role:
    - Handles HTTP requests for template publishing, lifecycle transitions, instantiation,
    workload status observation, lineage queries, and 3-way fleet upgrades.
    - Enforces verified SubjectContext (P1-2, zero untrusted group headers), expected client version
    via If-Match or body version (DM-34/DM-37), and structured logging (OB-60/61).
 2. Invariants:
    - Zero inline comments below package; <= 30 lines and <= 5 params per function.
*/
package restv1

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/service-templates/internal/contracts"
	"internal-developer-platform/src/features/service-templates/internal/domain/machines"
	"internal-developer-platform/src/features/service-templates/internal/service"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/constants"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

type ServiceTemplatesHandler struct {
	svc *service.ServiceTemplatesService
}

func NewServiceTemplatesHandler(svc *service.ServiceTemplatesService) *ServiceTemplatesHandler {
	return &ServiceTemplatesHandler{svc: svc}
}

func (h *ServiceTemplatesHandler) PublishTemplate(w http.ResponseWriter, r *http.Request) {
	_ = instrument.Span(r.Context(), "service_templates.api.publish_template", func(ctx context.Context) error {
		r := r.WithContext(ctx)
		var dto contracts.PublishTemplateRequestDTO
		if status, code, err := middleware.DecodeStrictJSON(r, &dto); err != nil {
			middleware.WriteProblem(w, r, status, code, err.Error())
			return instrument.FromExternal(err)
		}
		tenantID, err := resolveTenant(r, dto.TenantID)
		if err != nil {
			return writeMappedErr(w, r, err)
		}
		dto.TenantID = tenantID
		domainTpl, err := contracts.PublishDTOToDomain(ctx, dto)
		if err != nil {
			return writeMappedErr(w, r, err)
		}
		created, err := h.svc.PublishTemplate(ctx, domainTpl)
		if err != nil {
			return writeMappedErr(w, r, err)
		}
		w.Header().Set(constants.HeaderLocation, contracts.RouteServiceTemplatesPrefix+created.ID)
		middleware.WriteVersionedSuccessEnvelope(w, r, http.StatusCreated, contracts.TemplateVersionToDTO(*created), created.Version)
		return nil
	})
}

func (h *ServiceTemplatesHandler) GetTemplate(w http.ResponseWriter, r *http.Request) {
	_ = instrument.Span(r.Context(), "service_templates.api.get_template", func(ctx context.Context) error {
		r := r.WithContext(ctx)
		tenantID, err := resolveTenant(r, r.URL.Query().Get("tenantId"))
		if err != nil {
			return writeMappedErr(w, r, err)
		}
		id := strings.TrimPrefix(r.URL.Path, contracts.RouteServiceTemplatesPrefix)
		tpl, err := h.svc.GetTemplateVersion(ctx, tenantID, id)
		if err != nil {
			return writeMappedErr(w, r, err)
		}
		middleware.WriteVersionedSuccessEnvelope(w, r, http.StatusOK, contracts.TemplateVersionToDTO(*tpl), tpl.Version)
		return nil
	})
}

func (h *ServiceTemplatesHandler) ListTemplates(w http.ResponseWriter, r *http.Request) {
	_ = instrument.Span(r.Context(), "service_templates.api.list_templates", func(ctx context.Context) error {
		r := r.WithContext(ctx)
		tenantID, err := resolveTenant(r, r.URL.Query().Get("tenantId"))
		if err != nil {
			return writeMappedErr(w, r, err)
		}
		statusFilter := contracts.TemplateVersionStatus(strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("status"))))
		page, err := middleware.ParsePageRequest(r, middleware.BuildFilterHash("tenantId="+tenantID, "status="+string(statusFilter)))
		if err != nil {
			return writeMappedErr(w, r, err)
		}
		items, err := h.svc.ListTemplateVersions(ctx, contracts.TemplateFilter{TenantID: tenantID, Status: statusFilter, Cursor: page.LastID, Limit: page.Limit + 1})
		if err != nil {
			return writeMappedErr(w, r, err)
		}
		dtos := mapTemplatesToDTO(items)
		paged, pageReq := middleware.FinalizeCursorPage(r.WithContext(ctx), page, dtos, func(d contracts.TemplateVersionResponseDTO) string { return d.ID })
		middleware.WriteSuccessEnvelope(w, pageReq, http.StatusOK, paged)
		return nil
	})
}

func (h *ServiceTemplatesHandler) TransitionLifecycle(w http.ResponseWriter, r *http.Request) {
	_ = instrument.Span(r.Context(), "service_templates.api.transition_lifecycle", func(ctx context.Context) error {
		r := r.WithContext(ctx)
		tenantID, err := resolveTenant(r, r.URL.Query().Get("tenantId"))
		if err != nil {
			return writeMappedErr(w, r, err)
		}
		id := extractActionTargetID(r.URL.Path, contracts.RouteServiceTemplatesPrefix, ":lifecycle")
		var dto contracts.LifecycleTransitionRequestDTO
		if status, code, err := middleware.DecodeStrictJSON(r, &dto); err != nil {
			middleware.WriteProblem(w, r, status, code, err.Error())
			return instrument.FromExternal(err)
		}
		expectedVer, err := resolveExpectedVersion(r, dto.Version)
		if err != nil {
			return writeMappedErr(w, r, err)
		}
		updated, err := h.svc.TransitionTemplateLifecycle(ctx, service.TransitionLifecycleInput{
			TenantID: tenantID, TemplateVersionID: id, Event: mapTargetStatusToEvent(dto.TargetStatus), ExpectedVersion: expectedVer,
		})
		if err != nil {
			return writeMappedErr(w, r, err)
		}
		middleware.WriteVersionedSuccessEnvelope(w, r, http.StatusOK, contracts.TemplateVersionToDTO(*updated), updated.Version)
		return nil
	})
}

func (h *ServiceTemplatesHandler) InstantiateTemplate(w http.ResponseWriter, r *http.Request) {
	_ = instrument.Span(r.Context(), "service_templates.api.instantiate", func(ctx context.Context) error {
		r := r.WithContext(ctx)
		id := extractActionTargetID(r.URL.Path, contracts.RouteServiceTemplatesPrefix, ":instantiate")
		var dto contracts.InstantiateTemplateRequestDTO
		if status, code, err := middleware.DecodeStrictJSON(r, &dto); err != nil {
			middleware.WriteProblem(w, r, status, code, err.Error())
			return instrument.FromExternal(err)
		}
		cmd, err := h.buildInstantiateCmd(ctx, r, id, dto)
		if err != nil {
			return writeMappedErr(w, r, err)
		}
		req, err := h.svc.InstantiateService(ctx, cmd)
		if err != nil {
			return writeMappedErr(w, r, err)
		}
		w.Header().Set(constants.HeaderLocation, contracts.RouteServiceTemplatesInstPrefix+req.ID)
		middleware.WriteVersionedSuccessEnvelope(w, r, http.StatusCreated, contracts.ScaffoldRequestToDTO(*req), req.Version)
		return nil
	})
}

func (h *ServiceTemplatesHandler) buildInstantiateCmd(ctx context.Context, r *http.Request, tplID string, dto contracts.InstantiateTemplateRequestDTO) (contracts.InstantiateCommand, error) {
	tenantID, err := resolveTenant(r, dto.TenantID)
	if err != nil {
		return contracts.InstantiateCommand{}, err
	}
	dto.TenantID = tenantID
	cmd, err := contracts.InstantiateDTOToDomain(ctx, tplID, dto)
	if err != nil {
		return cmd, err
	}
	if err := attachVerifiedCallerIdentity(r, &cmd); err != nil {
		return contracts.InstantiateCommand{}, err
	}
	cmd.IdempotencyKey = strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	return cmd, nil
}

func (h *ServiceTemplatesHandler) GetScaffoldRequest(w http.ResponseWriter, r *http.Request) {
	_ = instrument.Span(r.Context(), "service_templates.api.get_scaffold", func(ctx context.Context) error {
		r := r.WithContext(ctx)
		tenantID, err := resolveTenant(r, r.URL.Query().Get("tenantId"))
		if err != nil {
			return writeMappedErr(w, r, err)
		}
		id := strings.TrimPrefix(r.URL.Path, contracts.RouteServiceTemplatesInstPrefix)
		req, err := h.svc.GetScaffoldRequest(ctx, tenantID, id)
		if err != nil {
			return writeMappedErr(w, r, err)
		}
		middleware.WriteVersionedSuccessEnvelope(w, r, http.StatusOK, contracts.ScaffoldRequestToDTO(*req), req.Version)
		return nil
	})
}

func (h *ServiceTemplatesHandler) ObserveWorkloadStatus(w http.ResponseWriter, r *http.Request) {
	_ = instrument.Span(r.Context(), "service_templates.api.observe_workload", func(ctx context.Context) error {
		r := r.WithContext(ctx)
		tenantID, err := resolveTenant(r, r.URL.Query().Get("tenantId"))
		if err != nil {
			return writeMappedErr(w, r, err)
		}
		id := extractActionTargetID(r.URL.Path, contracts.RouteServiceTemplatesInstPrefix, ":workload-status")
		var dto contracts.WorkloadStatusUpdateRequestDTO
		if status, code, err := middleware.DecodeStrictJSON(r, &dto); err != nil {
			middleware.WriteProblem(w, r, status, code, err.Error())
			return instrument.FromExternal(err)
		}
		expectedVer, err := resolveExpectedVersion(r, dto.Version)
		if err != nil {
			return writeMappedErr(w, r, err)
		}
		updated, err := h.svc.ObserveWorkloadHandoff(ctx, service.ObserveWorkloadInput{
			TenantID: tenantID, ScaffoldID: id, Ready: dto.ObservedReady && !dto.Rejected, Reason: dto.Reason, ExpectedVersion: expectedVer,
		})
		if err != nil {
			return writeMappedErr(w, r, err)
		}
		middleware.WriteVersionedSuccessEnvelope(w, r, http.StatusOK, contracts.ScaffoldRequestToDTO(*updated), updated.Version)
		return nil
	})
}

func (h *ServiceTemplatesHandler) ListLineage(w http.ResponseWriter, r *http.Request) {
	_ = instrument.Span(r.Context(), "service_templates.api.list_lineage", func(ctx context.Context) error {
		r := r.WithContext(ctx)
		tenantID, err := resolveTenant(r, r.URL.Query().Get("tenantId"))
		if err != nil {
			return writeMappedErr(w, r, err)
		}
		templateID := strings.TrimSpace(r.URL.Query().Get("templateId"))
		page, err := middleware.ParsePageRequest(r, middleware.BuildFilterHash("tenantId="+tenantID, "templateId="+templateID))
		if err != nil {
			return writeMappedErr(w, r, err)
		}
		items, err := h.svc.ListLineage(ctx, contracts.LineageFilter{TenantID: tenantID, TemplateID: templateID, Cursor: page.LastID, Limit: page.Limit + 1})
		if err != nil {
			return writeMappedErr(w, r, err)
		}
		dtos := mapLineageToDTO(items)
		paged, pageReq := middleware.FinalizeCursorPage(r.WithContext(ctx), page, dtos, func(d contracts.ServiceLineageResponseDTO) string { return d.ID })
		middleware.WriteSuccessEnvelope(w, pageReq, http.StatusOK, paged)
		return nil
	})
}

func (h *ServiceTemplatesHandler) TriggerFleetUpgrade(w http.ResponseWriter, r *http.Request) {
	_ = instrument.Span(r.Context(), "service_templates.api.trigger_upgrade", func(ctx context.Context) error {
		r := r.WithContext(ctx)
		id := extractActionTargetID(r.URL.Path, contracts.RouteServiceTemplatesPrefix, ":upgrade-fleet")
		var dto contracts.UpgradeFleetRequestDTO
		if status, code, err := middleware.DecodeStrictJSON(r, &dto); err != nil {
			middleware.WriteProblem(w, r, status, code, err.Error())
			return instrument.FromExternal(err)
		}
		tenantID, err := resolveTenant(r, dto.TenantID)
		if err != nil {
			return writeMappedErr(w, r, err)
		}
		prs, err := h.svc.TriggerFleetUpgrade(ctx, contracts.UpgradeBatchCommand{
			TenantID: tenantID, TargetTemplateID: id,
			Class: contracts.UpgradeClass(strings.ToUpper(strings.TrimSpace(dto.Class))),
			CVEID: dto.CVEID, PolicyPromoted: dto.PolicyPromoted, TemplateFixedPre: dto.TemplateFixedPre,
		})
		if err != nil {
			return writeMappedErr(w, r, err)
		}
		middleware.WriteSuccessEnvelope(w, r, http.StatusOK, mapUpgradesToDTO(prs))
		return nil
	})
}

func (h *ServiceTemplatesHandler) GetUpgradePR(w http.ResponseWriter, r *http.Request) {
	_ = instrument.Span(r.Context(), "service_templates.api.get_upgrade", func(ctx context.Context) error {
		r := r.WithContext(ctx)
		tenantID, err := resolveTenant(r, r.URL.Query().Get("tenantId"))
		if err != nil {
			return writeMappedErr(w, r, err)
		}
		id := strings.TrimPrefix(r.URL.Path, contracts.RouteServiceTemplatesUpgradesPrefix)
		pr, err := h.svc.GetUpgradePR(ctx, tenantID, id)
		if err != nil {
			return writeMappedErr(w, r, err)
		}
		middleware.WriteVersionedSuccessEnvelope(w, r, http.StatusOK, contracts.UpgradePRToDTO(*pr), pr.Version)
		return nil
	})
}

func (h *ServiceTemplatesHandler) ResolveUpgradePR(w http.ResponseWriter, r *http.Request) {
	_ = instrument.Span(r.Context(), "service_templates.api.resolve_upgrade", func(ctx context.Context) error {
		r := r.WithContext(ctx)
		tenantID, err := resolveTenant(r, r.URL.Query().Get("tenantId"))
		if err != nil {
			return writeMappedErr(w, r, err)
		}
		id := extractActionTargetID(r.URL.Path, contracts.RouteServiceTemplatesUpgradesPrefix, ":resolve")
		var dto contracts.ResolveUpgradeRequestDTO
		if status, code, err := middleware.DecodeStrictJSON(r, &dto); err != nil {
			middleware.WriteProblem(w, r, status, code, err.Error())
			return instrument.FromExternal(err)
		}
		expectedVer, err := resolveExpectedVersion(r, dto.Version)
		if err != nil {
			return writeMappedErr(w, r, err)
		}
		updated, err := h.svc.ResolveUpgradePR(ctx, service.ResolveUpgradeInput{
			TenantID: tenantID, UpgradeID: id, Event: dto.Event, CIPassed: dto.CIPassed, PolicyPassed: dto.PolicyPassed, ExpectedVersion: expectedVer,
		})
		if err != nil {
			return writeMappedErr(w, r, err)
		}
		middleware.WriteVersionedSuccessEnvelope(w, r, http.StatusOK, contracts.UpgradePRToDTO(*updated), updated.Version)
		return nil
	})
}

func resolveExpectedVersion(r *http.Request, bodyVersion int64) (int64, error) {
	ifMatch := strings.TrimSpace(r.Header.Get(constants.HeaderIfMatch))
	if ifMatch == "" {
		return 0, instrument.FromExternal(sharedErrors.NewPreconditionRequiredError("If-Match header is required"))
	}
	parsed, err := strconv.ParseInt(strings.Trim(ifMatch, `"`), 10, 64)
	if err != nil || parsed <= 0 {
		return 0, instrument.FromExternal(sharedErrors.NewPreconditionFailedError("If-Match header must be a positive quoted integer version"))
	}
	if bodyVersion > 0 && bodyVersion != parsed {
		return 0, instrument.FromExternal(sharedErrors.NewPreconditionFailedError("If-Match header conflicts with body version"))
	}
	return parsed, nil
}

func resolveTenant(r *http.Request, bodyTenant string) (string, error) {
	meta := middleware.ExtractIngressMetadata(r)
	tenantID := strings.TrimSpace(bodyTenant)
	if tenantID == "" {
		tenantID = meta.TenantID
	}
	if tenantID == "" {
		return "", instrument.FromExternal(sharedErrors.NewValidationError("tenantId is required"))
	}
	if err := middleware.VerifyPrincipalMatch(r, tenantID); err != nil {
		return "", instrument.FromExternal(err)
	}
	return tenantID, nil
}

func attachVerifiedCallerIdentity(r *http.Request, cmd *contracts.InstantiateCommand) error {
	sub := middleware.GetSubjectFromContext(r.Context())
	if sub == nil || strings.TrimSpace(sub.ID) == "" {
		return instrument.FromExternal(contracts.NewDomainError(contracts.DomainErrForbidden, "ST-AUTH-SUB", "verified subject context is required"))
	}
	cmd.RequestedBy = sub.ID
	cmd.CallerGroups = sub.GroupMemberships
	return nil
}

func mapTargetStatusToEvent(target string) machines.TemplateLifecycleEvent {
	switch strings.ToUpper(strings.TrimSpace(target)) {
	case string(contracts.TemplateStatusDeprecated):
		return machines.EventDeprecateTemplate
	case string(contracts.TemplateStatusYanked):
		return machines.EventYankTemplate
	default:
		return machines.TemplateLifecycleEvent(strings.ToUpper(strings.TrimSpace(target)))
	}
}

func extractActionTargetID(urlPath string, prefix string, suffix string) string {
	tail := strings.TrimPrefix(urlPath, prefix)
	return strings.TrimSuffix(tail, suffix)
}

func writeMappedErr(w http.ResponseWriter, r *http.Request, err error) error {
	appErr := contracts.MapDomainErrorToApplicationError(err)
	level := observability.LogLevelWarn
	if appErr.StatusCode >= 500 {
		level = observability.LogLevelError
	}
	instrument.Log(r.Context(), level, "service-templates api request rejected",
		observability.String("error_code", appErr.CanonicalCode),
		observability.Int("status_code", appErr.StatusCode),
	)
	instrument.AddEvent(r.Context(), "api.request_rejected",
		attribute.String("error.code", appErr.CanonicalCode),
		attribute.Int("http.status_code", appErr.StatusCode),
	)
	middleware.WriteApplicationProblem(w, r, appErr)
	return err
}

func mapTemplatesToDTO(in []contracts.TemplateVersion) []contracts.TemplateVersionResponseDTO {
	out := make([]contracts.TemplateVersionResponseDTO, 0, len(in))
	for _, t := range in {
		out = append(out, contracts.TemplateVersionToDTO(t))
	}
	return out
}

func mapLineageToDTO(in []contracts.ServiceLineage) []contracts.ServiceLineageResponseDTO {
	out := make([]contracts.ServiceLineageResponseDTO, 0, len(in))
	for _, l := range in {
		out = append(out, contracts.LineageToDTO(l))
	}
	return out
}

func mapUpgradesToDTO(in []contracts.UpgradePR) []contracts.UpgradePRResponseDTO {
	out := make([]contracts.UpgradePRResponseDTO, 0, len(in))
	for _, u := range in {
		out = append(out, contracts.UpgradePRToDTO(u))
	}
	return out
}

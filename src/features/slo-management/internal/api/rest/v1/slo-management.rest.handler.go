/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SLO MANAGEMENT REST HANDLER (V.3 role 02, AP-01..88, P1-2, OB-03)

 1. Role:
    - Handles HTTP requests for SLO definitions, lifecycle transitions, SLI/burn evaluations,
    Sloth/Pyrra CRD export, read-only & enforcing budget gates, VP/Director overrides, and scorecards.
 2. Invariants:
    - Extracts verified SubjectContext for VP/Director override issuance (P1-2, never body identity).
    - Enforces expected version via If-Match or body version on :lifecycle and :revoke (DM-34).
    - Zero inline comments below package; <= 30 non-blank lines and <= 5 params per function.
*/
package restv1

import (
	"context"
	stderrors "errors"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/slo-management/internal/contracts"
	"internal-developer-platform/src/features/slo-management/internal/domain/machines"
	"internal-developer-platform/src/features/slo-management/internal/service"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/constants"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

type SLOManagementHandler struct {
	svc       *service.SLOManagementService
	incidents contracts.IncidentLookup
}

func NewSLOManagementHandler(svc *service.SLOManagementService) *SLOManagementHandler {
	return &SLOManagementHandler{svc: svc}
}

func (h *SLOManagementHandler) CreateSLO(w http.ResponseWriter, r *http.Request) {
	instrument.RecordRoute(r)
	_ = instrument.Span(r.Context(), "slo_management.api.create_slo", func(ctx context.Context) error {
		var dto contracts.CreateSLORequestDTO
		if status, code, err := middleware.DecodeStrictJSON(r, &dto); err != nil {
			middleware.WriteProblem(w, r, status, code, err.Error())
			return instrument.FromExternal(err)
		}
		tenantID, err := resolveTenant(r, dto.TenantID)
		if err != nil {
			return writeMappedErr(ctx, w, r, err)
		}
		dto.TenantID = tenantID
		domainSLO, err := contracts.CreateSLODTOToDomain(ctx, dto)
		if err != nil {
			return writeMappedErr(ctx, w, r, err)
		}
		created, err := h.svc.CreateSLODefinition(ctx, domainSLO)
		if err != nil {
			return writeMappedErr(ctx, w, r, err)
		}
		w.Header().Set(constants.HeaderLocation, contracts.RouteSLODefinitionsPrefix+created.ID)
		middleware.WriteVersionedSuccessEnvelope(w, r, http.StatusCreated, contracts.SLODefinitionToDTO(*created), created.Version)
		return nil
	})
}

func (h *SLOManagementHandler) GetSLO(w http.ResponseWriter, r *http.Request) {
	instrument.RecordRoute(r)
	_ = instrument.Span(r.Context(), "slo_management.api.get_slo", func(ctx context.Context) error {
		tenantID, err := resolveTenant(r, r.URL.Query().Get("tenantId"))
		if err != nil {
			return writeMappedErr(ctx, w, r, err)
		}
		id := strings.TrimPrefix(r.URL.Path, contracts.RouteSLODefinitionsPrefix)
		slo, err := h.svc.GetSLODefinition(ctx, tenantID, id)
		if err != nil {
			return writeMappedErr(ctx, w, r, err)
		}
		middleware.WriteVersionedSuccessEnvelope(w, r, http.StatusOK, contracts.SLODefinitionToDTO(*slo), slo.Version)
		return nil
	})
}

func (h *SLOManagementHandler) PatchSLO(w http.ResponseWriter, r *http.Request) {
	instrument.RecordRoute(r)
	_ = instrument.Span(r.Context(), "slo_management.api.patch_slo", func(ctx context.Context) error {
		if len(r.URL.Query()) > 0 {
			return writeMappedErr(ctx, w, r, sharedErrors.NewValidationError("unknown query parameter").AtQuery(slices.Sorted(maps.Keys(r.URL.Query()))...))
		}
		tenantID, err := resolveTenant(r, "")
		if err != nil {
			return writeMappedErr(ctx, w, r, err)
		}
		var patch contracts.SLOSpecPatch
		if status, code, err := middleware.DecodeStrictJSON(r, &patch); err != nil {
			middleware.WriteProblem(w, r, status, code, "request body is invalid")
			return instrument.FromExternal(err)
		}
		expected, err := resolveExpectedVersion(r, 0)
		if err != nil {
			return writeMappedErr(ctx, w, r, err)
		}
		updated, err := h.svc.PatchSLODefinition(ctx, tenantID, strings.TrimPrefix(r.URL.Path, contracts.RouteSLODefinitionsPrefix), expected, patch)
		if err != nil {
			return writeMappedErr(ctx, w, r, err)
		}
		middleware.WriteVersionedSuccessEnvelope(w, r, http.StatusOK, contracts.SLODefinitionToDTO(*updated), updated.Version)
		return nil
	})
}

func (h *SLOManagementHandler) ListSLOs(w http.ResponseWriter, r *http.Request) {
	instrument.RecordRoute(r)
	_ = instrument.Span(r.Context(), "slo_management.api.list_slos", func(ctx context.Context) error {
		tenantID, err := resolveTenant(r, r.URL.Query().Get("tenantId"))
		if err != nil {
			return writeMappedErr(ctx, w, r, err)
		}
		svcFilter := strings.TrimSpace(r.URL.Query().Get("serviceName"))
		statusFilter := contracts.SLOStatus(strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("status"))))
		page, err := middleware.ParsePageRequest(r, middleware.BuildFilterHash("tenantId="+tenantID, "serviceName="+svcFilter, "status="+string(statusFilter)))
		if err != nil {
			return writeMappedErr(ctx, w, r, err)
		}
		items, err := h.svc.ListSLODefinitions(ctx, contracts.SLOFilter{TenantID: tenantID, ServiceName: svcFilter, Status: statusFilter, Cursor: page.LastID, Limit: page.Limit + 1})
		if err != nil {
			return writeMappedErr(ctx, w, r, err)
		}
		dtos := mapSLOsToDTO(items)
		paged, pageReq := middleware.FinalizeCursorPage(r.WithContext(ctx), page, dtos, func(d contracts.SLODefinitionResponseDTO) string { return d.ID })
		middleware.WriteSuccessEnvelope(w, pageReq, http.StatusOK, paged)
		return nil
	})
}

func (h *SLOManagementHandler) TransitionSLOLifecycle(w http.ResponseWriter, r *http.Request) {
	instrument.RecordRoute(r)
	_ = instrument.Span(r.Context(), "slo_management.api.transition_lifecycle", func(ctx context.Context) error {
		tenantID, err := resolveTenant(r, r.URL.Query().Get("tenantId"))
		if err != nil {
			return writeMappedErr(ctx, w, r, err)
		}
		id := extractActionTargetID(r.URL.Path, contracts.RouteSLODefinitionsPrefix, ":lifecycle")
		var dto contracts.LifecycleTransitionRequestDTO
		if status, code, err := middleware.DecodeStrictJSON(r, &dto); err != nil {
			middleware.WriteProblem(w, r, status, code, err.Error())
			return instrument.FromExternal(err)
		}
		expectedVer, err := resolveExpectedVersion(r, dto.Version)
		if err != nil {
			return writeMappedErr(ctx, w, r, err)
		}
		return h.executeTransitionLifecycle(ctx, w, r, service.TransitionSLOLifecycleInput{
			TenantID: tenantID, SLOID: id, Event: mapSLOStatusToEvent(dto.TargetStatus), ExpectedVersion: expectedVer,
		})
	})
}

func (h *SLOManagementHandler) executeTransitionLifecycle(
	ctx context.Context,
	w http.ResponseWriter,
	r *http.Request,
	in service.TransitionSLOLifecycleInput,
) error {
	updated, err := h.svc.TransitionSLOLifecycle(ctx, in)
	if err != nil {
		return writeMappedErr(ctx, w, r, err)
	}
	middleware.WriteVersionedSuccessEnvelope(w, r, http.StatusOK, contracts.SLODefinitionToDTO(*updated), updated.Version)
	return nil
}

func (h *SLOManagementHandler) EvaluateSLO(w http.ResponseWriter, r *http.Request) {
	instrument.RecordRoute(r)
	_ = instrument.Span(r.Context(), "slo_management.api.evaluate_slo", func(ctx context.Context) error {
		tenantID, err := resolveTenant(r, r.URL.Query().Get("tenantId"))
		if err != nil {
			return writeMappedErr(ctx, w, r, err)
		}
		var dto contracts.EvaluateSLORequestDTO
		if r.ContentLength > 0 {
			if status, code, dErr := middleware.DecodeStrictJSON(r, &dto); dErr != nil {
				middleware.WriteProblem(w, r, status, code, dErr.Error())
				return instrument.FromExternal(dErr)
			}
		}
		id := extractActionTargetID(r.URL.Path, contracts.RouteSLODefinitionsPrefix, ":evaluate")
		eval, err := h.svc.EvaluateSLO(ctx, service.EvaluateSLOInput{TenantID: tenantID, SLOID: id, WindowBucket: strings.TrimSpace(dto.WindowBucket)})
		if err != nil {
			return writeMappedErr(ctx, w, r, err)
		}
		middleware.WriteSuccessEnvelope(w, r, http.StatusCreated, contracts.EvaluationToDTO(*eval))
		return nil
	})
}

func (h *SLOManagementHandler) ExportSLOCRD(w http.ResponseWriter, r *http.Request) {
	instrument.RecordRoute(r)
	_ = instrument.Span(r.Context(), "slo_management.api.export_crd", func(ctx context.Context) error {
		tenantID, err := resolveTenant(r, r.URL.Query().Get("tenantId"))
		if err != nil {
			return writeMappedErr(ctx, w, r, err)
		}
		id := extractActionTargetID(r.URL.Path, contracts.RouteSLODefinitionsPrefix, ":crd")
		res, err := h.svc.ExportSLOCRD(ctx, tenantID, id)
		if err != nil {
			return writeMappedErr(ctx, w, r, err)
		}
		middleware.WriteSuccessEnvelope(w, r, http.StatusOK, contracts.CRDExportResponseDTO{
			SLOID: id, CRDFamily: string(res.CRDFamily), Manifest: res.Manifest,
		})
		return nil
	})
}

func (h *SLOManagementHandler) CheckBudgetGate(w http.ResponseWriter, r *http.Request) {
	instrument.RecordRoute(r)
	_ = instrument.Span(r.Context(), "slo_management.api.check_budget_gate", func(ctx context.Context) error {
		tenantID, err := resolveTenant(r, r.URL.Query().Get("tenantId"))
		if err != nil {
			return writeMappedErr(ctx, w, r, err)
		}
		svcName := strings.TrimSpace(r.URL.Query().Get("serviceName"))
		depType, err := contracts.ParseDeploymentType(r.URL.Query().Get("deploymentType"))
		if err != nil {
			return writeMappedErr(ctx, w, r, err)
		}
		dec, err := h.svc.CheckBudgetGate(ctx, contracts.BudgetGateCheckCommand{
			TenantID: tenantID, ServiceName: svcName, DeploymentType: depType, Enforce: false,
		})
		if err != nil {
			return writeMappedErr(ctx, w, r, err)
		}
		middleware.WriteSuccessEnvelope(w, r, http.StatusOK, contracts.BudgetGateDecisionToDTO(dec))
		return nil
	})
}

func (h *SLOManagementHandler) EnforceBudgetGate(w http.ResponseWriter, r *http.Request) {
	instrument.RecordRoute(r)
	_ = instrument.Span(r.Context(), "slo_management.api.enforce_budget_gate", func(ctx context.Context) error {
		var dto contracts.EnforceBudgetGateRequestDTO
		if status, code, err := middleware.DecodeStrictJSON(r, &dto); err != nil {
			middleware.WriteProblem(w, r, status, code, err.Error())
			return instrument.FromExternal(err)
		}
		tenantID, err := resolveTenant(r, dto.TenantID)
		if err != nil {
			return writeMappedErr(ctx, w, r, err)
		}
		depType, err := contracts.ParseDeploymentType(dto.DeploymentType)
		if err != nil {
			return writeMappedErr(ctx, w, r, err)
		}
		if strings.TrimSpace(dto.DeploymentID) == "" {
			return writeMappedErr(ctx, w, r, contracts.NewDomainError(contracts.DomainErrValidation, "SLO-GATE-DEPLOYMENT", "deploymentId is required to enforce the gate"))
		}
		return h.executeEnforceGate(ctx, w, r, contracts.BudgetGateCheckCommand{
			TenantID: tenantID, ServiceName: strings.TrimSpace(dto.ServiceName), DeploymentType: depType,
			DeploymentID: strings.TrimSpace(dto.DeploymentID), OverrideToken: strings.TrimSpace(dto.OverrideToken), Enforce: true,
		})
	})
}

func (h *SLOManagementHandler) executeEnforceGate(
	ctx context.Context,
	w http.ResponseWriter,
	r *http.Request,
	cmd contracts.BudgetGateCheckCommand,
) error {
	dec, err := h.svc.CheckBudgetGate(ctx, cmd)
	if err != nil {
		return writeMappedErr(ctx, w, r, err)
	}
	middleware.WriteSuccessEnvelope(w, r, http.StatusOK, contracts.BudgetGateDecisionToDTO(dec))
	return nil
}

func (h *SLOManagementHandler) CreateOverride(w http.ResponseWriter, r *http.Request) {
	instrument.RecordRoute(r)
	_ = instrument.Span(r.Context(), "slo_management.api.create_override", func(ctx context.Context) error {
		var dto contracts.CreateOverrideRequestDTO
		if status, code, err := middleware.DecodeStrictJSON(r, &dto); err != nil {
			middleware.WriteProblem(w, r, status, code, err.Error())
			return instrument.FromExternal(err)
		}
		tenantID, err := resolveTenant(r, dto.TenantID)
		if err != nil {
			return writeMappedErr(ctx, w, r, err)
		}
		cmd, err := buildCreateOverrideCmd(r, tenantID, dto)
		if err != nil {
			return writeMappedErr(ctx, w, r, err)
		}
		res, err := h.svc.CreateOverride(ctx, cmd)
		if err != nil {
			return writeMappedErr(ctx, w, r, err)
		}
		w.Header().Set(constants.HeaderLocation, contracts.RouteOverridesPrefix+res.Override.ID)
		middleware.WriteVersionedSuccessEnvelope(w, r, http.StatusCreated, contracts.OverrideToDTO(res.Override, res.RawToken), res.Override.Version)
		return nil
	})
}

func buildCreateOverrideCmd(r *http.Request, tenantID string, dto contracts.CreateOverrideRequestDTO) (contracts.CreateOverrideCommand, error) {
	sub := middleware.GetSubjectFromContext(r.Context())
	if sub == nil || strings.TrimSpace(sub.ID) == "" {
		return contracts.CreateOverrideCommand{}, contracts.NewDomainError(contracts.DomainErrForbidden, "SLO-AUTH-SUB", "verified subject context is required")
	}
	return contracts.CreateOverrideCommand{
		TenantID: tenantID, SLOID: strings.TrimSpace(dto.SLOID), ApprovedBy: sub.ID,
		CallerRoles: sub.Roles, Justification: strings.TrimSpace(dto.Justification), TTLSeconds: dto.TTLSeconds,
	}, nil
}

func (h *SLOManagementHandler) RevokeOverride(w http.ResponseWriter, r *http.Request) {
	instrument.RecordRoute(r)
	_ = instrument.Span(r.Context(), "slo_management.api.revoke_override", func(ctx context.Context) error {
		tenantID, err := resolveTenant(r, r.URL.Query().Get("tenantId"))
		if err != nil {
			return writeMappedErr(ctx, w, r, err)
		}
		var dto contracts.RevokeOverrideRequestDTO
		if r.ContentLength > 0 {
			if status, code, dErr := middleware.DecodeStrictJSON(r, &dto); dErr != nil {
				middleware.WriteProblem(w, r, status, code, dErr.Error())
				return instrument.FromExternal(dErr)
			}
		}
		expectedVer, err := resolveExpectedVersion(r, dto.Version)
		if err != nil {
			return writeMappedErr(ctx, w, r, err)
		}
		id := extractActionTargetID(r.URL.Path, contracts.RouteOverridesPrefix, ":revoke")
		ov, err := h.svc.RevokeOverride(ctx, service.RevokeOverrideInput{TenantID: tenantID, OverrideID: id, Reason: dto.Reason, ExpectedVersion: expectedVer})
		if err != nil {
			return writeMappedErr(ctx, w, r, err)
		}
		middleware.WriteVersionedSuccessEnvelope(w, r, http.StatusOK, contracts.OverrideToDTO(*ov, ""), ov.Version)
		return nil
	})
}

func (h *SLOManagementHandler) GenerateScorecard(w http.ResponseWriter, r *http.Request) {
	instrument.RecordRoute(r)
	_ = instrument.Span(r.Context(), "slo_management.api.generate_scorecard", func(ctx context.Context) error {
		var dto contracts.GenerateScorecardRequestDTO
		if status, code, err := middleware.DecodeStrictJSON(r, &dto); err != nil {
			middleware.WriteProblem(w, r, status, code, err.Error())
			return instrument.FromExternal(err)
		}
		tenantID, err := resolveTenant(r, dto.TenantID)
		if err != nil {
			return writeMappedErr(ctx, w, r, err)
		}
		sc, err := h.svc.GenerateMonthlyScorecard(ctx, tenantID, strings.TrimSpace(dto.PeriodMonth))
		if err != nil {
			return writeMappedErr(ctx, w, r, err)
		}
		middleware.WriteSuccessEnvelope(w, r, http.StatusCreated, contracts.ScorecardToDTO(*sc))
		return nil
	})
}

func (h *SLOManagementHandler) ListScorecards(w http.ResponseWriter, r *http.Request) {
	instrument.RecordRoute(r)
	_ = instrument.Span(r.Context(), "slo_management.api.list_scorecards", func(ctx context.Context) error {
		tenantID, err := resolveTenant(r, r.URL.Query().Get("tenantId"))
		if err != nil {
			return writeMappedErr(ctx, w, r, err)
		}
		page, err := middleware.ParsePageRequest(r, middleware.BuildFilterHash("tenantId="+tenantID))
		if err != nil {
			return writeMappedErr(ctx, w, r, err)
		}
		items, err := h.svc.ListMonthlyScorecards(ctx, contracts.ScorecardFilter{TenantID: tenantID, Cursor: page.LastID, Limit: page.Limit + 1})
		if err != nil {
			return writeMappedErr(ctx, w, r, err)
		}
		dtos := mapScorecardsToDTO(items)
		paged, pageReq := middleware.FinalizeCursorPage(r.WithContext(ctx), page, dtos, func(d contracts.MonthlyScorecardResponseDTO) string { return d.ID })
		middleware.WriteSuccessEnvelope(w, pageReq, http.StatusOK, paged)
		return nil
	})
}

func resolveExpectedVersion(r *http.Request, bodyVersion int64) (int64, error) {
	ifMatch := strings.TrimSpace(r.Header.Get(constants.HeaderIfMatch))
	if ifMatch == "" {
		return 0, sharedErrors.NewPreconditionRequiredError("If-Match header is required")
	}
	parsed, err := strconv.ParseInt(strings.Trim(ifMatch, `"`), 10, 64)
	if err != nil || parsed <= 0 {
		return 0, sharedErrors.NewPreconditionFailedError("If-Match header must be a positive quoted integer version")
	}
	if bodyVersion > 0 && bodyVersion != parsed {
		return 0, sharedErrors.NewPreconditionFailedError("If-Match header conflicts with body version")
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
		return "", sharedErrors.NewValidationError("tenantId is required")
	}
	if err := middleware.VerifyPrincipalMatch(r, tenantID); err != nil {
		return "", err
	}
	return tenantID, nil
}

func mapSLOStatusToEvent(target string) machines.SLOLifecycleEvent {
	switch strings.ToUpper(strings.TrimSpace(target)) {
	case string(contracts.SLOStatusActive):
		return machines.EventActivateSLO
	case string(contracts.SLOStatusRetired):
		return machines.EventRetireSLO
	default:
		return machines.SLOLifecycleEvent(strings.ToUpper(strings.TrimSpace(target)))
	}
}

func extractActionTargetID(urlPath string, prefix string, suffix string) string {
	tail := strings.TrimPrefix(urlPath, prefix)
	return strings.TrimSuffix(tail, suffix)
}

func writeMappedErr(ctx context.Context, w http.ResponseWriter, r *http.Request, err error) error {
	appErr := contracts.MapDomainErrorToApplicationError(err)
	level := observability.LogLevelWarn
	if appErr.StatusCode >= 500 {
		level = observability.LogLevelError
	}
	instrument.Log(ctx, level, "slo-management api request rejected",
		observability.String("error_code", appErr.CanonicalCode),
		observability.Int("status_code", appErr.StatusCode),
	)
	instrument.AddEvent(ctx, "api.request_rejected",
		attribute.String("error.code", appErr.CanonicalCode),
		attribute.Int("http.status_code", appErr.StatusCode),
	)
	middleware.WriteApplicationProblem(w, r, appErr)
	return instrument.FromExternal(stderrors.Join(appErr, err))
}

func mapSLOsToDTO(in []contracts.SLODefinition) []contracts.SLODefinitionResponseDTO {
	out := make([]contracts.SLODefinitionResponseDTO, 0, len(in))
	for _, s := range in {
		out = append(out, contracts.SLODefinitionToDTO(s))
	}
	return out
}

func mapScorecardsToDTO(in []contracts.MonthlyScorecard) []contracts.MonthlyScorecardResponseDTO {
	out := make([]contracts.MonthlyScorecardResponseDTO, 0, len(in))
	for _, sc := range in {
		out = append(out, contracts.ScorecardToDTO(sc))
	}
	return out
}

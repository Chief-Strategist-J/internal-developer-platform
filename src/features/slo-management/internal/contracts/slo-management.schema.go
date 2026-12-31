/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SLO MANAGEMENT REST SCHEMA & ACL (DM-00..DM-112, OB-03)

 1. Role:
    - Defines HTTP JSON DTOs, local route constants, strict ToDomain/FromDomain anti-corruption
    mappings, and exhaustive DomainError -> sharedErrors.ApplicationError mapping.
    - Instruments mapping/validation via instrument.WrapRole at role "schema".
 2. Invariants:
    - Zero untyped maps or interface{} in exported DTOs; CreateOverrideRequestDTO omits approver identity.
    - Zero comments below package declaration; <= 30 lines and <= 5 params per function.
*/
package contracts

import (
	"context"
	"encoding/json"
	stderrors "errors"
	"strings"
	"time"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

const (
	RouteSLODefinitions       = "/api/v1/slo-management/slos"
	RouteSLODefinitionsPrefix = "/api/v1/slo-management/slos/"
	RouteBudgetGate           = "/api/v1/slo-management/budget-gate"
	RouteBudgetGateEnforce    = "/api/v1/slo-management/budget-gate:enforce"
	RouteOverrides            = "/api/v1/slo-management/overrides"
	RouteOverridesPrefix      = "/api/v1/slo-management/overrides/"
	RouteScorecards           = "/api/v1/slo-management/scorecards"
)

type CreateSLORequestDTO struct {
	TenantID              string `json:"tenantId"`
	ServiceName           string `json:"serviceName"`
	Namespace             string `json:"namespace"`
	OwnerGroup            string `json:"ownerGroup"`
	Name                  string `json:"name"`
	SLIKind               string `json:"sliKind"`
	TargetPpm             int64  `json:"targetPpm"`
	WindowDays            int    `json:"windowDays"`
	GoodEventsQuery       string `json:"goodEventsQuery"`
	TotalEventsQuery      string `json:"totalEventsQuery"`
	LatencyThresholdMs    int    `json:"latencyThresholdMs"`
	MinTrafficFloor       int64  `json:"minTrafficFloor"`
	MinAbsoluteErrorCount int64  `json:"minAbsoluteErrorCount"`
	FreezeMode            string `json:"freezeMode"`
	CRDFamily             string `json:"crdFamily"`
}

type SLODefinitionResponseDTO struct {
	ID                    string    `json:"id"`
	PublicID              string    `json:"publicId"`
	TenantID              string    `json:"tenantId"`
	ServiceName           string    `json:"serviceName"`
	Namespace             string    `json:"namespace"`
	OwnerGroup            string    `json:"ownerGroup"`
	Name                  string    `json:"name"`
	SLIKind               string    `json:"sliKind"`
	TargetPpm             int64     `json:"targetPpm"`
	WindowDays            int       `json:"windowDays"`
	GoodEventsQuery       string    `json:"goodEventsQuery"`
	TotalEventsQuery      string    `json:"totalEventsQuery"`
	LatencyThresholdMs    int       `json:"latencyThresholdMs"`
	MinTrafficFloor       int64     `json:"minTrafficFloor"`
	MinAbsoluteErrorCount int64     `json:"minAbsoluteErrorCount"`
	FreezeMode            string    `json:"freezeMode"`
	CRDFamily             string    `json:"crdFamily"`
	Status                string    `json:"status"`
	Version               int64     `json:"version"`
	CreatedAt             time.Time `json:"createdAt"`
	UpdatedAt             time.Time `json:"updatedAt"`
	Description           string    `json:"description,omitempty"`
}

type LifecycleTransitionRequestDTO struct {
	TargetStatus string `json:"targetStatus"`
	Version      int64  `json:"version"`
}

type EvaluateSLORequestDTO struct {
	WindowBucket string `json:"windowBucket"`
}

type SLOEvaluationResponseDTO struct {
	ID                 string    `json:"id"`
	PublicID           string    `json:"publicId"`
	TenantID           string    `json:"tenantId"`
	SLOID              string    `json:"sloId"`
	ServiceName        string    `json:"serviceName"`
	TotalRequests      int64     `json:"totalRequests"`
	ConsumedErrors     int64     `json:"consumedErrors"`
	AllowableErrors    int64     `json:"allowableErrors"`
	SLIPpm             int64     `json:"sliPpm"`
	RemainingBudgetPpm int64     `json:"remainingBudgetPpm"`
	LowVolumeDeferred  bool      `json:"lowVolumeDeferred"`
	BudgetState        string    `json:"budgetState"`
	BurnClassification string    `json:"burnClassification"`
	EvaluatedAt        time.Time `json:"evaluatedAt"`
}

type CRDExportResponseDTO struct {
	SLOID     string `json:"sloId"`
	CRDFamily string `json:"crdFamily"`
	Manifest  string `json:"manifest"`
}

type EnforceBudgetGateRequestDTO struct {
	TenantID       string `json:"tenantId"`
	ServiceName    string `json:"serviceName"`
	DeploymentType string `json:"deploymentType"`
	DeploymentID   string `json:"deploymentId"`
	OverrideToken  string `json:"overrideToken,omitempty"`
}

type BudgetGateDecisionDTO struct {
	Allowed            bool   `json:"allowed"`
	FreezeActive       bool   `json:"freezeActive"`
	FreezeMode         string `json:"freezeMode"`
	ReasonCode         string `json:"reasonCode"`
	Reason             string `json:"reason"`
	RemainingBudgetPpm int64  `json:"remainingBudgetPpm"`
	SLOID              string `json:"sloId"`
	OverrideConsumed   bool   `json:"overrideConsumed"`
}

type CreateOverrideRequestDTO struct {
	TenantID      string `json:"tenantId"`
	SLOID         string `json:"sloId"`
	Justification string `json:"justification"`
	TTLSeconds    int    `json:"ttlSeconds"`
}

type RevokeOverrideRequestDTO struct {
	Reason  string `json:"reason"`
	Version int64  `json:"version"`
}

type OverrideResponseDTO struct {
	ID           string     `json:"id"`
	PublicID     string     `json:"publicId"`
	TenantID     string     `json:"tenantId"`
	SLOID        string     `json:"sloId"`
	ServiceName  string     `json:"serviceName"`
	ApproverRole string     `json:"approverRole"`
	ExpiresAt    time.Time  `json:"expiresAt"`
	ConsumedAt   *time.Time `json:"consumedAt,omitempty"`
	Status       string     `json:"status"`
	RawToken     string     `json:"rawToken,omitempty"`
	Version      int64      `json:"version"`
	CreatedAt    time.Time  `json:"createdAt"`
}

type GenerateScorecardRequestDTO struct {
	TenantID    string `json:"tenantId"`
	PeriodMonth string `json:"periodMonth"`
}

type ScorecardEntryDTO struct {
	SLOID                     string `json:"sloId"`
	ServiceName               string `json:"serviceName"`
	SLOName                   string `json:"sloName"`
	TargetPpm                 int64  `json:"targetPpm"`
	AchievedSLIPpm            int64  `json:"achievedSliPpm"`
	RemainingBudgetPpm        int64  `json:"remainingBudgetPpm"`
	Rating                    string `json:"rating"`
	ReliabilitySprintRequired bool   `json:"reliabilitySprintRequired"`
}

type MonthlyScorecardResponseDTO struct {
	ID            string              `json:"id"`
	PublicID      string              `json:"publicId"`
	TenantID      string              `json:"tenantId"`
	PeriodMonth   string              `json:"periodMonth"`
	ServiceCount  int                 `json:"serviceCount"`
	MetCount      int                 `json:"metCount"`
	BreachedCount int                 `json:"breachedCount"`
	Entries       []ScorecardEntryDTO `json:"entries"`
	GeneratedAt   time.Time           `json:"generatedAt"`
}

func CreateSLODTOToDomain(ctx context.Context, dto CreateSLORequestDTO) (SLODefinition, error) {
	var out SLODefinition
	err := instrument.WrapRole(ctx, instrument.RoleSpanSpec{
		Feature: "slo-management", Role: "schema", Op: "create_slo_to_domain", MinDepth: instrument.D1,
	}, func(c context.Context) error {
		if strings.TrimSpace(dto.ServiceName) == "" || strings.TrimSpace(dto.Name) == "" {
			instrument.AddEvent(c, "validation.result", attribute.String("outcome", "rejected"))
			return instrument.FromExternal(NewDomainError(DomainErrValidation, "SLO-SCHEMA-01", "serviceName and name are required"))
		}
		out = buildSLODomainFromDTO(dto)
		return nil
	})
	return out, err
}

func buildSLODomainFromDTO(dto CreateSLORequestDTO) SLODefinition {
	return SLODefinition{
		TenantID: strings.TrimSpace(dto.TenantID), ServiceName: strings.TrimSpace(dto.ServiceName),
		Namespace: strings.TrimSpace(dto.Namespace), OwnerGroup: strings.TrimSpace(dto.OwnerGroup),
		Name: strings.TrimSpace(dto.Name), SLIKind: SLIKind(strings.ToUpper(strings.TrimSpace(dto.SLIKind))),
		TargetPpm: dto.TargetPpm, WindowDays: dto.WindowDays,
		GoodEventsQuery: strings.TrimSpace(dto.GoodEventsQuery), TotalEventsQuery: strings.TrimSpace(dto.TotalEventsQuery),
		LatencyThresholdMs: dto.LatencyThresholdMs, MinTrafficFloor: dto.MinTrafficFloor,
		MinAbsoluteErrorCount: dto.MinAbsoluteErrorCount, FreezeMode: FreezeMode(strings.ToUpper(strings.TrimSpace(dto.FreezeMode))),
		CRDFamily: CRDFamily(strings.ToUpper(strings.TrimSpace(dto.CRDFamily))),
	}
}

func ParseDeploymentType(raw string) (DeploymentType, error) {
	norm := DeploymentType(strings.ToUpper(strings.TrimSpace(raw)))
	switch norm {
	case DeploymentTypeFeature, DeploymentTypeReliability, DeploymentTypeHotfix, DeploymentTypeBugfix, DeploymentTypeRollback:
		return norm, nil
	default:
		return "", NewDomainError(DomainErrValidation, "SLO-DEPLOY-TYPE", "deploymentType must be FEATURE, RELIABILITY, HOTFIX, BUGFIX, or ROLLBACK")
	}
}

func SLODefinitionToDTO(s SLODefinition) SLODefinitionResponseDTO {
	return SLODefinitionResponseDTO{
		ID: s.ID, PublicID: s.PublicID, TenantID: s.TenantID, ServiceName: s.ServiceName,
		Namespace: s.Namespace, OwnerGroup: s.OwnerGroup, Name: s.Name, SLIKind: string(s.SLIKind),
		TargetPpm: s.TargetPpm, WindowDays: s.WindowDays, GoodEventsQuery: s.GoodEventsQuery,
		TotalEventsQuery: s.TotalEventsQuery, LatencyThresholdMs: s.LatencyThresholdMs,
		MinTrafficFloor: s.MinTrafficFloor, MinAbsoluteErrorCount: s.MinAbsoluteErrorCount,
		FreezeMode: string(s.FreezeMode), CRDFamily: string(s.CRDFamily), Status: string(s.Status),
		Version: s.Version, CreatedAt: s.CreatedAt, UpdatedAt: s.UpdatedAt, Description: s.Description,
	}
}

func EvaluationToDTO(e SLOEvaluation) SLOEvaluationResponseDTO {
	return SLOEvaluationResponseDTO{
		ID: e.ID, PublicID: e.PublicID, TenantID: e.TenantID, SLOID: e.SLOID,
		ServiceName: e.ServiceName, TotalRequests: e.TotalRequests, ConsumedErrors: e.ConsumedErrors,
		AllowableErrors: e.AllowableErrors, SLIPpm: e.SLIPpm, RemainingBudgetPpm: e.RemainingBudgetPpm,
		LowVolumeDeferred: e.LowVolumeDeferred, BudgetState: string(e.BudgetState),
		BurnClassification: string(e.BurnClassification), EvaluatedAt: e.EvaluatedAt,
	}
}

func BudgetGateDecisionToDTO(d BudgetGateDecision) BudgetGateDecisionDTO {
	return BudgetGateDecisionDTO{
		Allowed: d.Allowed, FreezeActive: d.FreezeActive, FreezeMode: string(d.FreezeMode),
		ReasonCode: d.ReasonCode, Reason: d.Reason, RemainingBudgetPpm: d.RemainingBudgetPpm,
		SLOID: d.SLOID, OverrideConsumed: d.OverrideConsumed,
	}
}

func OverrideToDTO(o BudgetOverride, rawToken string) OverrideResponseDTO {
	return OverrideResponseDTO{
		ID: o.ID, PublicID: o.PublicID, TenantID: o.TenantID, SLOID: o.SLOID,
		ServiceName: o.ServiceName, ApproverRole: o.ApproverRole, ExpiresAt: o.ExpiresAt,
		ConsumedAt: o.ConsumedAt, Status: string(o.Status), RawToken: rawToken,
		Version: o.Version, CreatedAt: o.CreatedAt,
	}
}

func ScorecardToDTO(sc MonthlyScorecard) MonthlyScorecardResponseDTO {
	entries := make([]ScorecardEntryDTO, 0, len(sc.Entries))
	for _, e := range sc.Entries {
		entries = append(entries, ScorecardEntryDTO{
			SLOID: e.SLOID, ServiceName: e.ServiceName, SLOName: e.SLOName,
			TargetPpm: e.TargetPpm, AchievedSLIPpm: e.AchievedSLIPpm, RemainingBudgetPpm: e.RemainingBudgetPpm,
			Rating: string(e.Rating), ReliabilitySprintRequired: e.ReliabilitySprintRequired,
		})
	}
	return MonthlyScorecardResponseDTO{
		ID: sc.ID, PublicID: sc.PublicID, TenantID: sc.TenantID, PeriodMonth: sc.PeriodMonth,
		ServiceCount: sc.ServiceCount, MetCount: sc.MetCount, BreachedCount: sc.BreachedCount,
		Entries: entries, GeneratedAt: sc.GeneratedAt,
	}
}

func MapDomainErrorToApplicationError(err error) *sharedErrors.ApplicationError {
	if err == nil {
		return nil
	}
	if appErr, ok := sharedErrors.AsApplicationError(err); ok {
		return appErr
	}
	var domErr *DomainError
	if !stderrors.As(err, &domErr) {
		return sharedErrors.NewInternalError("slo-management error", err)
	}
	return mapDomainKindToAppError(domErr)
}

func mapDomainKindToAppError(domErr *DomainError) *sharedErrors.ApplicationError {
	switch domErr.Kind {
	case DomainErrValidation:
		return sharedErrors.NewValidationError(domErr.Message, toProblemFields(domErr.Fields)...)
	case DomainErrForbidden:
		return sharedErrors.NewForbiddenError(domErr.Message)
	case DomainErrNotFound:
		return sharedErrors.NewNotFoundError(domErr.Message)
	case DomainErrConflict:
		return sharedErrors.NewConflictError(domErr.Message)
	case DomainErrDuplicate:
		return sharedErrors.NewDuplicateResourceError(domErr.Message, domErr.ExistingID)
	case DomainErrPreconditionFailed:
		return sharedErrors.NewPreconditionFailedError(domErr.Message)
	case DomainErrRuleViolated:
		return sharedErrors.NewRuleViolationError(domErr.RuleID, domErr.Message)
	case DomainErrPlanLimitReached:
		return sharedErrors.NewPlanLimitReachedError(domErr.RuleID, domErr.Message)
	case DomainErrDependencyUnavailable:
		return sharedErrors.NewDownstreamUnavailableError(domErr.Message)
	default:
		return sharedErrors.NewInternalError(domErr.Message, domErr.Cause)
	}
}

func toProblemFields(fields []DomainFieldViolation) []sharedErrors.ProblemFieldError {
	out := make([]sharedErrors.ProblemFieldError, 0, len(fields))
	for _, f := range fields {
		out = append(out, sharedErrors.ProblemFieldError{Pointer: f.Pointer, Detail: f.Detail, Rule: f.RuleID})
	}
	return out
}

func MarshalOutboxPayload(payload any) (string, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

package contracts

import (
	"encoding/json"
	"slices"
	"strings"
	"time"

	"internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/kernel"
)

type Instant = time.Time

type systemClock struct{}

func (systemClock) Now() time.Time { return time.Now().UTC() }

func DefaultClock() kernel.Clock { return systemClock{} }

type PolicySource string

const (
	PolicySourceGit    PolicySource = "GIT"
	PolicySourceAPI    PolicySource = "API"
	PolicySourceSystem PolicySource = "SYSTEM"
)

type EnforcementPoint string

const (
	EnforcementPointCEL EnforcementPoint = "CEL"
	EnforcementPointPSA EnforcementPoint = "PSA"
	EnforcementPointPC  EnforcementPoint = "PC"
	EnforcementPointBA  EnforcementPoint = "BA"
	EnforcementPointORG EnforcementPoint = "ORG"
	EnforcementPointCI  EnforcementPoint = "CI"
	EnforcementPointACD EnforcementPoint = "ACD"
)

type PolicySeverity string

const (
	SeverityCritical PolicySeverity = "CRITICAL"
	SeverityHigh     PolicySeverity = "HIGH"
	SeverityMedium   PolicySeverity = "MEDIUM"
	SeverityAdvisory PolicySeverity = "ADVISORY"
)

type PolicyLifecycleState string

const (
	LifecycleDraft      PolicyLifecycleState = "DRAFT"
	LifecycleCIOnly     PolicyLifecycleState = "CI_ONLY"
	LifecycleAudit      PolicyLifecycleState = "AUDIT"
	LifecycleWarn       PolicyLifecycleState = "WARN"
	LifecycleDeny       PolicyLifecycleState = "DENY"
	LifecycleRolledBack PolicyLifecycleState = "ROLLED_BACK"
	LifecycleRetired    PolicyLifecycleState = "RETIRED"
)

type ExceptionStatus string

const (
	ExceptionStatusPending ExceptionStatus = "PENDING"
	ExceptionStatusActive  ExceptionStatus = "ACTIVE"
	ExceptionStatusRevoked ExceptionStatus = "REVOKED"
	ExceptionStatusExpired ExceptionStatus = "EXPIRED"
)

const (
	MaxPolicyNameLength    = 256
	MaxExternalIDLength    = 128
	MaxWorkloadIDLength    = 256
	MaxNamespaceLength     = 63
	MinJustificationLength = 10
	DefaultPageSize        = 50
	MaxPageSize            = 100
)

type PolicyRecord struct {
	ID               string
	PublicID         string
	TenantID         string
	Source           PolicySource
	ExternalID       string
	CorrelationID    string
	Name             string
	Description      string
	EnforcementPoint EnforcementPoint
	Severity         PolicySeverity
	LifecycleState   PolicyLifecycleState
	RuleExpression   string
	Exceptable       bool
	DetectionPair    string
	Version          int64
	CreatedAt        time.Time
	UpdatedAt        time.Time
	DeletedAt        *time.Time

	AppliesToProviders []string
	AppliesToTiers     []string
	Rule               json.RawMessage
}

var (
	allowedProviders = []string{"AWS", "GCP"}
	allowedTiers     = []string{"DEV", "STAGING", "PROD", "SANDBOX"}
)

func repeats(values []string) bool {
	return len(slices.Compact(slices.Sorted(slices.Values(values)))) != len(values)
}

func (p PolicyRecord) validateScope() error {
	if p.EnforcementPoint != EnforcementPointTFP && len(p.AppliesToProviders)+len(p.AppliesToTiers) > 0 {
		return errors.NewValidationError("appliesToProviders and appliesToTiers are only supported for TFP policies").At("appliesToProviders", "appliesToTiers")
	}
	for _, v := range p.AppliesToProviders {
		if !slices.Contains(allowedProviders, v) {
			return errors.NewValidationError("appliesToProviders accepts AWS and GCP").At("appliesToProviders")
		}
	}
	for _, v := range p.AppliesToTiers {
		if !slices.Contains(allowedTiers, v) {
			return errors.NewValidationError("appliesToTiers accepts DEV, STAGING, PROD and SANDBOX").At("appliesToTiers")
		}
	}
	if repeats(p.AppliesToProviders) || repeats(p.AppliesToTiers) {
		return errors.NewValidationError("appliesToProviders and appliesToTiers must not repeat values").At("appliesToProviders", "appliesToTiers")
	}
	if len(p.Rule) == 0 || string(p.Rule) == "null" {
		return nil
	}
	var rule struct {
		Kind string `json:"kind"`
	}
	if err := json.Unmarshal(p.Rule, &rule); err != nil || rule.Kind == "" {
		return errors.NewValidationError("rule must be an object with a kind").At("rule")
	}
	return nil
}

func (p PolicyRecord) Validate() error {
	if err := p.validateScope(); err != nil {
		return err
	}
	if err := p.validateRequiredFields(); err != nil {
		return err
	}
	if err := p.validateLengths(); err != nil {
		return err
	}
	return p.validateEnums()
}

func (p PolicyRecord) validateRequiredFields() error {
	if strings.TrimSpace(p.ID) == "" {
		return errors.NewValidationError("policy id must not be empty")
	}
	if strings.TrimSpace(p.PublicID) == "" {
		return errors.NewValidationError("public id must not be empty")
	}
	if strings.TrimSpace(p.TenantID) == "" {
		return errors.NewValidationError("tenant id must not be empty")
	}
	if strings.TrimSpace(p.CorrelationID) == "" {
		return errors.NewValidationError("correlation id must not be empty")
	}
	if strings.TrimSpace(p.RuleExpression) == "" {
		return errors.NewValidationError("rule expression must not be empty").At("ruleExpression")
	}
	if strings.TrimSpace(p.DetectionPair) == "" {
		return errors.NewValidationError("detection pair must not be empty")
	}
	return nil
}

func (p PolicyRecord) validateLengths() error {
	trimmedName := strings.TrimSpace(p.Name)
	if trimmedName == "" || len(trimmedName) > MaxPolicyNameLength {
		return errors.NewValidationError("policy name must be between 1 and 256 characters").At("name")
	}
	trimmedExtID := strings.TrimSpace(p.ExternalID)
	if trimmedExtID == "" || len(trimmedExtID) > MaxExternalIDLength {
		return errors.NewValidationError("external id must be between 1 and 128 characters").At("externalId")
	}
	return nil
}

func (p PolicyRecord) validateEnums() error {
	switch p.Source {
	case PolicySourceGit, PolicySourceAPI, PolicySourceSystem:
	default:
		return errors.NewValidationError("invalid policy source").At("source")
	}
	switch p.EnforcementPoint {
	case EnforcementPointCEL, EnforcementPointPSA, EnforcementPointPC, EnforcementPointBA, EnforcementPointORG, EnforcementPointCI, EnforcementPointACD, EnforcementPointTFP:
	default:
		return errors.NewValidationError("invalid enforcement point").At("enforcementPoint")
	}
	switch p.Severity {
	case SeverityCritical, SeverityHigh, SeverityMedium, SeverityAdvisory:
	default:
		return errors.NewValidationError("invalid policy severity").At("severity")
	}
	switch p.LifecycleState {
	case LifecycleDraft, LifecycleCIOnly, LifecycleAudit, LifecycleWarn, LifecycleDeny, LifecycleRolledBack, LifecycleRetired:
	default:
		return errors.NewValidationError("invalid lifecycle state").At("lifecycleState")
	}
	return nil
}

type PolicyExceptionRecord struct {
	ID            string
	PublicID      string
	TenantID      string
	PolicyID      string
	WorkloadID    string
	Namespace     string
	ApproverID    string
	Justification string
	Status        ExceptionStatus
	ExpiresAt     time.Time
	CorrelationID string
	Version       int64
	CreatedAt     time.Time
	UpdatedAt     time.Time
	DeletedAt     *time.Time
}

func (e PolicyExceptionRecord) Validate() error {
	if err := e.validateRequiredFields(); err != nil {
		return err
	}
	return e.validateBounds()
}

func (e PolicyExceptionRecord) validateRequiredFields() error {
	if strings.TrimSpace(e.ID) == "" {
		return errors.NewValidationError("exception id must not be empty")
	}
	if strings.TrimSpace(e.PublicID) == "" {
		return errors.NewValidationError("public id must not be empty")
	}
	if strings.TrimSpace(e.TenantID) == "" {
		return errors.NewValidationError("tenant id must not be empty")
	}
	if strings.TrimSpace(e.PolicyID) == "" {
		return errors.NewValidationError("policy id must not be empty")
	}
	if strings.TrimSpace(e.ApproverID) == "" {
		return errors.NewValidationError("approver id must not be empty")
	}
	return nil
}

func (e PolicyExceptionRecord) validateBounds() error {
	trimmedWorkload := strings.TrimSpace(e.WorkloadID)
	if trimmedWorkload == "" || len(trimmedWorkload) > MaxWorkloadIDLength {
		return errors.NewValidationError("workload id must be between 1 and 256 characters").At("workloadId")
	}
	trimmedNamespace := strings.TrimSpace(e.Namespace)
	if trimmedNamespace == "" || len(trimmedNamespace) > MaxNamespaceLength {
		return errors.NewValidationError("namespace must be between 1 and 63 characters").At("namespace")
	}
	if len(strings.TrimSpace(e.Justification)) < MinJustificationLength {
		return errors.NewValidationError("justification must be at least 10 characters").At("justification")
	}
	if !e.ExpiresAt.After(e.CreatedAt) {
		return errors.NewValidationError("expires_at must be strictly after created_at").At("expiresAt")
	}
	switch e.Status {
	case ExceptionStatusPending, ExceptionStatusActive, ExceptionStatusRevoked, ExceptionStatusExpired:
		return nil
	default:
		return errors.NewValidationError("invalid exception status")
	}
}

type KeysetFilterCriteria struct {
	TenantID         string
	LifecycleState   PolicyLifecycleState
	EnforcementPoint EnforcementPoint
	CursorID         string
	PageSize         int
}

type PolicyViolationStatus string

const (
	ViolationStatusActive   PolicyViolationStatus = "ACTIVE"
	ViolationStatusResolved PolicyViolationStatus = "RESOLVED"
	ViolationStatusExempted PolicyViolationStatus = "EXEMPTED"
)

type PolicyViolationRecord struct {
	ID               string                `json:"id"`
	PublicID         string                `json:"publicId"`
	TenantID         string                `json:"tenantId"`
	PolicyID         string                `json:"policyId"`
	Source           string                `json:"source"`
	ExternalID       string                `json:"externalId"`
	CorrelationID    string                `json:"correlationId"`
	WorkloadID       string                `json:"workloadId"`
	Namespace        string                `json:"namespace"`
	Severity         PolicySeverity        `json:"severity"`
	EnforcementPoint EnforcementPoint      `json:"enforcementPoint"`
	Status           PolicyViolationStatus `json:"status"`
	Message          string                `json:"message"`
	DetectionPair    string                `json:"detectionPair"`
	Version          int64                 `json:"version"`
	CreatedAt        time.Time             `json:"createdAt"`
	UpdatedAt        time.Time             `json:"updatedAt"`
}

func (v PolicyViolationRecord) Validate() error {
	if err := v.validateRequiredFields(); err != nil {
		return err
	}
	if err := v.validateBounds(); err != nil {
		return err
	}
	return v.validateEnums()
}

func (v PolicyViolationRecord) validateRequiredFields() error {
	if strings.TrimSpace(v.ID) == "" {
		return errors.NewValidationError("violation id must not be empty")
	}
	if strings.TrimSpace(v.PublicID) == "" {
		return errors.NewValidationError("public id must not be empty")
	}
	if strings.TrimSpace(v.TenantID) == "" {
		return errors.NewValidationError("tenant id must not be empty")
	}
	if strings.TrimSpace(v.PolicyID) == "" {
		return errors.NewValidationError("policy id must not be empty")
	}
	return nil
}

func (v PolicyViolationRecord) validateBounds() error {
	trimmedWorkload := strings.TrimSpace(v.WorkloadID)
	if (trimmedWorkload == "") || (len(trimmedWorkload) > MaxWorkloadIDLength) {
		return errors.NewValidationError("workload id must be between 1 and 256 characters")
	}
	trimmedNamespace := strings.TrimSpace(v.Namespace)
	if (trimmedNamespace == "") || (len(trimmedNamespace) > MaxNamespaceLength) {
		return errors.NewValidationError("namespace must be between 1 and 63 characters").At("namespace")
	}
	trimmedMsg := strings.TrimSpace(v.Message)
	if (trimmedMsg == "") || (len(trimmedMsg) > 1024) {
		return errors.NewValidationError("violation message must be between 1 and 1024 characters")
	}
	return nil
}

func (v PolicyViolationRecord) validateEnums() error {
	switch v.Status {
	case ViolationStatusActive, ViolationStatusResolved, ViolationStatusExempted:
	default:
		return errors.NewValidationError("invalid violation status")
	}
	switch v.Severity {
	case SeverityCritical, SeverityHigh, SeverityMedium, SeverityAdvisory:
	default:
		return errors.NewValidationError("invalid violation severity")
	}
	switch v.EnforcementPoint {
	case EnforcementPointCEL, EnforcementPointPSA, EnforcementPointPC, EnforcementPointBA, EnforcementPointORG, EnforcementPointCI, EnforcementPointACD, EnforcementPointTFP:
		return nil
	default:
		return errors.NewValidationError("invalid enforcement point")
	}
}

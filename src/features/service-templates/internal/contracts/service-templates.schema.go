/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SERVICE TEMPLATES REST SCHEMA & ACL (DM-00..DM-112, OB-03)

 1. Role:
    - Defines HTTP JSON DTOs, strict ToDomain/FromDomain anti-corruption mappings, local route constants,
    and exhaustive DomainError -> sharedErrors.ApplicationError mapping.
    - Instruments schema validation and mapping via instrument.WrapRole at role "schema".
 2. Invariants:
    - Zero untyped maps or interface{} in exported DTOs.
    - Every DomainErrorKind maps deterministically to an existing catalog problem code.
    - Zero comments below the package declaration.
*/
package contracts

import (
	"context"
	"encoding/json"
	stderrors "errors"
	"strings"
	"time"

	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

const (
	RouteServiceTemplates               = "/api/v1/service-templates"
	RouteServiceTemplatesPrefix         = "/api/v1/service-templates/"
	RouteServiceTemplatesInstPrefix     = "/api/v1/service-templates/instantiations/"
	RouteServiceTemplatesLineage        = "/api/v1/service-templates/lineage"
	RouteServiceTemplatesUpgradesPrefix = "/api/v1/service-templates/upgrades/"
	DefaultTemplateBaseBranch           = "platform/template-base"
	LineageSchemaVersion                = "1.0.0"
	LineageFilePath                     = ".platform/lineage.json"
)

type ParameterSpecDTO struct {
	Key            string   `json:"key"`
	Type           string   `json:"type"`
	Required       bool     `json:"required"`
	AllowlistRegex string   `json:"allowlistRegex,omitempty"`
	EnumValues     []string `json:"enumValues,omitempty"`
	MaxLength      int      `json:"maxLength,omitempty"`
}

type TemplateAnswerDTO struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

type TemplateFixtureDTO struct {
	Variant string              `json:"variant"`
	Answers []TemplateAnswerDTO `json:"answers"`
}

type RenderedFileDTO struct {
	Path      string `json:"path"`
	Content   string `json:"content"`
	IsSymlink bool   `json:"isSymlink,omitempty"`
	LinkDest  string `json:"linkDest,omitempty"`
}

type GoldenPathEvidenceDTO struct {
	RunAsNonRoot           bool     `json:"runAsNonRoot"`
	AllowPrivEscalation    bool     `json:"allowPrivilegeEscalation"`
	CapabilitiesDroppedAll bool     `json:"capabilitiesDroppedAll"`
	SeccompRuntimeDefault  bool     `json:"seccompRuntimeDefault"`
	ReadOnlyRootFS         bool     `json:"readOnlyRootFilesystem"`
	ExplicitWritableMounts []string `json:"explicitWritableMounts,omitempty"`
	BaseImagePinnedDigest  bool     `json:"baseImagePinnedDigest"`
	ImagePullPolicy        string   `json:"imagePullPolicy"`
	CIPipelineStages       []string `json:"ciPipelineStages"`
	HasCanaryRollout       bool     `json:"hasCanaryRollout"`
	HasAnalysisTemplate    bool     `json:"hasAnalysisTemplate"`
	HasResourceRequests    bool     `json:"hasResourceRequests"`
	HasResourceLimits      bool     `json:"hasResourceLimits"`
	HasGovernanceLabels    bool     `json:"hasGovernanceLabels"`
	HasAutoscaler          bool     `json:"hasAutoscaler"`
	StaticReplicasPresent  bool     `json:"staticReplicasPresent"`
	HasPDB                 bool     `json:"hasPdb"`
	PDBUnhealthyPolicy     string   `json:"pdbUnhealthyPolicy"`
	HasNetworkPolicyAllow  bool     `json:"hasNetworkPolicyAllow"`
	HasEnvoyOrWasmFilter   bool     `json:"hasEnvoyOrWasmFilter"`
	HasHealthProbes        bool     `json:"hasHealthProbes"`
	HasStatefulRetention   bool     `json:"hasStatefulRetention"`
	HasBackupPlanSelector  bool     `json:"hasBackupPlanSelector"`
	SecretRefsOnly         bool     `json:"secretRefsOnly"`
	SecretMechanism        string   `json:"secretMechanism"`
	HasSubPathSecretMount  bool     `json:"hasSubPathSecretMount"`
	HasTelemetryWired      bool     `json:"hasTelemetryWired"`
	HasSLOsAndAlerts       bool     `json:"hasSlosAndAlerts"`
	HasRunbookLink         bool     `json:"hasRunbookLink"`
	HasOwnershipMetadata   bool     `json:"hasOwnershipMetadata"`
	HasBranchProtection    bool     `json:"hasBranchProtection"`
	HasCodeownersLineage   bool     `json:"hasCodeownersLineage"`
}

type PublishTemplateRequestDTO struct {
	TenantID           string                `json:"tenantId"`
	TemplateID         string                `json:"templateId"`
	Name               string                `json:"name"`
	Runtime            string                `json:"runtime"`
	Variant            string                `json:"variant"`
	SemVer             string                `json:"semver"`
	CommitSHA          string                `json:"commitSha"`
	TagSignature       string                `json:"tagSignature"`
	SignedByKeyID      string                `json:"signedByKeyId"`
	ReviewedByPlatform bool                  `json:"reviewedByPlatform"`
	ReviewedBySecurity bool                  `json:"reviewedBySecurity"`
	OwnerGroup         string                `json:"ownerGroup"`
	AllowedGroups      []string              `json:"allowedGroups"`
	RepoURL            string                `json:"repoUrl"`
	OwnedPaths         []string              `json:"ownedPaths,omitempty"`
	PeerTemplatePaths  []string              `json:"peerTemplatePaths,omitempty"`
	RequestedUnsafe    []string              `json:"requestedUnsafe,omitempty"`
	TemplateFiles      []RenderedFileDTO     `json:"templateFiles"`
	ParameterSchema    []ParameterSpecDTO    `json:"parameterSchema"`
	Fixtures           []TemplateFixtureDTO  `json:"fixtures"`
	PolicySHA          string                `json:"policySha"`
	SecretScanClean    bool                  `json:"secretScanClean"`
	SandboxBuildPassed bool                  `json:"sandboxBuildPassed"`
	GoldenPathEvidence GoldenPathEvidenceDTO `json:"goldenPathEvidence"`
}

type TemplateVersionResponseDTO struct {
	ID         string    `json:"id"`
	PublicID   string    `json:"publicId"`
	TenantID   string    `json:"tenantId"`
	TemplateID string    `json:"templateId"`
	Name       string    `json:"name"`
	Runtime    string    `json:"runtime"`
	Variant    string    `json:"variant"`
	SemVer     string    `json:"semver"`
	CommitSHA  string    `json:"commitSha"`
	OwnerGroup string    `json:"ownerGroup"`
	RepoURL    string    `json:"repoUrl"`
	PolicySHA  string    `json:"policySha"`
	Status     string    `json:"status"`
	Version    int64     `json:"version"`
	CreatedAt  time.Time `json:"createdAt"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

type LifecycleTransitionRequestDTO struct {
	TargetStatus string `json:"targetStatus"`
	Reason       string `json:"reason,omitempty"`
	Version      int64  `json:"version"`
}

type InstantiateTemplateRequestDTO struct {
	TenantID         string              `json:"tenantId"`
	ServiceName      string              `json:"serviceName"`
	Namespace        string              `json:"namespace"`
	OwnerGroup       string              `json:"ownerGroup"`
	CostCenter       string              `json:"costCenter"`
	Environment      string              `json:"environment"`
	ImageRef         string              `json:"imageRef"`
	IncidentTier     string              `json:"incidentTier,omitempty"`
	OnCallPager      string              `json:"onCallPager,omitempty"`
	RunbookURL       string              `json:"runbookUrl,omitempty"`
	Answers          []TemplateAnswerDTO `json:"answers"`
	ExistingServices []string            `json:"existingServices,omitempty"`
	BotSigningKeyID  string              `json:"botSigningKeyId,omitempty"`
}

type ScaffoldRequestResponseDTO struct {
	ID                string    `json:"id"`
	PublicID          string    `json:"publicId"`
	TenantID          string    `json:"tenantId"`
	IdempotencyKey    string    `json:"idempotencyKey"`
	TemplateVersionID string    `json:"templateVersionId"`
	TemplateID        string    `json:"templateId"`
	TemplateSemVer    string    `json:"templateSemver"`
	TemplateSHA       string    `json:"templateSha"`
	ServiceName       string    `json:"serviceName"`
	Namespace         string    `json:"namespace"`
	OwnerGroup        string    `json:"ownerGroup"`
	RepoURL           string    `json:"repoUrl,omitempty"`
	InitialCommitSHA  string    `json:"initialCommitSha,omitempty"`
	WorkloadRequestID string    `json:"workloadRequestId,omitempty"`
	Status            string    `json:"status"`
	FailureReason     string    `json:"failureReason,omitempty"`
	Version           int64     `json:"version"`
	CreatedAt         time.Time `json:"createdAt"`
	UpdatedAt         time.Time `json:"updatedAt"`
}

type WorkloadStatusUpdateRequestDTO struct {
	ObservedReady bool   `json:"observedReady"`
	Rejected      bool   `json:"rejected"`
	Reason        string `json:"reason,omitempty"`
	Version       int64  `json:"version"`
}

type ServiceLineageResponseDTO struct {
	ID                string              `json:"id"`
	PublicID          string              `json:"publicId"`
	TenantID          string              `json:"tenantId"`
	ServiceName       string              `json:"serviceName"`
	Namespace         string              `json:"namespace"`
	OwnerGroup        string              `json:"ownerGroup"`
	TemplateID        string              `json:"templateId"`
	TemplateVersionID string              `json:"templateVersionId"`
	TemplateVersion   string              `json:"templateVersion"`
	TemplateCommitSHA string              `json:"templateCommitSha"`
	GeneratorVersion  string              `json:"generatorVersion"`
	ParametersDigest  string              `json:"parametersDigest"`
	RepoURL           string              `json:"repoUrl"`
	BaseBranch        string              `json:"baseBranch"`
	OffPath           bool                `json:"offPath"`
	ConflictStreak    int                 `json:"conflictStreak"`
	Answers           []TemplateAnswerDTO `json:"answers"`
	ScaffoldedAt      time.Time           `json:"scaffoldedAt"`
	Version           int64               `json:"version"`
}

type UpgradeFleetRequestDTO struct {
	TenantID         string `json:"tenantId"`
	Class            string `json:"class"`
	CVEID            string `json:"cveId,omitempty"`
	PolicyPromoted   bool   `json:"policyPromoted,omitempty"`
	TemplateFixedPre bool   `json:"templateFixedPre,omitempty"`
}

type UpgradePRResponseDTO struct {
	ID            string    `json:"id"`
	PublicID      string    `json:"publicId"`
	TenantID      string    `json:"tenantId"`
	LineageID     string    `json:"lineageId"`
	ServiceName   string    `json:"serviceName"`
	FromVersion   string    `json:"fromVersion"`
	ToVersion     string    `json:"toVersion"`
	Class         string    `json:"class"`
	SLADeadline   time.Time `json:"slaDeadline"`
	PRURL         string    `json:"prUrl,omitempty"`
	BranchName    string    `json:"branchName"`
	HasConflicts  bool      `json:"hasConflicts"`
	ConflictFiles []string  `json:"conflictFiles,omitempty"`
	CIPassed      bool      `json:"ciPassed"`
	PolicyPassed  bool      `json:"policyPassed"`
	Status        string    `json:"status"`
	Version       int64     `json:"version"`
	CreatedAt     time.Time `json:"createdAt"`
	UpdatedAt     time.Time `json:"updatedAt"`
}

type ResolveUpgradeRequestDTO struct {
	Event        string `json:"event"`
	CIPassed     bool   `json:"ciPassed"`
	PolicyPassed bool   `json:"policyPassed"`
	Version      int64  `json:"version"`
}

func PublishDTOToDomain(ctx context.Context, dto PublishTemplateRequestDTO) (TemplateVersion, error) {
	var out TemplateVersion
	err := instrument.WrapRole(ctx, instrument.RoleSpanSpec{
		Feature: "service-templates", Role: "schema", Op: "publish_to_domain", MinDepth: instrument.D1,
	}, func(c context.Context) error {
		if strings.TrimSpace(dto.TemplateID) == "" || strings.TrimSpace(dto.SemVer) == "" {
			return NewDomainError(DomainErrValidation, "ST-SCHEMA-01", "templateId and semver are required")
		}
		out = buildTemplateFromDTO(dto)
		return nil
	})
	return out, err
}

func buildTemplateFromDTO(dto PublishTemplateRequestDTO) TemplateVersion {
	return TemplateVersion{
		TenantID:           strings.TrimSpace(dto.TenantID),
		TemplateID:         strings.TrimSpace(dto.TemplateID),
		Name:               strings.TrimSpace(dto.Name),
		Runtime:            strings.TrimSpace(dto.Runtime),
		Variant:            TemplateVariant(strings.ToUpper(strings.TrimSpace(dto.Variant))),
		SemVer:             strings.TrimSpace(dto.SemVer),
		CommitSHA:          strings.TrimSpace(dto.CommitSHA),
		TagSignature:       strings.TrimSpace(dto.TagSignature),
		SignedByKeyID:      strings.TrimSpace(dto.SignedByKeyID),
		ReviewedByPlatform: dto.ReviewedByPlatform,
		ReviewedBySecurity: dto.ReviewedBySecurity,
		OwnerGroup:         strings.TrimSpace(dto.OwnerGroup),
		AllowedGroups:      dto.AllowedGroups,
		RepoURL:            strings.TrimSpace(dto.RepoURL),
		OwnedPaths:         dto.OwnedPaths,
		PeerTemplatePaths:  dto.PeerTemplatePaths,
		RequestedUnsafe:    dto.RequestedUnsafe,
		TemplateFiles:      mapFilesFromDTO(dto.TemplateFiles),
		ParameterSchema:    mapParamSpecsFromDTO(dto.ParameterSchema),
		Fixtures:           mapFixturesFromDTO(dto.Fixtures),
		PolicySHA:          strings.TrimSpace(dto.PolicySHA),
		Status:             TemplateStatusDraft,
		SecretScanClean:    dto.SecretScanClean,
		SandboxBuildPassed: dto.SandboxBuildPassed,
		GoldenPathEvidence: mapEvidenceFromDTO(dto.GoldenPathEvidence),
	}
}

func mapFilesFromDTO(in []RenderedFileDTO) []RenderedFile {
	out := make([]RenderedFile, 0, len(in))
	for _, f := range in {
		out = append(out, RenderedFile{Path: f.Path, Content: f.Content, IsSymlink: f.IsSymlink, LinkDest: f.LinkDest})
	}
	return out
}

func mapParamSpecsFromDTO(in []ParameterSpecDTO) []ParameterSpec {
	out := make([]ParameterSpec, 0, len(in))
	for _, p := range in {
		out = append(out, ParameterSpec{
			Key: p.Key, Type: ParameterType(strings.ToUpper(strings.TrimSpace(p.Type))),
			Required: p.Required, AllowlistRegex: p.AllowlistRegex, EnumValues: p.EnumValues, MaxLength: p.MaxLength,
		})
	}
	return out
}

func mapFixturesFromDTO(in []TemplateFixtureDTO) []TemplateFixture {
	out := make([]TemplateFixture, 0, len(in))
	for _, fx := range in {
		out = append(out, TemplateFixture{
			Variant: TemplateVariant(strings.ToUpper(strings.TrimSpace(fx.Variant))),
			Answers: mapAnswersFromDTO(fx.Answers),
		})
	}
	return out
}

func mapAnswersFromDTO(in []TemplateAnswerDTO) []TemplateAnswer {
	out := make([]TemplateAnswer, 0, len(in))
	for _, a := range in {
		out = append(out, TemplateAnswer{Key: strings.TrimSpace(a.Key), Value: a.Value})
	}
	return out
}

func mapEvidenceFromDTO(e GoldenPathEvidenceDTO) GoldenPathEvidence {
	return GoldenPathEvidence{
		RunAsNonRoot: e.RunAsNonRoot, AllowPrivEscalation: e.AllowPrivEscalation,
		CapabilitiesDroppedAll: e.CapabilitiesDroppedAll, SeccompRuntimeDefault: e.SeccompRuntimeDefault,
		ReadOnlyRootFS: e.ReadOnlyRootFS, ExplicitWritableMounts: e.ExplicitWritableMounts,
		BaseImagePinnedDigest: e.BaseImagePinnedDigest, ImagePullPolicy: e.ImagePullPolicy,
		CIPipelineStages: e.CIPipelineStages, HasCanaryRollout: e.HasCanaryRollout,
		HasAnalysisTemplate: e.HasAnalysisTemplate, HasResourceRequests: e.HasResourceRequests,
		HasResourceLimits: e.HasResourceLimits, HasGovernanceLabels: e.HasGovernanceLabels,
		HasAutoscaler: e.HasAutoscaler, StaticReplicasPresent: e.StaticReplicasPresent,
		HasPDB: e.HasPDB, PDBUnhealthyPolicy: e.PDBUnhealthyPolicy,
		HasNetworkPolicyAllow: e.HasNetworkPolicyAllow, HasEnvoyOrWasmFilter: e.HasEnvoyOrWasmFilter,
		HasHealthProbes: e.HasHealthProbes, HasStatefulRetention: e.HasStatefulRetention,
		HasBackupPlanSelector: e.HasBackupPlanSelector, SecretRefsOnly: e.SecretRefsOnly,
		SecretMechanism:       SecretMechanism(strings.ToUpper(strings.TrimSpace(e.SecretMechanism))),
		HasSubPathSecretMount: e.HasSubPathSecretMount, HasTelemetryWired: e.HasTelemetryWired,
		HasSLOsAndAlerts: e.HasSLOsAndAlerts, HasRunbookLink: e.HasRunbookLink,
		HasOwnershipMetadata: e.HasOwnershipMetadata, HasBranchProtection: e.HasBranchProtection,
		HasCodeownersLineage: e.HasCodeownersLineage,
	}
}

func InstantiateDTOToDomain(ctx context.Context, tplID string, dto InstantiateTemplateRequestDTO) (InstantiateCommand, error) {
	var out InstantiateCommand
	err := instrument.WrapRole(ctx, instrument.RoleSpanSpec{
		Feature: "service-templates", Role: "schema", Op: "instantiate_to_domain", MinDepth: instrument.D1,
	}, func(c context.Context) error {
		if strings.TrimSpace(tplID) == "" || strings.TrimSpace(dto.ServiceName) == "" {
			return NewDomainError(DomainErrValidation, "ST-SCHEMA-02", "template version id and serviceName are required")
		}
		out = InstantiateCommand{
			TenantID: strings.TrimSpace(dto.TenantID), TemplateVerID: strings.TrimSpace(tplID),
			ServiceName: strings.TrimSpace(dto.ServiceName), Namespace: strings.TrimSpace(dto.Namespace),
			OwnerGroup: strings.TrimSpace(dto.OwnerGroup), CostCenter: strings.TrimSpace(dto.CostCenter),
			Environment: strings.TrimSpace(dto.Environment), ImageRef: strings.TrimSpace(dto.ImageRef),
			IncidentTier: strings.TrimSpace(dto.IncidentTier), OnCallPager: strings.TrimSpace(dto.OnCallPager),
			RunbookURL: strings.TrimSpace(dto.RunbookURL), Answers: mapAnswersFromDTO(dto.Answers),
			ExistingServices: dto.ExistingServices, BotSigningKeyID: strings.TrimSpace(dto.BotSigningKeyID),
		}
		return nil
	})
	return out, err
}

func TemplateVersionToDTO(t TemplateVersion) TemplateVersionResponseDTO {
	return TemplateVersionResponseDTO{
		ID: t.ID, PublicID: t.PublicID, TenantID: t.TenantID, TemplateID: t.TemplateID,
		Name: t.Name, Runtime: t.Runtime, Variant: string(t.Variant), SemVer: t.SemVer,
		CommitSHA: t.CommitSHA, OwnerGroup: t.OwnerGroup, RepoURL: t.RepoURL,
		PolicySHA: t.PolicySHA, Status: string(t.Status), Version: t.Version,
		CreatedAt: t.CreatedAt, UpdatedAt: t.UpdatedAt,
	}
}

func ScaffoldRequestToDTO(s ScaffoldRequest) ScaffoldRequestResponseDTO {
	return ScaffoldRequestResponseDTO{
		ID: s.ID, PublicID: s.PublicID, TenantID: s.TenantID, IdempotencyKey: s.IdempotencyKey,
		TemplateVersionID: s.TemplateVersionID, TemplateID: s.TemplateID, TemplateSemVer: s.TemplateSemVer,
		TemplateSHA: s.TemplateSHA, ServiceName: s.ServiceName, Namespace: s.Namespace,
		OwnerGroup: s.OwnerGroup, RepoURL: s.RepoURL, InitialCommitSHA: s.InitialCommitSHA,
		WorkloadRequestID: s.WorkloadRequestID, Status: string(s.Status), FailureReason: s.FailureReason,
		Version: s.Version, CreatedAt: s.CreatedAt, UpdatedAt: s.UpdatedAt,
	}
}

func LineageToDTO(l ServiceLineage) ServiceLineageResponseDTO {
	ans := make([]TemplateAnswerDTO, 0, len(l.Answers))
	for _, a := range l.Answers {
		ans = append(ans, TemplateAnswerDTO{Key: a.Key, Value: a.Value})
	}
	return ServiceLineageResponseDTO{
		ID: l.ID, PublicID: l.PublicID, TenantID: l.TenantID, ServiceName: l.ServiceName,
		Namespace: l.Namespace, OwnerGroup: l.OwnerGroup, TemplateID: l.TemplateID,
		TemplateVersionID: l.TemplateVersionID, TemplateVersion: l.TemplateVersion,
		TemplateCommitSHA: l.TemplateCommitSHA, GeneratorVersion: l.GeneratorVersion,
		ParametersDigest: l.ParametersDigest, RepoURL: l.RepoURL, BaseBranch: l.BaseBranch,
		OffPath: l.OffPath, ConflictStreak: l.ConflictStreak, Answers: ans,
		ScaffoldedAt: l.ScaffoldedAt, Version: l.Version,
	}
}

func UpgradePRToDTO(u UpgradePR) UpgradePRResponseDTO {
	return UpgradePRResponseDTO{
		ID: u.ID, PublicID: u.PublicID, TenantID: u.TenantID, LineageID: u.LineageID,
		ServiceName: u.ServiceName, FromVersion: u.FromVersion, ToVersion: u.ToVersion,
		Class: string(u.Class), SLADeadline: u.SLADeadline, PRURL: u.PRURL,
		BranchName: u.BranchName, HasConflicts: u.HasConflicts, ConflictFiles: u.ConflictFiles,
		CIPassed: u.CIPassed, PolicyPassed: u.PolicyPassed, Status: string(u.Status),
		Version: u.Version, CreatedAt: u.CreatedAt, UpdatedAt: u.UpdatedAt,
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
		return sharedErrors.NewInternalError("service-templates error", err)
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

func MarshalSubjectOutboxPayload(subject string) (string, error) {
	payload, err := json.Marshal(struct {
		Subject string `json:"subject"`
	}{Subject: subject})
	if err != nil {
		return "", err
	}
	return string(payload), nil
}

func AppendLineageManifestFile(files []RenderedFile, manifest LineageManifest) ([]RenderedFile, error) {
	raw, err := json.MarshalIndent(struct {
		SchemaVersion     string `json:"schema_version"`
		TemplateID        string `json:"template_id"`
		TemplateVersion   string `json:"template_version"`
		TemplateCommitSHA string `json:"template_commit_sha"`
		ScaffoldedAt      string `json:"scaffolded_at"`
		GeneratorVersion  string `json:"generator_version"`
		ParametersDigest  string `json:"parameters_digest"`
	}{
		SchemaVersion: manifest.SchemaVersion, TemplateID: manifest.TemplateID,
		TemplateVersion: manifest.TemplateVersion, TemplateCommitSHA: manifest.TemplateCommitSHA,
		ScaffoldedAt:     manifest.ScaffoldedAt.UTC().Format("2006-01-02T15:04:05Z"),
		GeneratorVersion: manifest.GeneratorVersion, ParametersDigest: manifest.ParametersDigest,
	}, "", "  ")
	if err != nil {
		return nil, err
	}
	out := append([]RenderedFile(nil), files...)
	return append(out, RenderedFile{Path: LineageFilePath, Content: string(raw)}), nil
}

/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SERVICE INSTANTIATION WORKFLOW (§4, ADR-001, ADR-004)

 1. Role:
    - Pure domain workflow executing pre-materialization validation, deterministic UUIDv5
      idempotency-key synthesis, LineageManifest construction, and WorkloadHandoffSpec synthesis.
    - Guarantees templates never provision infrastructure directly (T-1, P0-02).
 2. Invariants:
    - Zero I/O, zero time.Now(), zero rand; deterministic UUIDv5 from tenant_id + "/" + service_name.
    - Every function <= 30 lines and <= 5 parameters; zero comments below package.
*/
package workflows

import (
	"crypto/sha1"
	"fmt"
	"time"

	"internal-developer-platform/src/features/service-templates/internal/contracts"
	"internal-developer-platform/src/features/service-templates/internal/domain/machines"
	"internal-developer-platform/src/features/service-templates/internal/domain/rules"
)

type InstantiationPlan struct {
	IdempotencyKey   string
	ParametersDigest string
	LineageManifest  contracts.LineageManifest
	WorkloadSpec     contracts.WorkloadHandoffSpec
	NextStatus       contracts.ScaffoldRequestStatus
}

func DeriveDeterministicIdempotencyKey(tenantID string, serviceName string) string {
	sum := sha1.Sum([]byte(tenantID + "/" + serviceName))
	sum[6] = (sum[6] & 0x0f) | 0x50
	sum[8] = (sum[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", sum[0:4], sum[4:6], sum[6:8], sum[8:10], sum[10:16])
}

func PrepareInstantiationPlan(
	tpl contracts.TemplateVersion,
	cmd contracts.InstantiateCommand,
	cfg contracts.ServiceTemplatesPolicyConfig,
	now time.Time,
) (InstantiationPlan, error) {
	if err := cfg.Validate(); err != nil {
		return InstantiationPlan{}, err
	}
	if err := rules.AuthorizeTemplateInstantiation(tpl, cmd); err != nil {
		return InstantiationPlan{}, err
	}
	if err := rules.ValidateScaffoldParameters(tpl, cmd, cfg); err != nil {
		return InstantiationPlan{}, err
	}
	nextStatus, err := machines.TransitionScaffoldState(contracts.ScaffoldStatusPending, machines.EventScaffoldValidate)
	if err != nil {
		return InstantiationPlan{}, err
	}
	return buildPlanResult(tpl, cmd, cfg, now, nextStatus), nil
}

func buildPlanResult(
	tpl contracts.TemplateVersion,
	cmd contracts.InstantiateCommand,
	cfg contracts.ServiceTemplatesPolicyConfig,
	now time.Time,
	nextStatus contracts.ScaffoldRequestStatus,
) InstantiationPlan {
	idempKey := cmd.IdempotencyKey
	if idempKey == "" {
		idempKey = DeriveDeterministicIdempotencyKey(cmd.TenantID, cmd.ServiceName)
	}
	digest := rules.ComputeParametersDigest(cmd.Answers)
	return InstantiationPlan{
		IdempotencyKey:   idempKey,
		ParametersDigest: digest,
		LineageManifest: contracts.LineageManifest{
			SchemaVersion:     "1.0.0",
			TemplateID:        tpl.TemplateID,
			TemplateVersion:   tpl.SemVer,
			TemplateCommitSHA: tpl.CommitSHA,
			ScaffoldedAt:      now.UTC(),
			GeneratorVersion:  cfg.DefaultGeneratorVersion,
			ParametersDigest:  digest,
		},
		WorkloadSpec: buildWorkloadHandoffSpec(buildWorkloadSpecInput{Tpl: tpl, Cmd: cmd, IdempKey: idempKey, Cfg: cfg}),
		NextStatus:   nextStatus,
	}
}

type buildWorkloadSpecInput struct {
	Tpl      contracts.TemplateVersion
	Cmd      contracts.InstantiateCommand
	IdempKey string
	Cfg      contracts.ServiceTemplatesPolicyConfig
}

func buildWorkloadHandoffSpec(in buildWorkloadSpecInput) contracts.WorkloadHandoffSpec {
	tier := in.Cmd.IncidentTier
	if tier == "" {
		tier = in.Cfg.DefaultTier
	}
	return contracts.WorkloadHandoffSpec{
		ID: "wl-" + in.Cmd.ServiceName, TenantID: in.Cmd.TenantID, ServiceID: in.Cmd.ServiceName,
		Namespace: in.Cmd.Namespace, WorkloadName: in.Cmd.ServiceName, Image: in.Cmd.ImageRef,
		Replicas: in.Cfg.DefaultReplicas, CPURequest: in.Cfg.DefaultCPURequest, CPULimit: in.Cfg.DefaultCPULimit,
		MemoryRequest: in.Cfg.DefaultMemoryRequest, MemoryLimit: in.Cfg.DefaultMemoryLimit,
		IdempotencyKey: in.IdempKey, CostCenter: in.Cmd.CostCenter, Owner: in.Cmd.OwnerGroup,
		Environment: in.Cmd.Environment, IncidentTier: tier, OnCallPager: in.Cmd.OnCallPager,
		RunbookURL: in.Cmd.RunbookURL, TemplateID: in.Tpl.TemplateID, TemplateVer: in.Tpl.SemVer, TemplateSHA: in.Tpl.CommitSHA,
	}
}

func VerifyRenderedArtifacts(
	files []contracts.RenderedFile,
	cfg contracts.ServiceTemplatesPolicyConfig,
) error {
	if len(files) == 0 {
		return contracts.NewDomainError(contracts.DomainErrRuleViolated, "ST-RENDER-01", "rendered template produced zero files")
	}
	return rules.ValidateOutputPathContainment(files, cfg)
}

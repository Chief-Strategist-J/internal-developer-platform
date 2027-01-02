/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SERVICE TEMPLATES DOMAIN ORCHESTRATOR (V.3 role 06, DM-13, DM-34, DM-42, OB-03..80)

 1. Commands & Queries (I-A.3):
    - COMMAND PublishTemplate: evaluates §3 publishing gates, renders fixtures, runs CEL policy & sandbox CI,
    transitions DRAFT -> ACTIVE, and persists template + outbox atomically.
    - COMMAND TransitionTemplateLifecycle: validates expected version (DM-34), transitions ACTIVE -> DEPRECATED -> YANKED with outbox.
    - COMMAND InstantiateService: executes pure InstantiationPlan, persists ledger intent, renders sandbox,
    verifies policy/CI outside DB tx (DM-42), creates protected repo, submits Workload API request,
    and completes lineage + outbox atomically.
    - COMMAND ObserveWorkloadHandoff: validates expected version (DM-34), advances scaffold state to FIRST_DEPLOY_READY or PENDING_ARCHIVE.
    - COMMAND TriggerFleetUpgrade: re-renders old/target templates, runs native git merge-file 3-way merge, opens upgrade PRs,
    and persists PR + off-path streak + outbox atomically.
    - COMMAND ResolveUpgradePR: validates expected version (DM-34), advances UpgradePR through resolution, checks, merge, or off-path.
    - QUERY GetTemplateVersion, ListTemplateVersions, GetScaffoldRequest, GetLineageByService, ListLineage, GetUpgradePR.
 2. Invariants:
    - Zero DB transactions held during remote port calls (DM-42); zero time.Now() or rand; zero inline comments.
    - Every error return captures stack at origin via instrument.FromExternal / instrument.NewError (OB-32).
*/
package service

import (
	"context"
	stderrors "errors"
	"fmt"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/service-templates/internal/contracts"
	"internal-developer-platform/src/features/service-templates/internal/domain/machines"
	"internal-developer-platform/src/features/service-templates/internal/domain/rules"
	"internal-developer-platform/src/features/service-templates/internal/domain/workflows"
	"internal-developer-platform/src/features/service-templates/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/kernel"
)

type ServiceDeps struct {
	Repo            ports.TemplateRepositoryPort
	Renderer        ports.TemplateRendererPort
	PolicyEvaluator ports.PolicyEvaluatorPort
	CISandbox       ports.CISandboxPort
	SCM             ports.SCMPort
	WorkloadHandoff ports.WorkloadHandoffPort
	MergeEngine     ports.MergeEnginePort
	Clock           ports.ClockPort
	IDGen           ports.IDGeneratorPort
	Policies        ports.PolicyStorePort
	Audit           ports.PolicyAuditPort
	MaxPageLimit    int
}

type TransitionLifecycleInput struct {
	TenantID          string
	TemplateVersionID string
	Event             machines.TemplateLifecycleEvent
	ExpectedVersion   int64
}

type ObserveWorkloadInput struct {
	TenantID        string
	ScaffoldID      string
	Ready           bool
	Reason          string
	ExpectedVersion int64
}

type ResolveUpgradeInput struct {
	TenantID        string
	UpgradeID       string
	Event           string
	CIPassed        bool
	PolicyPassed    bool
	ExpectedVersion int64
}

type ServiceTemplatesService struct {
	deps ServiceDeps
}

func NewServiceTemplatesService(deps ServiceDeps) (*ServiceTemplatesService, error) {
	if err := validateServiceDeps(deps); err != nil {
		return nil, err
	}
	return &ServiceTemplatesService{deps: deps}, nil
}

func validateServiceDeps(deps ServiceDeps) error {
	if deps.Repo == nil || deps.Renderer == nil || deps.PolicyEvaluator == nil || deps.CISandbox == nil {
		return instrument.NewError("ConfigError", "repository, renderer, policy evaluator, and CI sandbox ports are required")
	}
	if deps.SCM == nil || deps.WorkloadHandoff == nil || deps.MergeEngine == nil || deps.Clock == nil || deps.IDGen == nil {
		return instrument.NewError("ConfigError", "SCM, workload handoff, merge engine, clock, and ID generator ports are required")
	}
	if deps.Policies == nil || deps.Audit == nil || deps.MaxPageLimit <= 0 {
		return instrument.NewError("ConfigError", "policy store, policy audit and page limit are required")
	}
	return nil
}

func (s *ServiceTemplatesService) PublishTemplate(ctx context.Context, tpl contracts.TemplateVersion) (*contracts.TemplateVersion, error) {
	return instrument.SpanResultWithDepth(ctx, "service_templates.service.publish_template", instrument.D1, func(c context.Context) (*contracts.TemplateVersion, error) {
		c, pErr := s.withPolicy(c, tpl.TenantID)
		if pErr != nil {
			return nil, pErr
		}
		now := s.deps.Clock.NowUTC()
		tpl.ID, tpl.PublicID = s.deps.IDGen.NewUUID(), s.deps.IDGen.NewPublicID("tpl")
		tpl.Status, tpl.Version, tpl.CreatedAt, tpl.UpdatedAt = contracts.TemplateStatusDraft, 1, now, now
		if err := s.runPublishVerification(c, &tpl); err != nil {
			return nil, err
		}
		evt, err := s.buildOutboxEvent(outboxInput{TenantID: tpl.TenantID, AggType: "service_templates", AggID: tpl.ID, AggVer: tpl.Version, EventType: "service-templates.template.published.v1", Subject: tpl.PublicID})
		if err != nil {
			return nil, err
		}
		if err := s.deps.Repo.SaveTemplateVersionWithOutbox(c, tpl, evt); err != nil {
			return nil, mapPortErr(c, err)
		}
		return &tpl, nil
	}, attribute.String("tenant.id", tpl.TenantID), attribute.String("template.id", tpl.TemplateID))
}

func (s *ServiceTemplatesService) runPublishVerification(ctx context.Context, tpl *contracts.TemplateVersion) error {
	err := instrument.WrapRole(ctx, instrument.RoleSpanSpec{Feature: "service-templates", Role: "rules", Op: "publish_gates", MinDepth: instrument.D1}, func(c context.Context) error {
		gErr := rules.EvaluatePublishGates(*tpl, s.pol(ctx))
		instrument.AddEvent(c, "rule.decision", attribute.String("rule.table", "publish_gates"), attribute.Bool("rule.allowed", gErr == nil))
		return instrument.FromExternal(gErr)
	})
	if err != nil {
		instrument.AddEvent(ctx, "publish.gates_rejected", attribute.String("reason", err.Error()))
		instrument.Log(ctx, observability.LogLevelWarn, "template publish gates rejected", observability.String("template_id", tpl.TemplateID))
		return err
	}
	if err := s.verifyPublishFixtures(ctx, *tpl); err != nil {
		return err
	}
	nextStatus, err := s.transitionTemplateInRole(ctx, tpl.Status, machines.EventPublishTemplate, true)
	if err != nil {
		return err
	}
	tpl.Status = nextStatus
	return nil
}

func (s *ServiceTemplatesService) verifyPublishFixtures(ctx context.Context, tpl contracts.TemplateVersion) error {
	for _, fx := range tpl.Fixtures {
		rendered, err := s.deps.Renderer.Render(ctx, ports.RenderInput{
			TemplateID: tpl.TemplateID, TemplateFiles: tpl.TemplateFiles,
			Answers: fx.Answers, PolicyConfig: s.pol(ctx),
		})
		if err != nil {
			return mapPortErr(ctx, err)
		}
		if err := s.checkRenderedFixture(ctx, tpl, rendered.Files); err != nil {
			return err
		}
	}
	return nil
}

func (s *ServiceTemplatesService) checkRenderedFixture(ctx context.Context, tpl contracts.TemplateVersion, files []contracts.RenderedFile) error {
	policyRes, err := s.deps.PolicyEvaluator.EvaluateRendered(ctx, ports.PolicyEvalInput{
		TenantID: tpl.TenantID, Namespace: "fixture-ns", Service: "fixture-svc", Variant: tpl.Variant,
		PolicySHA: tpl.PolicySHA, ImageRef: "registry.internal/app@sha256:0000000000000000000000000000000000000000000000000000000000000000",
		Evidence: tpl.GoldenPathEvidence, CostCenter: "platform", OwnerGroup: tpl.OwnerGroup, RequestID: tpl.ID,
	})
	if err != nil {
		return mapPortErr(ctx, err)
	}
	if !policyRes.Allowed {
		return instrument.FromExternal(contracts.NewDomainError(contracts.DomainErrRuleViolated, "ST-PUB-CEL", fmt.Sprintf("fixture failed policy rules: %v", policyRes.FailingRuleIDs)))
	}
	ciRes, ciErr := s.deps.CISandbox.VerifyBuildAndAttest(ctx, ports.CISandboxInput{TemplateID: tpl.TemplateID, SemVer: tpl.SemVer, CommitSHA: tpl.CommitSHA, Files: files})
	if ciErr != nil {
		return mapPortErr(ctx, ciErr)
	}
	if !ciRes.Passed {
		return instrument.FromExternal(contracts.NewDomainError(contracts.DomainErrRuleViolated, "ST-PUB-CI", "fixture failed sandbox CI verification"))
	}
	return nil
}

func (s *ServiceTemplatesService) transitionTemplateInRole(ctx context.Context, cur contracts.TemplateVersionStatus, ev machines.TemplateLifecycleEvent, gates bool) (contracts.TemplateVersionStatus, error) {
	var next contracts.TemplateVersionStatus
	err := instrument.WrapRole(ctx, instrument.RoleSpanSpec{Feature: "service-templates", Role: "machine", Op: "template_lifecycle", MinDepth: instrument.D1}, func(c context.Context) error {
		var tErr error
		next, tErr = machines.TransitionTemplateVersion(cur, ev, gates)
		if tErr == nil {
			addTransitionEvent(c, string(cur), string(next), string(ev))
		}
		return instrument.FromExternal(tErr)
	})
	return next, err
}

func (s *ServiceTemplatesService) TransitionTemplateLifecycle(ctx context.Context, in TransitionLifecycleInput) (*contracts.TemplateVersion, error) {
	return instrument.SpanResultWithDepth(ctx, "service_templates.service.transition_template", instrument.D1, func(c context.Context) (*contracts.TemplateVersion, error) {
		tpl, err := s.deps.Repo.GetTemplateVersionByID(c, in.TenantID, in.TemplateVersionID)
		if err != nil {
			return nil, mapPortErr(c, err)
		}
		if vErr := checkExpectedVersion(c, in.ExpectedVersion, tpl.Version); vErr != nil {
			return nil, vErr
		}
		next, err := s.transitionTemplateInRole(c, tpl.Status, in.Event, true)
		if err != nil {
			return nil, err
		}
		tpl.Status, tpl.Version, tpl.UpdatedAt = next, in.ExpectedVersion+1, s.deps.Clock.NowUTC()
		evt, err := s.buildOutboxEvent(outboxInput{TenantID: in.TenantID, AggType: "service_templates", AggID: tpl.ID, AggVer: tpl.Version, EventType: "service-templates.template.lifecycle.v1", Subject: string(next)})
		if err != nil {
			return nil, err
		}
		if err := s.deps.Repo.UpdateTemplateLifecycleWithOutbox(c, *tpl, in.ExpectedVersion, evt); err != nil {
			return nil, mapPortErr(c, err)
		}
		return tpl, nil
	}, attribute.String("tenant.id", in.TenantID), attribute.String("template.version_id", in.TemplateVersionID))
}

func (s *ServiceTemplatesService) GetTemplateVersion(ctx context.Context, tenantID string, id string) (*contracts.TemplateVersion, error) {
	return instrument.SpanResultWithDepth(ctx, "service_templates.service.get_template", instrument.D2, func(c context.Context) (*contracts.TemplateVersion, error) {
		tpl, err := s.deps.Repo.GetTemplateVersionByID(c, tenantID, id)
		if err != nil {
			return nil, mapPortErr(c, err)
		}
		return tpl, nil
	}, attribute.String("tenant.id", tenantID), attribute.String("template.version_id", id))
}

func (s *ServiceTemplatesService) ListTemplateVersions(ctx context.Context, filter contracts.TemplateFilter) ([]contracts.TemplateVersion, error) {
	return instrument.SpanResultWithDepth(ctx, "service_templates.service.list_templates", instrument.D2, func(c context.Context) ([]contracts.TemplateVersion, error) {
		items, err := s.deps.Repo.ListTemplateVersions(c, filter)
		if err != nil {
			return nil, mapPortErr(c, err)
		}
		return items, nil
	}, attribute.String("tenant.id", filter.TenantID))
}

func (s *ServiceTemplatesService) InstantiateService(ctx context.Context, cmd contracts.InstantiateCommand) (*contracts.ScaffoldRequest, error) {
	return instrument.SpanResultWithDepth(ctx, "service_templates.service.instantiate", instrument.D1, func(c context.Context) (*contracts.ScaffoldRequest, error) {
		instrument.Snapshot(c, "instantiate.request",
			instrument.SnapshotField{Key: "tenant.id", Value: cmd.TenantID, Class: instrument.DataClassInternal},
			instrument.SnapshotField{Key: "service.name", Value: cmd.ServiceName, Class: instrument.DataClassPublic},
			instrument.SnapshotField{Key: "requested.by", Value: cmd.RequestedBy, Class: instrument.DataClassPersonal},
		)
		return s.executeInstantiation(c, cmd)
	}, attribute.String("tenant.id", cmd.TenantID), attribute.String("service.name", cmd.ServiceName))
}

func (s *ServiceTemplatesService) executeInstantiation(ctx context.Context, cmd contracts.InstantiateCommand) (*contracts.ScaffoldRequest, error) {
	ctx, err := s.withPolicy(ctx, cmd.TenantID)
	if err != nil {
		return nil, err
	}
	tpl, plan, existing, err := s.prepareInstantiationContext(ctx, cmd)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return existing, nil
	}
	req := s.buildInitialScaffoldRecord(tpl, cmd, plan)
	if err := s.deps.Repo.CreateScaffoldRequest(ctx, req); err != nil {
		return nil, mapPortErr(ctx, err)
	}
	rendered, err := s.renderAndVerifyScaffold(ctx, tpl, cmd, plan, &req)
	if err != nil {
		return nil, err
	}
	return s.materializeAndHandoff(ctx, materializeInput{Tpl: tpl, Cmd: cmd, Plan: plan, Files: rendered}, &req)
}

func (s *ServiceTemplatesService) prepareInstantiationContext(ctx context.Context, cmd contracts.InstantiateCommand) (contracts.TemplateVersion, workflows.InstantiationPlan, *contracts.ScaffoldRequest, error) {
	idempKey := cmd.IdempotencyKey
	if idempKey == "" {
		idempKey = workflows.DeriveDeterministicIdempotencyKey(cmd.TenantID, cmd.ServiceName)
	}
	if prev, pErr := s.deps.Repo.GetScaffoldRequestByIdempotency(ctx, cmd.TenantID, idempKey); pErr != nil {
		return contracts.TemplateVersion{}, workflows.InstantiationPlan{}, nil, mapPortErr(ctx, pErr)
	} else if prev != nil {
		return contracts.TemplateVersion{}, workflows.InstantiationPlan{}, prev, nil
	}
	tpl, err := s.deps.Repo.GetTemplateVersionByID(ctx, cmd.TenantID, cmd.TemplateVerID)
	if err != nil {
		return contracts.TemplateVersion{}, workflows.InstantiationPlan{}, nil, mapPortErr(ctx, err)
	}
	existingNames, err := s.deps.Repo.ListExistingServiceNames(ctx, cmd.TenantID)
	if err != nil {
		return contracts.TemplateVersion{}, workflows.InstantiationPlan{}, nil, mapPortErr(ctx, err)
	}
	cmd.ExistingServices = existingNames
	plan, err := s.runInstantiationWorkflow(ctx, *tpl, cmd)
	if err != nil {
		return contracts.TemplateVersion{}, workflows.InstantiationPlan{}, nil, err
	}
	return *tpl, plan, nil, nil
}

func (s *ServiceTemplatesService) runInstantiationWorkflow(ctx context.Context, tpl contracts.TemplateVersion, cmd contracts.InstantiateCommand) (workflows.InstantiationPlan, error) {
	var plan workflows.InstantiationPlan
	err := instrument.WrapRole(ctx, instrument.RoleSpanSpec{Feature: "service-templates", Role: "workflow", Op: "prepare_instantiation", MinDepth: instrument.D1}, func(c context.Context) error {
		var wErr error
		plan, wErr = workflows.PrepareInstantiationPlan(tpl, cmd, s.pol(ctx), s.deps.Clock.NowUTC())
		return instrument.FromExternal(wErr)
	})
	return plan, err
}

func (s *ServiceTemplatesService) buildInitialScaffoldRecord(tpl contracts.TemplateVersion, cmd contracts.InstantiateCommand, plan workflows.InstantiationPlan) contracts.ScaffoldRequest {
	now := s.deps.Clock.NowUTC()
	return contracts.ScaffoldRequest{
		ID: s.deps.IDGen.NewUUID(), PublicID: s.deps.IDGen.NewPublicID("scaf"),
		TenantID: cmd.TenantID, IdempotencyKey: plan.IdempotencyKey,
		TemplateVersionID: tpl.ID, TemplateID: tpl.TemplateID, TemplateSemVer: tpl.SemVer,
		TemplateSHA: tpl.CommitSHA, ServiceName: cmd.ServiceName, Namespace: cmd.Namespace,
		OwnerGroup: cmd.OwnerGroup, RequestedBy: cmd.RequestedBy, CostCenter: cmd.CostCenter,
		Status: plan.NextStatus, Answers: cmd.Answers, Version: 1, CreatedAt: now, UpdatedAt: now,
	}
}

func (s *ServiceTemplatesService) renderAndVerifyScaffold(ctx context.Context, tpl contracts.TemplateVersion, cmd contracts.InstantiateCommand, plan workflows.InstantiationPlan, req *contracts.ScaffoldRequest) ([]contracts.RenderedFile, error) {
	rendered, err := s.deps.Renderer.Render(ctx, ports.RenderInput{
		TemplateID: tpl.TemplateID, TemplateFiles: tpl.TemplateFiles,
		Answers: cmd.Answers, PolicyConfig: s.pol(ctx),
	})
	if err != nil {
		return nil, s.abortAndReturn(ctx, req, mapPortErr(ctx, err))
	}
	if err := s.advanceScaffoldState(ctx, req, machines.EventScaffoldRender, req.Version); err != nil {
		return nil, err
	}
	filesWithLineage, err := appendLineageFile(rendered.Files, plan.LineageManifest)
	if err != nil {
		return nil, s.abortAndReturn(ctx, req, err)
	}
	if err := s.verifyScaffoldGates(ctx, tpl, cmd, filesWithLineage, req); err != nil {
		return nil, s.abortAndReturn(ctx, req, err)
	}
	return filesWithLineage, s.advanceScaffoldState(ctx, req, machines.EventScaffoldVerify, req.Version)
}

func (s *ServiceTemplatesService) verifyScaffoldGates(ctx context.Context, tpl contracts.TemplateVersion, cmd contracts.InstantiateCommand, files []contracts.RenderedFile, req *contracts.ScaffoldRequest) error {
	if err := pureSpan(ctx, "service-templates.workflow.verify_artifacts", func() error {
		return workflows.VerifyRenderedArtifacts(files, s.pol(ctx))
	}); err != nil {
		return err
	}
	polRes, err := s.deps.PolicyEvaluator.EvaluateRendered(ctx, ports.PolicyEvalInput{
		TenantID: cmd.TenantID, Namespace: cmd.Namespace, Service: cmd.ServiceName, Variant: tpl.Variant,
		PolicySHA: tpl.PolicySHA, ImageRef: cmd.ImageRef, Evidence: tpl.GoldenPathEvidence,
		CostCenter: cmd.CostCenter, OwnerGroup: cmd.OwnerGroup, RequestID: req.ID,
	})
	if err != nil {
		return mapPortErr(ctx, err)
	}
	if !polRes.Allowed {
		return instrument.FromExternal(contracts.NewDomainError(contracts.DomainErrRuleViolated, "ST-INST-POL", fmt.Sprintf("rendered output failed policy rules: %v", polRes.FailingRuleIDs)))
	}
	ciRes, ciErr := s.deps.CISandbox.VerifyBuildAndAttest(ctx, ports.CISandboxInput{TemplateID: tpl.TemplateID, SemVer: tpl.SemVer, CommitSHA: tpl.CommitSHA, Files: files})
	if ciErr != nil {
		return mapPortErr(ctx, ciErr)
	}
	if !ciRes.Passed {
		return instrument.FromExternal(contracts.NewDomainError(contracts.DomainErrRuleViolated, "ST-INST-CI", "rendered project failed sandbox CI verification"))
	}
	return nil
}

type materializeInput struct {
	Tpl   contracts.TemplateVersion
	Cmd   contracts.InstantiateCommand
	Plan  workflows.InstantiationPlan
	Files []contracts.RenderedFile
}

func (s *ServiceTemplatesService) materializeAndHandoff(ctx context.Context, in materializeInput, req *contracts.ScaffoldRequest) (*contracts.ScaffoldRequest, error) {
	repoRes, err := s.deps.SCM.CreateProtectedRepo(ctx, ports.CreateRepoInput{
		TenantID: in.Cmd.TenantID, OwnerGroup: in.Cmd.OwnerGroup, ServiceName: in.Cmd.ServiceName,
		BaseBranch: contracts.DefaultTemplateBaseBranch, BotSigningKeyID: in.Cmd.BotSigningKeyID, Files: in.Files,
	})
	if err != nil {
		return nil, mapPortErr(ctx, err)
	}
	req.RepoURL = repoRes.RepoURL
	req.InitialCommitSHA = repoRes.InitialCommitSHA
	if err := s.advanceScaffoldState(ctx, req, machines.EventScaffoldCreateRepo, req.Version); err != nil {
		return nil, err
	}
	return s.handoffToWorkloadAPI(ctx, in.Tpl, in.Cmd, in.Plan, req)
}

func (s *ServiceTemplatesService) handoffToWorkloadAPI(ctx context.Context, tpl contracts.TemplateVersion, cmd contracts.InstantiateCommand, plan workflows.InstantiationPlan, req *contracts.ScaffoldRequest) (*contracts.ScaffoldRequest, error) {
	wlRes, err := s.deps.WorkloadHandoff.SubmitWorkload(ctx, plan.WorkloadSpec)
	if err != nil {
		return nil, s.handleWorkloadRejectOrErr(ctx, req, err)
	}
	req.WorkloadRequestID = wlRes.WorkloadRequestID
	if err := s.advanceScaffoldState(ctx, req, machines.EventScaffoldSubmitWorkload, req.Version); err != nil {
		return nil, err
	}
	nextStatus, err := transitionScaffold(ctx, req.Status, machines.EventScaffoldMarkScaffolded)
	if err != nil {
		return nil, err
	}
	req.Status, req.Version, req.UpdatedAt = nextStatus, req.Version+1, s.deps.Clock.NowUTC()
	lineage := s.buildServiceLineage(ctx, tpl, cmd, plan, *req)
	evt, err := s.buildOutboxEvent(outboxInput{TenantID: req.TenantID, AggType: "template_instantiations", AggID: req.ID, AggVer: req.Version, EventType: "service-templates.scaffold.completed.v1", Subject: req.ServiceName})
	if err != nil {
		return nil, err
	}
	if err := s.deps.Repo.CompleteScaffoldWithLineageAndOutbox(ctx, *req, lineage, evt); err != nil {
		return nil, mapPortErr(ctx, err)
	}
	return req, nil
}

func (s *ServiceTemplatesService) handleWorkloadRejectOrErr(ctx context.Context, req *contracts.ScaffoldRequest, err error) error {
	var portErr *kernel.PortError
	if stderrors.As(err, &portErr) && portErr.Kind == kernel.PortErrorRejected {
		req.FailureReason = portErr.Message
		if advErr := s.advanceScaffoldState(ctx, req, machines.EventScaffoldWorkloadReject, req.Version); advErr != nil {
			instrument.Log(ctx, observability.LogLevelError, "failed to record PENDING_ARCHIVE after workload rejection", observability.String("scaffold_id", req.ID))
			return advErr
		}
		instrument.Log(ctx, observability.LogLevelWarn, "workload handoff rejected; repository marked PENDING_ARCHIVE", observability.String("service_name", req.ServiceName))
	}
	return mapPortErr(ctx, err)
}

func (s *ServiceTemplatesService) buildServiceLineage(ctx context.Context, tpl contracts.TemplateVersion, cmd contracts.InstantiateCommand, plan workflows.InstantiationPlan, req contracts.ScaffoldRequest) contracts.ServiceLineage {
	now := s.deps.Clock.NowUTC()
	return contracts.ServiceLineage{
		ID: s.deps.IDGen.NewUUID(), PublicID: s.deps.IDGen.NewPublicID("lin"),
		TenantID: cmd.TenantID, ServiceName: cmd.ServiceName, Namespace: cmd.Namespace,
		OwnerGroup: cmd.OwnerGroup, TemplateID: tpl.TemplateID, TemplateVersionID: tpl.ID,
		TemplateVersion: tpl.SemVer, TemplateCommitSHA: tpl.CommitSHA,
		GeneratorVersion: s.pol(ctx).DefaultGeneratorVersion, ParametersDigest: plan.ParametersDigest,
		RepoURL: req.RepoURL, BaseBranch: contracts.DefaultTemplateBaseBranch,
		Answers: cmd.Answers, ScaffoldedAt: now, Version: 1, CreatedAt: now, UpdatedAt: now,
	}
}

func (s *ServiceTemplatesService) advanceScaffoldState(ctx context.Context, req *contracts.ScaffoldRequest, ev machines.ScaffoldEvent, expectedVer int64) error {
	next, err := transitionScaffold(ctx, req.Status, ev)
	if err != nil {
		return err
	}
	req.Status = next
	req.Version = expectedVer + 1
	req.UpdatedAt = s.deps.Clock.NowUTC()
	return mapPortErr(ctx, s.deps.Repo.UpdateScaffoldProgress(ctx, *req, expectedVer))
}

func (s *ServiceTemplatesService) abortAndReturn(ctx context.Context, req *contracts.ScaffoldRequest, cause error) error {
	req.FailureReason = cause.Error()
	if advErr := s.advanceScaffoldState(ctx, req, machines.EventScaffoldAbort, req.Version); advErr != nil {
		instrument.Log(ctx, observability.LogLevelError, "failed to persist scaffold ABORTED transition", observability.String("scaffold_id", req.ID))
	}
	instrument.AddEvent(ctx, "scaffold.aborted", attribute.String("reason", cause.Error()))
	instrument.Log(ctx, observability.LogLevelWarn, "scaffold request aborted before repo materialization", observability.String("service_name", req.ServiceName))
	return cause
}

func (s *ServiceTemplatesService) ObserveWorkloadHandoff(ctx context.Context, in ObserveWorkloadInput) (*contracts.ScaffoldRequest, error) {
	return instrument.SpanResultWithDepth(ctx, "service_templates.service.observe_workload", instrument.D1, func(c context.Context) (*contracts.ScaffoldRequest, error) {
		req, err := s.deps.Repo.GetScaffoldRequestByID(c, in.TenantID, in.ScaffoldID)
		if err != nil {
			return nil, mapPortErr(c, err)
		}
		if vErr := checkExpectedVersion(c, in.ExpectedVersion, req.Version); vErr != nil {
			return nil, vErr
		}
		ev := machines.EventScaffoldWorkloadReject
		if in.Ready {
			ev = machines.EventScaffoldObserveReady
		} else {
			req.FailureReason = in.Reason
		}
		if err := s.advanceScaffoldState(c, req, ev, in.ExpectedVersion); err != nil {
			return nil, err
		}
		return req, nil
	}, attribute.String("tenant.id", in.TenantID), attribute.String("scaffold.id", in.ScaffoldID))
}

func (s *ServiceTemplatesService) GetScaffoldRequest(ctx context.Context, tenantID string, id string) (*contracts.ScaffoldRequest, error) {
	return instrument.SpanResultWithDepth(ctx, "service_templates.service.get_scaffold", instrument.D2, func(c context.Context) (*contracts.ScaffoldRequest, error) {
		req, err := s.deps.Repo.GetScaffoldRequestByID(c, tenantID, id)
		if err != nil {
			return nil, mapPortErr(c, err)
		}
		return req, nil
	}, attribute.String("tenant.id", tenantID), attribute.String("scaffold.id", id))
}

func (s *ServiceTemplatesService) GetLineageByService(ctx context.Context, tenantID string, serviceName string) (*contracts.ServiceLineage, error) {
	return instrument.SpanResultWithDepth(ctx, "service_templates.service.get_lineage", instrument.D2, func(c context.Context) (*contracts.ServiceLineage, error) {
		lin, err := s.deps.Repo.GetLineageByService(c, tenantID, serviceName)
		if err != nil {
			return nil, mapPortErr(c, err)
		}
		return lin, nil
	}, attribute.String("tenant.id", tenantID), attribute.String("service.name", serviceName))
}

func (s *ServiceTemplatesService) ListLineage(ctx context.Context, filter contracts.LineageFilter) ([]contracts.ServiceLineage, error) {
	return instrument.SpanResultWithDepth(ctx, "service_templates.service.list_lineage", instrument.D2, func(c context.Context) ([]contracts.ServiceLineage, error) {
		items, err := s.deps.Repo.ListLineageByTemplate(c, filter)
		if err != nil {
			return nil, mapPortErr(c, err)
		}
		return items, nil
	}, attribute.String("tenant.id", filter.TenantID))
}

func (s *ServiceTemplatesService) TriggerFleetUpgrade(ctx context.Context, cmd contracts.UpgradeBatchCommand) ([]contracts.UpgradePR, error) {
	return instrument.SpanResultWithDepth(ctx, "service_templates.service.trigger_upgrade", instrument.D1, func(c context.Context) ([]contracts.UpgradePR, error) {
		c, pErr := s.withPolicy(c, cmd.TenantID)
		if pErr != nil {
			return nil, pErr
		}
		targetTpl, err := s.deps.Repo.GetTemplateVersionByID(c, cmd.TenantID, cmd.TargetTemplateID)
		if err != nil {
			return nil, mapPortErr(c, err)
		}
		lineages, err := s.deps.Repo.ListLineageByTemplate(c, contracts.LineageFilter{TenantID: cmd.TenantID, TemplateID: targetTpl.TemplateID, Limit: s.deps.MaxPageLimit})
		if err != nil {
			return nil, mapPortErr(c, err)
		}
		return s.processFleetUpgrades(c, *targetTpl, lineages, cmd)
	}, attribute.String("tenant.id", cmd.TenantID), attribute.String("template.target_id", cmd.TargetTemplateID))
}

func (s *ServiceTemplatesService) processFleetUpgrades(ctx context.Context, targetTpl contracts.TemplateVersion, lineages []contracts.ServiceLineage, cmd contracts.UpgradeBatchCommand) ([]contracts.UpgradePR, error) {
	results := make([]contracts.UpgradePR, 0, len(lineages))
	for _, lin := range lineages {
		var eligible bool
		instrument.Step(ctx, "service-templates.rules.upgrade_eligibility", func(context.Context) string {
			eligible = rules.ShouldUpgradeLineage(lin, targetTpl)
			return ""
		})
		if !eligible {
			continue
		}
		pr, err := s.upgradeSingleService(ctx, targetTpl, lin, cmd)
		if err != nil {
			return nil, err
		}
		results = append(results, pr)
	}
	return results, nil
}

func (s *ServiceTemplatesService) upgradeSingleService(ctx context.Context, targetTpl contracts.TemplateVersion, lin contracts.ServiceLineage, cmd contracts.UpgradeBatchCommand) (contracts.UpgradePR, error) {
	var plan workflows.UpgradePRPlan
	err := pureSpan(ctx, "service-templates.workflow.prepare_upgrade", func() (pErr error) {
		plan, pErr = workflows.PrepareUpgradePlan(targetTpl, lin, cmd, s.pol(ctx), s.deps.Clock.NowUTC())
		return pErr
	})
	if err != nil {
		return contracts.UpgradePR{}, err
	}
	mergeRes, err := s.renderAndMergeService(ctx, targetTpl, lin)
	if err != nil {
		return contracts.UpgradePR{}, err
	}
	prRes, err := s.deps.SCM.OpenUpgradePR(ctx, ports.OpenUpgradePRInput{
		TenantID: lin.TenantID, RepoURL: lin.RepoURL, ServiceName: lin.ServiceName,
		BranchName: plan.BranchName, Title: "chore(platform): upgrade template to " + targetTpl.SemVer,
		MergedFiles: mergeRes.MergedFiles, HasConflicts: mergeRes.HasConflicts,
	})
	if err != nil {
		return contracts.UpgradePR{}, mapPortErr(ctx, err)
	}
	return s.persistUpgradePR(ctx, upgradePersistInput{Lin: lin, Plan: plan, Cmd: cmd, MergeRes: mergeRes, PRRes: prRes})
}

func (s *ServiceTemplatesService) renderAndMergeService(ctx context.Context, targetTpl contracts.TemplateVersion, lin contracts.ServiceLineage) (ports.Merge3Result, error) {
	ancFiles, err := s.deps.SCM.FetchRepoFiles(ctx, ports.FetchRepoTreeInput{TenantID: lin.TenantID, RepoURL: lin.RepoURL, Branch: lin.BaseBranch})
	if err != nil {
		return ports.Merge3Result{}, mapPortErr(ctx, err)
	}
	ourFiles, err := s.deps.SCM.FetchRepoFiles(ctx, ports.FetchRepoTreeInput{TenantID: lin.TenantID, RepoURL: lin.RepoURL, Branch: "main"})
	if err != nil {
		return ports.Merge3Result{}, mapPortErr(ctx, err)
	}
	theirOut, err := s.deps.Renderer.Render(ctx, ports.RenderInput{
		TemplateID: targetTpl.TemplateID, TemplateFiles: targetTpl.TemplateFiles,
		Answers: lin.Answers, PolicyConfig: s.pol(ctx),
	})
	if err != nil {
		return ports.Merge3Result{}, mapPortErr(ctx, err)
	}
	res, err := s.deps.MergeEngine.ThreeWayMerge(ctx, ports.Merge3Input{Ancestor: ancFiles, Ours: ourFiles, Theirs: theirOut.Files})
	return res, mapPortErr(ctx, err)
}

type upgradePersistInput struct {
	Lin      contracts.ServiceLineage
	Plan     workflows.UpgradePRPlan
	Cmd      contracts.UpgradeBatchCommand
	MergeRes ports.Merge3Result
	PRRes    ports.OpenUpgradePRResult
}

func (s *ServiceTemplatesService) persistUpgradePR(ctx context.Context, in upgradePersistInput) (contracts.UpgradePR, error) {
	now := s.deps.Clock.NowUTC()
	pr := contracts.UpgradePR{
		ID: s.deps.IDGen.NewUUID(), PublicID: s.deps.IDGen.NewPublicID("upg"),
		TenantID: in.Lin.TenantID, LineageID: in.Lin.ID, ServiceName: in.Lin.ServiceName,
		FromVersion: in.Plan.FromVersion, ToVersion: in.Plan.ToVersion, Class: in.Cmd.Class,
		SLADeadline: in.Plan.SLADeadline, PRURL: in.PRRes.PRURL, BranchName: in.Plan.BranchName,
		Status: in.Plan.InitialStatus, Version: 1, CreatedAt: now, UpdatedAt: now,
	}
	var updatedPR contracts.UpgradePR
	var nextStreak int
	var offPath bool
	err := pureSpan(ctx, "service-templates.workflow.apply_merge_outcome", func() (mErr error) {
		updatedPR, nextStreak, offPath, mErr = workflows.ApplyMergeOutcome(pr, in.MergeRes.HasConflicts, in.MergeRes.ConflictFiles, in.Lin.ConflictStreak, s.pol(ctx))
		return mErr
	})
	if err != nil {
		return contracts.UpgradePR{}, err
	}
	in.Lin.ConflictStreak, in.Lin.OffPath, in.Lin.UpdatedAt = nextStreak, offPath, now
	evt, err := s.buildOutboxEvent(outboxInput{TenantID: in.Lin.TenantID, AggType: "template_upgrade_prs", AggID: updatedPR.ID, AggVer: updatedPR.Version, EventType: "service-templates.upgrade.opened.v1", Subject: updatedPR.ServiceName})
	if err != nil {
		return contracts.UpgradePR{}, err
	}
	return updatedPR, mapPortErr(ctx, s.deps.Repo.SaveUpgradePRWithOutbox(ctx, updatedPR, in.Lin, evt))
}

func (s *ServiceTemplatesService) GetUpgradePR(ctx context.Context, tenantID string, id string) (*contracts.UpgradePR, error) {
	return instrument.SpanResultWithDepth(ctx, "service_templates.service.get_upgrade_pr", instrument.D2, func(c context.Context) (*contracts.UpgradePR, error) {
		pr, err := s.deps.Repo.GetUpgradePRByID(c, tenantID, id)
		if err != nil {
			return nil, mapPortErr(c, err)
		}
		return pr, nil
	}, attribute.String("tenant.id", tenantID), attribute.String("upgrade.id", id))
}

func (s *ServiceTemplatesService) ResolveUpgradePR(ctx context.Context, in ResolveUpgradeInput) (*contracts.UpgradePR, error) {
	return instrument.SpanResultWithDepth(ctx, "service_templates.service.resolve_upgrade", instrument.D1, func(c context.Context) (*contracts.UpgradePR, error) {
		pr, err := s.deps.Repo.GetUpgradePRByID(c, in.TenantID, in.UpgradeID)
		if err != nil {
			return nil, mapPortErr(c, err)
		}
		if vErr := checkExpectedVersion(c, in.ExpectedVersion, pr.Version); vErr != nil {
			return nil, vErr
		}
		next, err := transitionUpgrade(c, pr.Status, in.Event)
		if err != nil {
			return nil, err
		}
		pr.CIPassed, pr.PolicyPassed, pr.Status, pr.Version, pr.UpdatedAt = in.CIPassed, in.PolicyPassed, next, in.ExpectedVersion+1, s.deps.Clock.NowUTC()
		evt, err := s.buildOutboxEvent(outboxInput{TenantID: in.TenantID, AggType: "template_upgrade_prs", AggID: pr.ID, AggVer: pr.Version, EventType: "service-templates.upgrade.updated.v1", Subject: string(next)})
		if err != nil {
			return nil, err
		}
		if err := s.deps.Repo.UpdateUpgradePRWithOutbox(c, *pr, in.ExpectedVersion, evt); err != nil {
			return nil, mapPortErr(c, err)
		}
		return pr, nil
	}, attribute.String("tenant.id", in.TenantID), attribute.String("upgrade.id", in.UpgradeID))
}

type outboxInput struct {
	TenantID  string
	AggType   string
	AggID     string
	AggVer    int64
	EventType string
	Subject   string
}

func (s *ServiceTemplatesService) buildOutboxEvent(in outboxInput) (contracts.OutboxEvent, error) {
	payload, err := contracts.MarshalSubjectOutboxPayload(in.Subject)
	if err != nil {
		return contracts.OutboxEvent{}, instrument.NewError("OutboxMarshalError", "failed to marshal outbox payload", err)
	}
	return contracts.OutboxEvent{
		ID: s.deps.IDGen.NewUUID(), TenantID: in.TenantID, AggregateType: in.AggType,
		AggregateID: in.AggID, AggregateVersion: in.AggVer, EventType: in.EventType,
		SchemaVersion: "v1", PayloadJSON: payload, OccurredAt: s.deps.Clock.NowUTC(),
	}, nil
}

func appendLineageFile(files []contracts.RenderedFile, manifest contracts.LineageManifest) ([]contracts.RenderedFile, error) {
	out, err := contracts.AppendLineageManifestFile(files, manifest)
	if err != nil {
		return nil, instrument.FromExternal(err)
	}
	return out, nil
}

type originMarker interface{ OriginSpanID() string }

type originKept struct {
	error
	originMarker
}

func (o originKept) Unwrap() error { return o.error }

func keepOrigin(from error, mapped error) error {
	var marked originMarker
	if !stderrors.As(from, &marked) {
		return mapped
	}
	return originKept{error: mapped, originMarker: marked}
}

func pureSpan(ctx context.Context, name string, fn func() error) error {
	return instrument.HelperSpan(ctx, name, func(context.Context) error { return instrument.FromExternal(fn()) })
}

func transitionUpgrade(ctx context.Context, cur contracts.UpgradePRStatus, event string) (contracts.UpgradePRStatus, error) {
	var next contracts.UpgradePRStatus
	err := instrument.HelperSpan(ctx, "service-templates.machine.upgrade_state", func(c context.Context) error {
		var tErr error
		next, tErr = machines.TransitionUpgradeState(cur, machines.UpgradeEvent(event))
		if tErr == nil {
			addTransitionEvent(c, string(cur), string(next), event)
		}
		return instrument.FromExternal(tErr)
	})
	return next, err
}

func addTransitionEvent(ctx context.Context, from string, to string, event string) {
	instrument.AddEvent(ctx, "state.transition", attribute.String("from", from), attribute.String("to", to), attribute.String("event", event))
}

func checkExpectedVersion(ctx context.Context, expected int64, current int64) error {
	return pureSpan(ctx, "service-templates.rules.expected_version", func() error {
		return rules.ValidateExpectedVersion(expected, current)
	})
}

func transitionScaffold(ctx context.Context, cur contracts.ScaffoldRequestStatus, ev machines.ScaffoldEvent) (contracts.ScaffoldRequestStatus, error) {
	var next contracts.ScaffoldRequestStatus
	err := instrument.HelperSpan(ctx, "service-templates.machine.scaffold_state", func(c context.Context) error {
		var tErr error
		next, tErr = machines.TransitionScaffoldState(cur, ev)
		if tErr == nil {
			addTransitionEvent(c, string(cur), string(next), string(ev))
		}
		return instrument.FromExternal(tErr)
	})
	return next, err
}

func mapPortErr(ctx context.Context, err error) error {
	if err == nil {
		return nil
	}
	var domErr *contracts.DomainError
	if stderrors.As(err, &domErr) {
		var marked originMarker
		if stderrors.As(err, &marked) {
			return err
		}
		return instrument.FromExternal(err)
	}
	var portErr *kernel.PortError
	if stderrors.As(err, &portErr) {
		instrument.Log(ctx, observability.LogLevelWarn, "downstream port returned error", observability.String("port_kind", string(portErr.Kind)))
		return keepOrigin(err, instrument.FromExternal(mapPortKindToDomain(portErr)))
	}
	instrument.Log(ctx, observability.LogLevelError, "unexpected error at service boundary")
	return keepOrigin(err, instrument.FromExternal(contracts.NewDomainError(contracts.DomainErrInternal, "ST-PORT-00", err.Error())))
}

func mapPortKindToDomain(portErr *kernel.PortError) error {
	switch portErr.Kind {
	case kernel.PortErrorNotFound:
		return contracts.NewDomainError(contracts.DomainErrNotFound, "ST-PORT-404", portErr.Message)
	case kernel.PortErrorConflict:
		return contracts.NewDomainError(contracts.DomainErrConflict, "ST-PORT-409", portErr.Message)
	case kernel.PortErrorRejected:
		return contracts.NewDomainError(contracts.DomainErrRuleViolated, "ST-PORT-422", portErr.Message)
	case kernel.PortErrorUnavailable:
		return contracts.NewDomainError(contracts.DomainErrDependencyUnavailable, "ST-PORT-503", portErr.Message)
	default:
		return contracts.NewDomainError(contracts.DomainErrInternal, "ST-PORT-500", portErr.Message)
	}
}

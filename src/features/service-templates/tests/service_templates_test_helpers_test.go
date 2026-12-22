/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SERVICE TEMPLATES TEST FIXTURES & STUBS

 1. Role:
    - Provides test-only in-memory TemplateRepositoryPort, stub SCM/CI/Workload/Clock/IDGen ports,
    and compliant Golden Path template fixtures.
 2. Invariants:
    - Lives strictly under tests/ and is never compiled into production binaries.
    - Zero comments below package declaration; <= 30 lines and <= 5 params per function.
*/
package tests

import (
	"context"
	"fmt"
	"sync"
	"time"

	"internal-developer-platform/src/features/service-templates/internal/contracts"
	"internal-developer-platform/src/features/service-templates/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/service-templates/internal/infrastructure/ports"
	"internal-developer-platform/src/features/service-templates/internal/service"
	"internal-developer-platform/src/shared/kernel"
)

type memRepo struct {
	mu           sync.Mutex
	tenants      map[string]string
	templates    map[string]contracts.TemplateVersion
	scaffolds    map[string]contracts.ScaffoldRequest
	lineages     map[string]contracts.ServiceLineage
	upgrades     map[string]contracts.UpgradePR
	outboxEvents []contracts.OutboxEvent
}

func newMemRepo() *memRepo {
	return &memRepo{
		tenants:   map[string]string{"tenant-alpha": "ACTIVE"},
		templates: make(map[string]contracts.TemplateVersion),
		scaffolds: make(map[string]contracts.ScaffoldRequest),
		lineages:  make(map[string]contracts.ServiceLineage),
		upgrades:  make(map[string]contracts.UpgradePR),
	}
}

func (r *memRepo) UpsertTenantRef(_ context.Context, tenantID string, status string, _ time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.tenants[tenantID] = status
	return nil
}

func (r *memRepo) SaveTemplateVersionWithOutbox(_ context.Context, tpl contracts.TemplateVersion, evt contracts.OutboxEvent) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, existing := range r.templates {
		if existing.TenantID == tpl.TenantID && existing.TemplateID == tpl.TemplateID && existing.SemVer == tpl.SemVer {
			return &kernel.PortError{Kind: kernel.PortErrorConflict, Message: "duplicate template version"}
		}
	}
	r.templates[tpl.TenantID+"|"+tpl.ID] = tpl
	r.outboxEvents = append(r.outboxEvents, evt)
	return nil
}

func (r *memRepo) GetTemplateVersionByID(_ context.Context, tenantID string, id string) (*contracts.TemplateVersion, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	t, ok := r.templates[tenantID+"|"+id]
	if !ok {
		return nil, &kernel.PortError{Kind: kernel.PortErrorNotFound, Message: "template version not found"}
	}
	cp := t
	return &cp, nil
}

func (r *memRepo) ListTemplateVersions(_ context.Context, filter contracts.TemplateFilter) ([]contracts.TemplateVersion, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]contracts.TemplateVersion, 0)
	for _, t := range r.templates {
		if t.TenantID == filter.TenantID && (filter.Status == "" || t.Status == filter.Status) {
			out = append(out, t)
		}
	}
	return out, nil
}

func (r *memRepo) UpdateTemplateLifecycleWithOutbox(_ context.Context, tpl contracts.TemplateVersion, expectedVer int64, evt contracts.OutboxEvent) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	key := tpl.TenantID + "|" + tpl.ID
	cur, ok := r.templates[key]
	if !ok || cur.Version != expectedVer {
		return &kernel.PortError{Kind: kernel.PortErrorConflict, Message: "template version conflict"}
	}
	r.templates[key] = tpl
	r.outboxEvents = append(r.outboxEvents, evt)
	return nil
}

func (r *memRepo) CreateScaffoldRequest(_ context.Context, req contracts.ScaffoldRequest) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.scaffolds[req.TenantID+"|"+req.ID] = req
	return nil
}

func (r *memRepo) GetScaffoldRequestByID(_ context.Context, tenantID string, id string) (*contracts.ScaffoldRequest, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	s, ok := r.scaffolds[tenantID+"|"+id]
	if !ok {
		return nil, &kernel.PortError{Kind: kernel.PortErrorNotFound, Message: "scaffold request not found"}
	}
	cp := s
	return &cp, nil
}

func (r *memRepo) GetScaffoldRequestByIdempotency(_ context.Context, tenantID string, key string) (*contracts.ScaffoldRequest, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, s := range r.scaffolds {
		if s.TenantID == tenantID && s.IdempotencyKey == key {
			cp := s
			return &cp, nil
		}
	}
	return nil, nil
}

func (r *memRepo) ListExistingServiceNames(_ context.Context, tenantID string) ([]string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]string, 0)
	for _, s := range r.scaffolds {
		if s.TenantID == tenantID && s.Status != contracts.ScaffoldStatusAborted {
			out = append(out, s.ServiceName)
		}
	}
	return out, nil
}

func (r *memRepo) UpdateScaffoldProgress(_ context.Context, req contracts.ScaffoldRequest, expectedVer int64) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	key := req.TenantID + "|" + req.ID
	cur, ok := r.scaffolds[key]
	if !ok || cur.Version != expectedVer {
		return &kernel.PortError{Kind: kernel.PortErrorConflict, Message: "scaffold version conflict"}
	}
	r.scaffolds[key] = req
	return nil
}

func (r *memRepo) CompleteScaffoldWithLineageAndOutbox(_ context.Context, req contracts.ScaffoldRequest, lin contracts.ServiceLineage, evt contracts.OutboxEvent) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.scaffolds[req.TenantID+"|"+req.ID] = req
	r.lineages[lin.TenantID+"|"+lin.ServiceName] = lin
	r.outboxEvents = append(r.outboxEvents, evt)
	return nil
}

func (r *memRepo) GetLineageByService(_ context.Context, tenantID string, serviceName string) (*contracts.ServiceLineage, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	lin, ok := r.lineages[tenantID+"|"+serviceName]
	if !ok {
		return nil, &kernel.PortError{Kind: kernel.PortErrorNotFound, Message: "lineage not found"}
	}
	cp := lin
	return &cp, nil
}

func (r *memRepo) ListLineageByTemplate(_ context.Context, filter contracts.LineageFilter) ([]contracts.ServiceLineage, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]contracts.ServiceLineage, 0)
	for _, lin := range r.lineages {
		if lin.TenantID == filter.TenantID && (filter.TemplateID == "" || lin.TemplateID == filter.TemplateID) {
			out = append(out, lin)
		}
	}
	return out, nil
}

func (r *memRepo) SaveUpgradePRWithOutbox(_ context.Context, pr contracts.UpgradePR, lin contracts.ServiceLineage, evt contracts.OutboxEvent) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.upgrades[pr.TenantID+"|"+pr.ID] = pr
	r.lineages[lin.TenantID+"|"+lin.ServiceName] = lin
	r.outboxEvents = append(r.outboxEvents, evt)
	return nil
}

func (r *memRepo) GetUpgradePRByID(_ context.Context, tenantID string, id string) (*contracts.UpgradePR, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	pr, ok := r.upgrades[tenantID+"|"+id]
	if !ok {
		return nil, &kernel.PortError{Kind: kernel.PortErrorNotFound, Message: "upgrade pr not found"}
	}
	cp := pr
	return &cp, nil
}

func (r *memRepo) UpdateUpgradePRWithOutbox(_ context.Context, pr contracts.UpgradePR, expectedVer int64, evt contracts.OutboxEvent) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	key := pr.TenantID + "|" + pr.ID
	cur, ok := r.upgrades[key]
	if !ok || cur.Version != expectedVer {
		return &kernel.PortError{Kind: kernel.PortErrorConflict, Message: "upgrade pr version conflict"}
	}
	r.upgrades[key] = pr
	r.outboxEvents = append(r.outboxEvents, evt)
	return nil
}

type stubCIPort struct{ pass bool }

func (s *stubCIPort) VerifyBuildAndAttest(_ context.Context, _ ports.CISandboxInput) (ports.CISandboxResult, error) {
	return ports.CISandboxResult{Passed: s.pass, SBOMVerified: s.pass, Signed: s.pass, Attested: s.pass}, nil
}

type stubSCMPort struct {
	mu       sync.Mutex
	trees    map[string][]contracts.RenderedFile
	openedPR []ports.OpenUpgradePRInput
}

func newStubSCM() *stubSCMPort {
	return &stubSCMPort{trees: make(map[string][]contracts.RenderedFile)}
}

func (s *stubSCMPort) CreateProtectedRepo(_ context.Context, in ports.CreateRepoInput) (ports.CreateRepoResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	repoURL := "https://git.internal/" + in.TenantID + "/" + in.ServiceName + ".git"
	s.trees[repoURL+"|"+in.BaseBranch] = append([]contracts.RenderedFile(nil), in.Files...)
	s.trees[repoURL+"|main"] = append([]contracts.RenderedFile(nil), in.Files...)
	return ports.CreateRepoResult{RepoURL: repoURL, InitialCommitSHA: "sha-init-001", BaseBranch: in.BaseBranch}, nil
}

func (s *stubSCMPort) FetchRepoFiles(_ context.Context, in ports.FetchRepoTreeInput) ([]contracts.RenderedFile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]contracts.RenderedFile(nil), s.trees[in.RepoURL+"|"+in.Branch]...), nil
}

func (s *stubSCMPort) OpenUpgradePR(_ context.Context, in ports.OpenUpgradePRInput) (ports.OpenUpgradePRResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.openedPR = append(s.openedPR, in)
	return ports.OpenUpgradePRResult{PRURL: in.RepoURL + "/pull/" + in.BranchName, CommitSHA: "sha-upg-001"}, nil
}

type stubWorkloadPort struct {
	reject bool
	calls  int
}

func (s *stubWorkloadPort) SubmitWorkload(_ context.Context, spec contracts.WorkloadHandoffSpec) (ports.WorkloadHandoffResult, error) {
	s.calls++
	if s.reject {
		return ports.WorkloadHandoffResult{Accepted: false}, &kernel.PortError{Kind: kernel.PortErrorRejected, Message: "quota rejected"}
	}
	return ports.WorkloadHandoffResult{WorkloadRequestID: "wlreq-" + spec.ServiceID, Accepted: true}, nil
}

type fixedClock struct{ now time.Time }

func (c fixedClock) NowUTC() time.Time { return c.now }

type seqIDGen struct{ n int }

func (g *seqIDGen) NewUUID() string {
	g.n++
	return fmt.Sprintf("00000000-0000-4000-8000-%012d", g.n)
}

func (g *seqIDGen) NewPublicID(prefix string) string {
	g.n++
	return fmt.Sprintf("%s_%012d", prefix, g.n)
}

func testPolicyConfig() contracts.ServiceTemplatesPolicyConfig {
	return contracts.ServiceTemplatesPolicyConfig{
		RoutineUpgradeSLADays:       14,
		SecurityUpgradeSLADays:      3,
		MaxServiceNameLength:        63,
		MaxParametersCount:          32,
		MaxRenderedFiles:            64,
		MaxRenderedTotalBytes:       512 * 1024,
		MaxConflictStreakForOffPath: 2,
		DefaultGeneratorVersion:     "1.18.0",
		RequiredPolicySHA:           "policy-sha-v1",
		AllowedSigningKeyIDs:        []string{"key-platform-1"},
		AllowedUnsafeFeatures:       []string{"allowlisted-hook"},
		AllowedRuntimes:             []string{"go-1.26"},
		DefaultPageLimit:            50,
		MaxPageLimit:                100,
		DefaultTier:                 "TIER_2",
		DefaultReplicas:             2,
		DefaultCPURequest:           "100m",
		DefaultCPULimit:             "500m",
		DefaultMemoryRequest:        "128Mi",
		DefaultMemoryLimit:          "512Mi",
	}
}

func compliantEvidence() contracts.GoldenPathEvidence {
	return contracts.GoldenPathEvidence{
		RunAsNonRoot: true, AllowPrivEscalation: false, CapabilitiesDroppedAll: true,
		SeccompRuntimeDefault: true, ReadOnlyRootFS: true, ExplicitWritableMounts: []string{"/tmp"},
		BaseImagePinnedDigest: true, ImagePullPolicy: "IfNotPresent",
		CIPipelineStages: []string{"build", "test", "scan", "sbom", "sign", "attest"},
		HasCanaryRollout: true, HasAnalysisTemplate: true, HasResourceRequests: true,
		HasResourceLimits: true, HasGovernanceLabels: true, HasAutoscaler: true,
		StaticReplicasPresent: false, HasPDB: true, PDBUnhealthyPolicy: "AlwaysAllow",
		HasNetworkPolicyAllow: true, HasEnvoyOrWasmFilter: false, HasHealthProbes: true,
		SecretRefsOnly: true, SecretMechanism: contracts.SecretMechanismExternalSecret,
		HasSubPathSecretMount: false, HasTelemetryWired: true, HasSLOsAndAlerts: true,
		HasRunbookLink: true, HasOwnershipMetadata: true, HasBranchProtection: true,
		HasCodeownersLineage: true,
	}
}

func compliantTemplateInput() contracts.TemplateVersion {
	return contracts.TemplateVersion{
		TenantID: "tenant-alpha", TemplateID: "tpl-go-service", Name: "Go Standard Service",
		Runtime: "go-1.26", Variant: contracts.VariantStateless, SemVer: "v1.0.0",
		CommitSHA: "abcdef1234567890", TagSignature: "sig-ok", SignedByKeyID: "key-platform-1",
		ReviewedByPlatform: true, ReviewedBySecurity: true, OwnerGroup: "platform-team",
		AllowedGroups: []string{"payments-team", "platform-team"},
		RepoURL:       "https://git.internal/platform/tpl-go-service.git", OwnedPaths: []string{"deploy/", "cmd/"},
		TemplateFiles: []contracts.RenderedFile{
			{Path: "README.md", Content: "# {{.serviceName}}\nowner: {{.ownerGroup}}"},
			{Path: "deploy/app.yaml", Content: "apiVersion: apps/v1\nkind: Rollout\nmetadata:\n  name: {{.serviceName}}\n"},
		},
		ParameterSchema: []contracts.ParameterSpec{
			{Key: "serviceName", Type: contracts.ParamTypeString, Required: true, AllowlistRegex: `^[a-z0-9-]+$`, MaxLength: 63},
			{Key: "ownerGroup", Type: contracts.ParamTypeString, Required: true, AllowlistRegex: `^[a-z0-9-]+$`, MaxLength: 64},
		},
		Fixtures: []contracts.TemplateFixture{{
			Variant: contracts.VariantStateless,
			Answers: []contracts.TemplateAnswer{{Key: "serviceName", Value: "fixture-svc"}, {Key: "ownerGroup", Value: "platform-team"}},
		}},
		PolicySHA: "policy-sha-v1", SecretScanClean: true, SandboxBuildPassed: true,
		GoldenPathEvidence: compliantEvidence(),
	}
}

type testHarness struct {
	repo     *memRepo
	scm      *stubSCMPort
	workload *stubWorkloadPort
	svc      *service.ServiceTemplatesService
}

func newTestHarness(t interface{ Fatal(...any) }) *testHarness {
	repo := newMemRepo()
	scm := newStubSCM()
	wl := &stubWorkloadPort{}
	cel, err := adapters.NewCELAdmissionPolicyAdapter()
	if err != nil {
		t.Fatal(err)
	}
	svc, err := service.NewServiceTemplatesService(service.ServiceDeps{
		Repo: repo, Renderer: adapters.NewSandboxTemplateRendererAdapter(),
		PolicyEvaluator: cel, CISandbox: &stubCIPort{pass: true},
		SCM: scm, WorkloadHandoff: wl, MergeEngine: adapters.NewGitMerge3Adapter(),
		Clock: fixedClock{now: time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)},
		IDGen: &seqIDGen{}, PolicyConfig: testPolicyConfig(),
	})
	if err != nil {
		t.Fatal(err)
	}
	return &testHarness{repo: repo, scm: scm, workload: wl, svc: svc}
}

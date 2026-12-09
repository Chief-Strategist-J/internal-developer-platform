/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SCAFFOLDER & BLOCKER ISOLATION PORTS

 1. Role:
    - Isolates pending decisions (D-SCM, D-CI, D-TPL, D-LANG, D-SEC) and cross-system boundaries
      (CEL policy evaluation, Workload API handoff, 3-way merge, Clock, ID generation) behind typed interfaces.
 2. Invariants:
    - Strictly typed Go structs only; zero untyped maps or interface{}.
    - Zero comments below package declaration.
*/
package ports

import (
	"context"
	"time"

	"internal-developer-platform/src/features/service-templates/internal/contracts"
)

type RenderInput struct {
	TemplateID    string
	TemplateFiles []contracts.RenderedFile
	Answers       []contracts.TemplateAnswer
	PolicyConfig  contracts.ServiceTemplatesPolicyConfig
}

type RenderOutput struct {
	Files []contracts.RenderedFile
}

type TemplateRendererPort interface {
	Render(ctx context.Context, in RenderInput) (RenderOutput, error)
}

type PolicyEvalInput struct {
	TenantID   string
	Namespace  string
	Service    string
	Variant    contracts.TemplateVariant
	PolicySHA  string
	ImageRef   string
	Evidence   contracts.GoldenPathEvidence
	CostCenter string
	OwnerGroup string
	RequestID  string
}

type PolicyEvalResult struct {
	Allowed        bool
	FailingRuleIDs []string
	Summary        string
}

type PolicyEvaluatorPort interface {
	EvaluateRendered(ctx context.Context, in PolicyEvalInput) (PolicyEvalResult, error)
}

type CISandboxInput struct {
	TemplateID string
	SemVer     string
	CommitSHA  string
	Files      []contracts.RenderedFile
}

type CISandboxResult struct {
	Passed       bool
	ImageDigest  string
	SBOMVerified bool
	Signed       bool
	Attested     bool
}

type CISandboxPort interface {
	VerifyBuildAndAttest(ctx context.Context, in CISandboxInput) (CISandboxResult, error)
}

type CreateRepoInput struct {
	TenantID        string
	OwnerGroup      string
	ServiceName     string
	BaseBranch      string
	BotSigningKeyID string
	Files           []contracts.RenderedFile
}

type CreateRepoResult struct {
	RepoURL          string
	InitialCommitSHA string
	BaseBranch       string
}

type OpenUpgradePRInput struct {
	TenantID        string
	RepoURL         string
	ServiceName     string
	BranchName      string
	Title           string
	BotSigningKeyID string
	MergedFiles     []contracts.RenderedFile
	HasConflicts    bool
}

type OpenUpgradePRResult struct {
	PRURL     string
	CommitSHA string
}

type FetchRepoTreeInput struct {
	TenantID string
	RepoURL  string
	Branch   string
}

type SCMPort interface {
	CreateProtectedRepo(ctx context.Context, in CreateRepoInput) (CreateRepoResult, error)
	FetchRepoFiles(ctx context.Context, in FetchRepoTreeInput) ([]contracts.RenderedFile, error)
	OpenUpgradePR(ctx context.Context, in OpenUpgradePRInput) (OpenUpgradePRResult, error)
}

type WorkloadHandoffResult struct {
	WorkloadRequestID string
	Accepted          bool
}

type WorkloadHandoffPort interface {
	SubmitWorkload(ctx context.Context, spec contracts.WorkloadHandoffSpec) (WorkloadHandoffResult, error)
}

type Merge3Input struct {
	Ancestor []contracts.RenderedFile
	Ours     []contracts.RenderedFile
	Theirs   []contracts.RenderedFile
}

type Merge3Result struct {
	MergedFiles   []contracts.RenderedFile
	HasConflicts  bool
	ConflictFiles []string
}

type MergeEnginePort interface {
	ThreeWayMerge(ctx context.Context, in Merge3Input) (Merge3Result, error)
}

type ClockPort interface {
	NowUTC() time.Time
}

type IDGeneratorPort interface {
	NewUUID() string
	NewPublicID(prefix string) string
}

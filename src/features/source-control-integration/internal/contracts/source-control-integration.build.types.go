/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL BUILD SUPPORT TYPES (V.3 role 04, AP-84)

 1. Role:
    - Typed queries and commands for commit archive download, ci artifact read and the build workflow pull request proposal.
 2. Invariants:
    - Credentials never appear in these types; the proposal is the only customer repository write of the platform build and is pull request only.
    - Zero inline comments below this header.
*/
package contracts

const (
	OpDownloadSourceArchive = "download_source_archive"
	OpReadBuildArtifact     = "read_build_artifact"
	OpProposeBuildWorkflow  = "propose_build_workflow"
	BuildWorkflowCommitMsg  = "ci: add IDP build workflow"
)

type BuildArchiveQuery struct {
	TenantID     string
	RepositoryID string
	CommitSHA    string
	MaxBytes     int
}

type BuildArtifactQuery struct {
	TenantID     string
	RepositoryID string
	RunID        string
	ArtifactName string
	FileName     string
}

type BuildWorkflowProposalCommand struct {
	TenantID       string
	Actor          string
	RepositoryID   string
	BaseBranch     string
	IdempotencyKey string
}

type BuildWorkflowProposal struct {
	PullRequestURL string `json:"pullRequestUrl"`
	Branch         string `json:"branch"`
	Replayed       bool   `json:"replayed,omitempty"`
}

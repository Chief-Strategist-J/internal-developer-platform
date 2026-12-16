/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL BUILD SUPPORT PUBLIC SURFACE (V.3 role 13, X-05)

 1. Role:
    - Exports the SourceBuild capability the composition root bridges into deployment-orchestrator build ports.
 2. Invariants:
    - Kept in its own file so it does not couple to the SourceControl interface; the service type implements both.
    - Zero inline comments below this header.
*/
package sourcecontrolintegration

import (
	"context"

	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
	"internal-developer-platform/src/features/source-control-integration/internal/service"
)

var _ SourceBuild = (*service.SourceControlService)(nil)

type (
	BuildArchiveQuery            = contracts.BuildArchiveQuery
	BuildArtifactQuery           = contracts.BuildArtifactQuery
	BuildWorkflowProposalCommand = contracts.BuildWorkflowProposalCommand
	BuildWorkflowProposal        = contracts.BuildWorkflowProposal
)

type SourceBuild interface {
	DownloadSourceArchive(ctx context.Context, q BuildArchiveQuery) ([]byte, error)
	ReadBuildArtifact(ctx context.Context, q BuildArtifactQuery) (string, error)
	ProposeBuildWorkflow(ctx context.Context, cmd BuildWorkflowProposalCommand) (BuildWorkflowProposal, error)
	DispatchWorkflow(ctx context.Context, cmd DispatchWorkflowCommand) (ActionOutcome, error)
	ListWorkflowRuns(ctx context.Context, q WorkflowRunListQuery) ([]WorkflowRunDetail, error)
}

/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL BUILD WORKFLOW PROPOSAL HANDLER (V.3 role 02, AP-84)

 1. Role:
    - POST /api/v1/source-control/repositories/{id}/build-workflow/proposal opens a branch and pull request adding the IDP build workflow; never writes the default branch.
 2. Invariants:
    - Closed request schema, required Idempotency-Key, tenant taken from the principal, replays return the same pull request.
    - Zero inline comments below this header.
*/
package restv1

import (
	"context"
	"net/http"

	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
	"internal-developer-platform/src/infra/middleware"
)

type buildWorkflowProposer interface {
	ProposeBuildWorkflow(ctx context.Context, cmd contracts.BuildWorkflowProposalCommand) (contracts.BuildWorkflowProposal, error)
}

type buildWorkflowProposalBody struct {
	BaseBranch string `json:"baseBranch"`
}

func (h *SourceControlHandler) HandleProposeBuildWorkflow(w http.ResponseWriter, r *http.Request) {
	traced(w, r, "propose_build_workflow", func(req *http.Request) error {
		sub, err := subjectFrom(req)
		if err != nil {
			return err
		}
		proposer, ok := h.svc.(buildWorkflowProposer)
		if !ok {
			return contracts.ErrUnsupportedProvider
		}
		var body buildWorkflowProposalBody
		if st, code, dErr := middleware.DecodeStrictJSON(req, &body); dErr != nil {
			return decodeValidationErr(st, code, dErr)
		}
		res, err := proposer.ProposeBuildWorkflow(req.Context(), contracts.BuildWorkflowProposalCommand{
			TenantID: sub.TenantID, Actor: sub.ID, RepositoryID: req.PathValue("id"), BaseBranch: body.BaseBranch, IdempotencyKey: idempKeyFrom(req),
		})
		if err != nil {
			return err
		}
		status := http.StatusCreated
		if res.Replayed {
			status = http.StatusOK
		}
		middleware.WriteVersionedSuccessEnvelope(w, req, status, res, 0)
		return nil
	})
}

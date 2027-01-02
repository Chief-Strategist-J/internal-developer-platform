/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL LOCAL GIT & DLQ REST HANDLERS (5.G, DLQ, AP-10, AP-50)

 1. Role:
    - REST v1 handlers for the 10 local Git endpoints (7 POST enqueue, status, jobs list, job detail+logs) and 2 webhook DLQ endpoints (list, replay).
 2. Invariants:
    - Mutating POSTs use DecodeStrictJSON, ActionExecute/ActionWrite RBAC, IdempotencyMiddleware, SetOperationID, and return 202 Accepted. Zero inline comments below this header.
*/
package restv1

import (
	"errors"
	"net/http"

	"github.com/google/uuid"

	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/types"
)

const (
	listLocalJobsFilter  = "sci-local-jobs"
	listWebhookDLQFilter = "sci-webhook-dlq"
)

type localGitActionBody struct {
	Branch       string                        `json:"branch"`
	BaseBranch   string                        `json:"baseBranch"`
	HeadBranch   string                        `json:"headBranch"`
	CreateBranch bool                          `json:"createBranch"`
	Files        []contracts.LocalGitFileWrite `json:"files"`
	Message      string                        `json:"message"`
}

func (h *SourceControlHandler) handleLocalGitPost(w http.ResponseWriter, r *http.Request, op string) {
	traced(w, r, "local_git_"+op, func(req *http.Request) error {
		sub, err := subjectFrom(req)
		if err != nil {
			return err
		}
		var body localGitActionBody
		if err := decodeOptionalLocalBody(req, &body); err != nil {
			return err
		}
		res, err := h.svc.EnqueueLocalGit(req.Context(), contracts.LocalGitCommand{
			TenantID: sub.TenantID, Actor: sub.ID, RepositoryID: req.PathValue("id"), Operation: op,
			Branch: body.Branch, BaseBranch: body.BaseBranch, HeadBranch: body.HeadBranch,
			CreateBranch: body.CreateBranch, Files: body.Files, Message: body.Message, IdempotencyKey: idempKeyFrom(req),
		})
		if err != nil {
			return err
		}
		middleware.SetOperationID(req.Context(), res.OperationID)
		middleware.WriteVersionedSuccessEnvelope(w, req, http.StatusAccepted, res, res.Version)
		return nil
	})
}

func decodeOptionalLocalBody(req *http.Request, body *localGitActionBody) error {
	if req.ContentLength == 0 {
		return nil
	}
	if st, code, dErr := middleware.DecodeStrictJSON(req, body); dErr != nil {
		return decodeValidationErr(st, code, dErr)
	}
	return nil
}

func (h *SourceControlHandler) HandleLocalClone(w http.ResponseWriter, r *http.Request) {
	h.handleLocalGitPost(w, r, contracts.LocalOpClone)
}

func (h *SourceControlHandler) HandleLocalFetch(w http.ResponseWriter, r *http.Request) {
	h.handleLocalGitPost(w, r, contracts.LocalOpFetch)
}

func (h *SourceControlHandler) HandleLocalCheckout(w http.ResponseWriter, r *http.Request) {
	h.handleLocalGitPost(w, r, contracts.LocalOpCheckout)
}

func (h *SourceControlHandler) HandleLocalPull(w http.ResponseWriter, r *http.Request) {
	h.handleLocalGitPost(w, r, contracts.LocalOpPull)
}

func (h *SourceControlHandler) HandleLocalCommit(w http.ResponseWriter, r *http.Request) {
	h.handleLocalGitPost(w, r, contracts.LocalOpCommit)
}

func (h *SourceControlHandler) HandleLocalPush(w http.ResponseWriter, r *http.Request) {
	h.handleLocalGitPost(w, r, contracts.LocalOpPush)
}

func (h *SourceControlHandler) HandleLocalCompare(w http.ResponseWriter, r *http.Request) {
	h.handleLocalGitPost(w, r, contracts.LocalOpCompare)
}

func (h *SourceControlHandler) HandleLocalStatus(w http.ResponseWriter, r *http.Request) {
	traced(w, r, "local_git_status", func(req *http.Request) error {
		sub, err := subjectFrom(req)
		if err != nil {
			return err
		}
		if err := validateQueryParams(req); err != nil {
			return err
		}
		res, err := h.svc.LocalGitStatus(req.Context(), contracts.LocalGitStatusQuery{
			TenantID: sub.TenantID, Actor: sub.ID, RepositoryID: req.PathValue("id"),
		})
		if errors.Is(err, contracts.ErrWorkspaceMissing) {
			middleware.WriteVersionedSuccessEnvelope(w, req, http.StatusOK, (*contracts.LocalGitStatus)(nil), 0)
			return nil
		}
		if err != nil {
			return err
		}
		middleware.WriteVersionedSuccessEnvelope(w, req, http.StatusOK, res, 0)
		return nil
	})
}

func (h *SourceControlHandler) HandleLocalJobs(w http.ResponseWriter, r *http.Request) {
	traced(w, r, "local_git_list_jobs", func(req *http.Request) error {
		sub, err := subjectFrom(req)
		if err != nil {
			return err
		}
		if err := validateQueryParams(req, "limit", "cursor", "status"); err != nil {
			return err
		}
		statusFilter := req.URL.Query().Get("status")
		pageReq, err := h.parsePage(req, middleware.BuildFilterHash(listLocalJobsFilter, "repo="+req.PathValue("id"), "status="+statusFilter))
		if err != nil {
			return err
		}
		limit := pageReq.Limit
		items, err := h.svc.ListLocalGitJobs(req.Context(), contracts.ListQuery{
			TenantID: sub.TenantID, AfterID: pageReq.LastID, Limit: limit + 1, RepositoryID: req.PathValue("id"), StateFilter: statusFilter,
		})
		if err != nil {
			return err
		}
		page, trimmed := paginateLocalJobs(items, pageReq, limit)
		middleware.WriteVersionedSuccessEnvelope(w, middleware.WithPageMeta(req, page), http.StatusOK, trimmed, 0)
		return nil
	})
}

func paginateLocalJobs(items []contracts.LocalGitJobView, pageReq middleware.PageRequest, limit int) (*types.PageMeta, []contracts.LocalGitJobView) {
	page := &types.PageMeta{HasMore: len(items) > limit}
	if page.HasMore {
		items = items[:limit]
		page.NextCursor = middleware.EncodeCursor(pageReq.Tenant, pageReq.FilterHash, pageReq.SortKey, items[len(items)-1].JobID)
	}
	return page, items
}

func (h *SourceControlHandler) HandleLocalJobDetail(w http.ResponseWriter, r *http.Request) {
	traced(w, r, "local_git_get_job", func(req *http.Request) error {
		sub, err := subjectFrom(req)
		if err != nil {
			return err
		}
		if err := validateQueryParams(req); err != nil {
			return err
		}
		res, err := h.svc.GetLocalGitJob(req.Context(), contracts.LocalGitJobQuery{
			TenantID: sub.TenantID, JobID: req.PathValue("jobId"),
		})
		if err != nil {
			return err
		}
		middleware.WriteVersionedSuccessEnvelope(w, req, http.StatusOK, res, res.Job.Version)
		return nil
	})
}

func (h *SourceControlHandler) HandleListWebhookDLQ(w http.ResponseWriter, r *http.Request) {
	traced(w, r, "list_webhook_dlq", func(req *http.Request) error {
		sub, err := subjectFrom(req)
		if err != nil {
			return err
		}
		if err := validateQueryParams(req, "limit", "cursor"); err != nil {
			return err
		}
		pageReq, err := h.parsePage(req, middleware.BuildFilterHash(listWebhookDLQFilter))
		if err != nil {
			return err
		}
		limit := pageReq.Limit
		items, err := h.svc.ListDeadLetters(req.Context(), contracts.ListQuery{
			TenantID: sub.TenantID, AfterID: pageReq.LastID, Limit: limit + 1,
		})
		if err != nil {
			return err
		}
		page, trimmed := paginateDLQ(items, pageReq, limit)
		middleware.WriteVersionedSuccessEnvelope(w, middleware.WithPageMeta(req, page), http.StatusOK, trimmed, 0)
		return nil
	})
}

func paginateDLQ(items []contracts.DeadLetterItem, pageReq middleware.PageRequest, limit int) (*types.PageMeta, []contracts.DeadLetterItem) {
	page := &types.PageMeta{HasMore: len(items) > limit}
	if page.HasMore {
		items = items[:limit]
		page.NextCursor = middleware.EncodeCursor(pageReq.Tenant, pageReq.FilterHash, pageReq.SortKey, items[len(items)-1].ID)
	}
	return page, items
}

func (h *SourceControlHandler) HandleReplayWebhookDLQ(w http.ResponseWriter, r *http.Request) {
	traced(w, r, "replay_webhook_dlq", func(req *http.Request) error {
		sub, err := subjectFrom(req)
		if err != nil {
			return err
		}
		if _, parseErr := uuid.Parse(req.PathValue("id")); parseErr != nil {
			return contracts.ErrInvalid
		}
		if err := decodeOptionalEmptyBody(req); err != nil {
			return err
		}
		res, err := h.svc.ReplayDeadLetter(req.Context(), contracts.ReplayWebhookCommand{
			TenantID: sub.TenantID, Actor: sub.ID, InboxID: req.PathValue("id"),
		})
		if err != nil {
			return err
		}
		middleware.SetOperationID(req.Context(), res.ID)
		middleware.WriteVersionedSuccessEnvelope(w, req, http.StatusAccepted, res, 0)
		return nil
	})
}

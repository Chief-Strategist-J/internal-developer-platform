/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL COMMITS & WORKFLOWS REST HANDLERS (5.D, 5.E, 5.F, AP-10, AP-40, AP-50)

 1. Role:
    - REST v1 handlers for Commit Explorer (5.D), CI/CD Explorer (5.E), and idempotent CI/CD Actions (5.F).
 2. Invariants:
    - All list endpoints reject undeclared query params (400) and bind declared filters into signed cursor hashes.
    - All 5.F POSTs use strict JSON decoding, record OperationID on context, and return 202 Accepted. Zero inline comments below this header.
*/
package restv1

import (
	"bytes"
	"io"
	"net/http"
	"strings"

	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/constants"
	"internal-developer-platform/src/shared/types"
)

const (
	listCommitFilesFilter     = "sci-commit-files"
	listCommitWorkflowsFilter = "sci-commit-workflows"
	listCommitPRsFilter       = "sci-commit-prs"
	listWorkflowsFilter       = "sci-workflows"
	listWorkflowRunsFilter    = "sci-workflow-runs"
	listRunJobsFilter         = "sci-workflow-run-jobs"
	listRunArtifactsFilter    = "sci-workflow-run-artifacts"
	maxOptionalActionBody     = 4096
)

type dispatchWorkflowBody struct {
	Ref    string            `json:"ref"`
	Inputs map[string]string `json:"inputs"`
}

func idempKeyFrom(r *http.Request) string {
	if v := strings.TrimSpace(r.Header.Get(constants.HeaderIdempotencyKey)); v != "" {
		return v
	}
	return strings.TrimSpace(r.Header.Get(constants.HeaderXIdempotencyKey))
}

func decodeOptionalEmptyBody(r *http.Request) error {
	if r.Body == nil {
		return nil
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, maxOptionalActionBody+1))
	if err != nil {
		return contracts.ErrInvalid
	}
	if len(raw) > maxOptionalActionBody {
		return contracts.ErrWebhookTooLarge
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil
	}
	r.Body = io.NopCloser(bytes.NewReader(raw))
	var empty struct{}
	if st, code, dErr := middleware.DecodeStrictJSON(r, &empty); dErr != nil {
		return decodeValidationErr(st, code, dErr)
	}
	return nil
}

func paginateLocalSlice[T any](items []T, pageReq middleware.PageRequest, limit int) ([]T, *types.PageMeta) {
	pageNum := pageFromCursor(pageReq.LastID)
	start := (pageNum - 1) * limit
	if start >= len(items) {
		return []T{}, &types.PageMeta{HasMore: false}
	}
	end := min(len(items), start+limit)
	return items[start:end], nextPageMeta(pageReq, pageNum, end < len(items))
}

func trimUpstreamPage[T any](items []T, pageReq middleware.PageRequest, pageNum, limit int) ([]T, *types.PageMeta) {
	hasMore := len(items) >= limit
	if hasMore {
		items = items[:limit]
	}
	return items, nextPageMeta(pageReq, pageNum, hasMore)
}

func (h *SourceControlHandler) HandleGetCommit(w http.ResponseWriter, r *http.Request) {
	traced(w, r, "get_commit", func(req *http.Request) error {
		sub, err := subjectFrom(req)
		if err != nil {
			return err
		}
		if err := validateQueryParams(req); err != nil {
			return err
		}
		res, err := h.svc.GetCommit(req.Context(), contracts.CommitRefQuery{
			TenantID: sub.TenantID, RepositoryID: req.PathValue("id"), SHA: req.PathValue("sha"),
		})
		if err != nil {
			return err
		}
		middleware.WriteVersionedSuccessEnvelope(w, req, http.StatusOK, res, 0)
		return nil
	})
}

func (h *SourceControlHandler) HandleListCommitFiles(w http.ResponseWriter, r *http.Request) {
	traced(w, r, "list_commit_files", func(req *http.Request) error {
		sub, err := subjectFrom(req)
		if err != nil {
			return err
		}
		if err := validateQueryParams(req, "limit", "cursor"); err != nil {
			return err
		}
		pageReq, err := h.parsePage(req, middleware.BuildFilterHash(listCommitFilesFilter, "repo="+req.PathValue("id"), "sha="+req.PathValue("sha")))
		if err != nil {
			return err
		}
		files, err := h.svc.ListCommitFiles(req.Context(), contracts.CommitRefQuery{
			TenantID: sub.TenantID, RepositoryID: req.PathValue("id"), SHA: req.PathValue("sha"),
		})
		if err != nil {
			return err
		}
		trimmed, page := paginateLocalSlice(files, pageReq, pageReq.Limit)
		middleware.WriteVersionedSuccessEnvelope(w, middleware.WithPageMeta(req, page), http.StatusOK, trimmed, 0)
		return nil
	})
}

func (h *SourceControlHandler) HandleGetCommitDiff(w http.ResponseWriter, r *http.Request) {
	traced(w, r, "get_commit_diff", func(req *http.Request) error {
		sub, err := subjectFrom(req)
		if err != nil {
			return err
		}
		if err := validateQueryParams(req); err != nil {
			return err
		}
		res, err := h.svc.GetCommitDiff(req.Context(), contracts.CommitRefQuery{
			TenantID: sub.TenantID, RepositoryID: req.PathValue("id"), SHA: req.PathValue("sha"),
		})
		if err != nil {
			return err
		}
		middleware.WriteVersionedSuccessEnvelope(w, req, http.StatusOK, res, 0)
		return nil
	})
}

func (h *SourceControlHandler) HandleListCommitWorkflowRuns(w http.ResponseWriter, r *http.Request) {
	traced(w, r, "list_commit_workflows", func(req *http.Request) error {
		sub, err := subjectFrom(req)
		if err != nil {
			return err
		}
		if err := validateQueryParams(req, "limit", "cursor"); err != nil {
			return err
		}
		pageReq, err := h.parsePage(req, middleware.BuildFilterHash(listCommitWorkflowsFilter, "repo="+req.PathValue("id"), "sha="+req.PathValue("sha")))
		if err != nil {
			return err
		}
		pageNum, limit := pageFromCursor(pageReq.LastID), pageReq.Limit
		runs, err := h.svc.ListCommitWorkflowRuns(req.Context(), contracts.CommitRefQuery{
			TenantID: sub.TenantID, RepositoryID: req.PathValue("id"), SHA: req.PathValue("sha"), Page: contracts.ExplorerPage{Page: pageNum, PerPage: limit},
		})
		if err != nil {
			return err
		}
		trimmed, page := trimUpstreamPage(runs, pageReq, pageNum, limit)
		middleware.WriteVersionedSuccessEnvelope(w, middleware.WithPageMeta(req, page), http.StatusOK, trimmed, 0)
		return nil
	})
}

func (h *SourceControlHandler) HandleListCommitPullRequests(w http.ResponseWriter, r *http.Request) {
	traced(w, r, "list_commit_pull_requests", func(req *http.Request) error {
		sub, err := subjectFrom(req)
		if err != nil {
			return err
		}
		if err := validateQueryParams(req, "limit", "cursor"); err != nil {
			return err
		}
		pageReq, err := h.parsePage(req, middleware.BuildFilterHash(listCommitPRsFilter, "repo="+req.PathValue("id"), "sha="+req.PathValue("sha")))
		if err != nil {
			return err
		}
		pageNum, limit := pageFromCursor(pageReq.LastID), pageReq.Limit
		prs, err := h.svc.ListCommitPullRequests(req.Context(), contracts.CommitRefQuery{
			TenantID: sub.TenantID, RepositoryID: req.PathValue("id"), SHA: req.PathValue("sha"), Page: contracts.ExplorerPage{Page: pageNum, PerPage: limit},
		})
		if err != nil {
			return err
		}
		trimmed, page := trimUpstreamPage(prs, pageReq, pageNum, limit)
		middleware.WriteVersionedSuccessEnvelope(w, middleware.WithPageMeta(req, page), http.StatusOK, trimmed, 0)
		return nil
	})
}

func (h *SourceControlHandler) HandleListWorkflows(w http.ResponseWriter, r *http.Request) {
	traced(w, r, "list_workflows", func(req *http.Request) error {
		sub, err := subjectFrom(req)
		if err != nil {
			return err
		}
		if err := validateQueryParams(req, "limit", "cursor"); err != nil {
			return err
		}
		pageReq, err := h.parsePage(req, middleware.BuildFilterHash(listWorkflowsFilter, "repo="+req.PathValue("id")))
		if err != nil {
			return err
		}
		pageNum, limit := pageFromCursor(pageReq.LastID), pageReq.Limit
		wfs, err := h.svc.ListWorkflows(req.Context(), contracts.WorkflowListQuery{
			TenantID: sub.TenantID, RepositoryID: req.PathValue("id"), Page: contracts.ExplorerPage{Page: pageNum, PerPage: limit},
		})
		if err != nil {
			return err
		}
		trimmed, page := trimUpstreamPage(wfs, pageReq, pageNum, limit)
		middleware.WriteVersionedSuccessEnvelope(w, middleware.WithPageMeta(req, page), http.StatusOK, trimmed, 0)
		return nil
	})
}

func (h *SourceControlHandler) HandleListWorkflowRuns(w http.ResponseWriter, r *http.Request) {
	traced(w, r, "list_workflow_runs", func(req *http.Request) error {
		sub, err := subjectFrom(req)
		if err != nil {
			return err
		}
		if err := validateQueryParams(req, "limit", "cursor", "workflowId", "branch", "status", "event", "sha"); err != nil {
			return err
		}
		qv := req.URL.Query()
		pageReq, err := h.parsePage(req, middleware.BuildFilterHash(listWorkflowRunsFilter, "repo="+req.PathValue("id"), "wf="+qv.Get("workflowId"), "branch="+qv.Get("branch"), "status="+qv.Get("status"), "event="+qv.Get("event"), "sha="+qv.Get("sha")))
		if err != nil {
			return err
		}
		pageNum, limit := pageFromCursor(pageReq.LastID), pageReq.Limit
		runs, err := h.svc.ListWorkflowRuns(req.Context(), contracts.WorkflowRunListQuery{
			TenantID: sub.TenantID, RepositoryID: req.PathValue("id"), WorkflowID: qv.Get("workflowId"),
			Branch: qv.Get("branch"), Status: qv.Get("status"), Event: qv.Get("event"), HeadSHA: qv.Get("sha"),
			Page: contracts.ExplorerPage{Page: pageNum, PerPage: limit},
		})
		if err != nil {
			return err
		}
		trimmed, page := trimUpstreamPage(runs, pageReq, pageNum, limit)
		middleware.WriteVersionedSuccessEnvelope(w, middleware.WithPageMeta(req, page), http.StatusOK, trimmed, 0)
		return nil
	})
}

func (h *SourceControlHandler) HandleGetWorkflowRun(w http.ResponseWriter, r *http.Request) {
	traced(w, r, "get_workflow_run", func(req *http.Request) error {
		sub, err := subjectFrom(req)
		if err != nil {
			return err
		}
		if err := validateQueryParams(req); err != nil {
			return err
		}
		res, err := h.svc.GetWorkflowRun(req.Context(), contracts.WorkflowRunQuery{
			TenantID: sub.TenantID, RepositoryID: req.PathValue("id"), RunID: req.PathValue("runId"),
		})
		if err != nil {
			return err
		}
		middleware.WriteVersionedSuccessEnvelope(w, req, http.StatusOK, res, 0)
		return nil
	})
}

func (h *SourceControlHandler) HandleListWorkflowRunJobs(w http.ResponseWriter, r *http.Request) {
	traced(w, r, "list_workflow_run_jobs", func(req *http.Request) error {
		sub, err := subjectFrom(req)
		if err != nil {
			return err
		}
		if err := validateQueryParams(req, "limit", "cursor"); err != nil {
			return err
		}
		pageReq, err := h.parsePage(req, middleware.BuildFilterHash(listRunJobsFilter, "repo="+req.PathValue("id"), "run="+req.PathValue("runId")))
		if err != nil {
			return err
		}
		pageNum, limit := pageFromCursor(pageReq.LastID), pageReq.Limit
		jobs, err := h.svc.ListWorkflowRunJobs(req.Context(), contracts.WorkflowRunQuery{
			TenantID: sub.TenantID, RepositoryID: req.PathValue("id"), RunID: req.PathValue("runId"), Page: contracts.ExplorerPage{Page: pageNum, PerPage: limit},
		})
		if err != nil {
			return err
		}
		trimmed, page := trimUpstreamPage(jobs, pageReq, pageNum, limit)
		middleware.WriteVersionedSuccessEnvelope(w, middleware.WithPageMeta(req, page), http.StatusOK, trimmed, 0)
		return nil
	})
}

func (h *SourceControlHandler) HandleGetWorkflowRunLogs(w http.ResponseWriter, r *http.Request) {
	traced(w, r, "get_workflow_run_logs", func(req *http.Request) error {
		sub, err := subjectFrom(req)
		if err != nil {
			return err
		}
		if err := validateQueryParams(req, "jobId"); err != nil {
			return err
		}
		res, err := h.svc.GetWorkflowRunLogs(req.Context(), contracts.WorkflowLogQuery{
			TenantID: sub.TenantID, RepositoryID: req.PathValue("id"), RunID: req.PathValue("runId"), JobID: req.URL.Query().Get("jobId"),
		})
		if err != nil {
			return err
		}
		middleware.WriteVersionedSuccessEnvelope(w, req, http.StatusOK, res, 0)
		return nil
	})
}

func (h *SourceControlHandler) HandleListWorkflowRunArtifacts(w http.ResponseWriter, r *http.Request) {
	traced(w, r, "list_workflow_run_artifacts", func(req *http.Request) error {
		sub, err := subjectFrom(req)
		if err != nil {
			return err
		}
		if err := validateQueryParams(req, "limit", "cursor"); err != nil {
			return err
		}
		pageReq, err := h.parsePage(req, middleware.BuildFilterHash(listRunArtifactsFilter, "repo="+req.PathValue("id"), "run="+req.PathValue("runId")))
		if err != nil {
			return err
		}
		pageNum, limit := pageFromCursor(pageReq.LastID), pageReq.Limit
		artifacts, err := h.svc.ListWorkflowRunArtifacts(req.Context(), contracts.WorkflowRunQuery{
			TenantID: sub.TenantID, RepositoryID: req.PathValue("id"), RunID: req.PathValue("runId"), Page: contracts.ExplorerPage{Page: pageNum, PerPage: limit},
		})
		if err != nil {
			return err
		}
		trimmed, page := trimUpstreamPage(artifacts, pageReq, pageNum, limit)
		middleware.WriteVersionedSuccessEnvelope(w, middleware.WithPageMeta(req, page), http.StatusOK, trimmed, 0)
		return nil
	})
}

func (h *SourceControlHandler) HandleDispatchWorkflow(w http.ResponseWriter, r *http.Request) {
	traced(w, r, "dispatch_workflow", func(req *http.Request) error {
		sub, err := subjectFrom(req)
		if err != nil {
			return err
		}
		var body dispatchWorkflowBody
		if st, code, dErr := middleware.DecodeStrictJSON(req, &body); dErr != nil {
			return decodeValidationErr(st, code, dErr)
		}
		res, err := h.svc.DispatchWorkflow(req.Context(), contracts.DispatchWorkflowCommand{
			TenantID: sub.TenantID, Actor: sub.ID, RepositoryID: req.PathValue("id"),
			WorkflowID: req.PathValue("workflowId"), Ref: body.Ref, Inputs: body.Inputs, IdempotencyKey: idempKeyFrom(req),
		})
		if err != nil {
			return err
		}
		middleware.SetOperationID(req.Context(), res.OperationID)
		middleware.WriteVersionedSuccessEnvelope(w, req, http.StatusAccepted, res, 0)
		return nil
	})
}

func (h *SourceControlHandler) runActionHandler(w http.ResponseWriter, r *http.Request, op string, fn func(contracts.WorkflowRunActionCommand) (contracts.ActionOutcome, error)) {
	traced(w, r, op, func(req *http.Request) error {
		sub, err := subjectFrom(req)
		if err != nil {
			return err
		}
		if err := decodeOptionalEmptyBody(req); err != nil {
			return err
		}
		res, err := fn(contracts.WorkflowRunActionCommand{
			TenantID: sub.TenantID, Actor: sub.ID, RepositoryID: req.PathValue("id"),
			RunID: req.PathValue("runId"), IdempotencyKey: idempKeyFrom(req),
		})
		if err != nil {
			return err
		}
		middleware.SetOperationID(req.Context(), res.OperationID)
		middleware.WriteVersionedSuccessEnvelope(w, req, http.StatusAccepted, res, 0)
		return nil
	})
}

func (h *SourceControlHandler) HandleRerunWorkflow(w http.ResponseWriter, r *http.Request) {
	h.runActionHandler(w, r, "rerun_workflow", func(cmd contracts.WorkflowRunActionCommand) (contracts.ActionOutcome, error) {
		return h.svc.RerunWorkflow(r.Context(), cmd)
	})
}

func (h *SourceControlHandler) HandleRerunFailedJobs(w http.ResponseWriter, r *http.Request) {
	h.runActionHandler(w, r, "rerun_failed_jobs", func(cmd contracts.WorkflowRunActionCommand) (contracts.ActionOutcome, error) {
		return h.svc.RerunFailedJobs(r.Context(), cmd)
	})
}

func (h *SourceControlHandler) HandleCancelWorkflowRun(w http.ResponseWriter, r *http.Request) {
	h.runActionHandler(w, r, "cancel_workflow_run", func(cmd contracts.WorkflowRunActionCommand) (contracts.ActionOutcome, error) {
		return h.svc.CancelWorkflowRun(r.Context(), cmd)
	})
}

func (h *SourceControlHandler) HandleListDockerfiles(w http.ResponseWriter, r *http.Request) {
	traced(w, r, "list_dockerfiles", func(req *http.Request) error {
		sub, err := subjectFrom(req)
		if err != nil {
			return err
		}
		if err := validateQueryParams(req, dockerfilesRefParam, "cursor", "limit"); err != nil {
			return err
		}
		files, meta, err := h.svc.ListDockerfiles(req.Context(), contracts.DockerfileQuery{
			TenantID: sub.TenantID, RepositoryID: req.PathValue("id"), Ref: req.URL.Query().Get(dockerfilesRefParam),
		})
		if err != nil {
			return err
		}
		page, paged, err := middleware.PaginateSlice(req, files, func(f contracts.DockerfileEntry) string { return f.Path }, req.PathValue("id")+req.URL.Query().Get(dockerfilesRefParam))
		if err != nil {
			return err
		}
		markDiscovery(paged, meta)
		middleware.WriteVersionedSuccessEnvelope(w, paged, http.StatusOK, page, 0)
		return nil
	})
}

func (h *SourceControlHandler) HandleInspectDockerfile(w http.ResponseWriter, r *http.Request) {
	traced(w, r, "inspect_dockerfile", func(req *http.Request) error {
		sub, err := subjectFrom(req)
		if err != nil {
			return err
		}
		if err := validateQueryParams(req, dockerfilesRefParam, dockerfilesPathParam); err != nil {
			return err
		}
		query := req.URL.Query()
		detail, err := h.svc.InspectDockerfile(req.Context(), contracts.DockerfileInspectQuery{
			DockerfileQuery: contracts.DockerfileQuery{TenantID: sub.TenantID, RepositoryID: req.PathValue("id"), Ref: query.Get(dockerfilesRefParam)},
			Path:            query.Get(dockerfilesPathParam),
		})
		if err != nil {
			return err
		}
		middleware.WriteVersionedSuccessEnvelope(w, req, http.StatusOK, detail, 0)
		return nil
	})
}

func (h *SourceControlHandler) HandleListServices(w http.ResponseWriter, r *http.Request) {
	traced(w, r, "list_services", func(req *http.Request) error {
		sub, err := subjectFrom(req)
		if err != nil {
			return err
		}
		if err := validateQueryParams(req, dockerfilesRefParam, servicesQueryParam, "cursor", "limit"); err != nil {
			return err
		}
		query := req.URL.Query()
		services, meta, err := h.svc.ListServices(req.Context(), contracts.ServicesQuery{
			DockerfileQuery: contracts.DockerfileQuery{TenantID: sub.TenantID, RepositoryID: req.PathValue("id"), Ref: query.Get(dockerfilesRefParam)},
			Q:               query.Get(servicesQueryParam),
		})
		if err != nil {
			return err
		}
		page, paged, err := middleware.PaginateSlice(req, services, func(s contracts.ServiceEntry) string {
			return s.ComposeFile + "\x00" + s.DockerfilePath + "\x00" + s.Name
		}, req.PathValue("id")+query.Get(dockerfilesRefParam)+"\x00"+query.Get(servicesQueryParam))
		if err != nil {
			return err
		}
		markDiscovery(paged, meta)
		middleware.WriteVersionedSuccessEnvelope(w, paged, http.StatusOK, page, 0)
		return nil
	})
}

// markDiscovery keeps the partial-scan flags on the page meta PaginateSlice built.
func markDiscovery(r *http.Request, meta contracts.DiscoveryMeta) {
	if page := middleware.PageMetaOf(r); page != nil {
		page.Partial, page.Warnings = meta.Partial, meta.Warnings
	}
}

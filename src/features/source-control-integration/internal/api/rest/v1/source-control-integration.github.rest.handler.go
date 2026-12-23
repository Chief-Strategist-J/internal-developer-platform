/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL GITHUB & WEBHOOK REST HANDLERS (V.3 role 02, M-03, H-31, AP-40, AP-50)

 1. Role:
    - Handles GitHub explorer endpoints with opaque cursor pagination and strict query-param validation, OAuth exchange, repo sync, and isolated /webhooks/github/v1 ingestion.
 2. Invariants:
    - Webhooks verify raw-body HMAC signature and fail-closed timestamp tolerance before any JSON decoding.
    - OAuth exchange never returns a raw token, only the opaque SecretRef and login metadata. Zero inline comments below this header.
*/
package restv1

import (
	"errors"
	"internal-developer-platform/src/shared/snapshot"
	"io"
	"net/http"
	"strconv"
	"strings"

	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/types"
)

const (
	listOrgsFilter        = "sci-orgs"
	listRemoteReposFilter = "sci-remote-repos"
	listBranchesFilter    = "sci-branches"
	listCommitsFilter     = "sci-commits"
	dockerfilesRefParam   = "ref"
	dockerfilesPathParam  = "path"
	servicesQueryParam    = "q"
)

type oauthExchangeBody struct {
	Code        string `json:"code"`
	RedirectURI string `json:"redirectUri"`
	BaseURL     string `json:"baseUrl"`
	SecretName  string `json:"secretName"`
}

type syncReposBody struct {
	Org          string   `json:"org"`
	BranchPolicy string   `json:"branchPolicy"`
	Purposes     []string `json:"purposes"`
}

type webhookView struct {
	Status     string `json:"status"`
	DeliveryID string `json:"deliveryId"`
}

func pageFromCursor(lastID string) int {
	raw, ok := strings.CutPrefix(lastID, "p:")
	if !ok {
		return 1
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 {
		return 1
	}
	return n
}

func nextPageMeta(pageReq middleware.PageRequest, pageNum int, hasMore bool) *types.PageMeta {
	page := &types.PageMeta{HasMore: hasMore}
	if hasMore {
		next := "p:" + strconv.Itoa(pageNum+1)
		page.NextCursor = middleware.EncodeCursor(pageReq.Tenant, pageReq.FilterHash, pageReq.SortKey, next)
	}
	return page
}

func flattenHeaders(h http.Header) map[string]string {
	out := make(map[string]string, len(h))
	for key, vals := range h {
		if len(vals) > 0 {
			out[strings.ToLower(key)] = vals[0]
		}
	}
	return out
}

func (h *SourceControlHandler) HandleOAuthExchange(w http.ResponseWriter, r *http.Request) {
	traced(w, r, "oauth_exchange", func(req *http.Request) error {
		sub, err := subjectFrom(req)
		if err != nil {
			return err
		}
		var body oauthExchangeBody
		if st, code, dErr := middleware.DecodeStrictJSON(req, &body); dErr != nil {
			return decodeValidationErr(st, code, dErr)
		}
		res, err := h.svc.ExchangeGitHubOAuth(req.Context(), contracts.ExchangeOAuthCommand{
			TenantID: sub.TenantID, Actor: sub.ID, Code: body.Code, RedirectURI: body.RedirectURI,
			BaseURL: body.BaseURL, SecretName: body.SecretName,
		})
		if err != nil {
			return err
		}
		middleware.WriteVersionedSuccessEnvelope(w, req, http.StatusOK, res, 0)
		return nil
	})
}

func paginateOrgsSlice(orgs []contracts.Organization, pageReq middleware.PageRequest, limit int) ([]contracts.Organization, *types.PageMeta) {
	start := (pageFromCursor(pageReq.LastID) - 1) * limit
	if start >= len(orgs) {
		return []contracts.Organization{}, &types.PageMeta{HasMore: false}
	}
	end := min(len(orgs), start+limit)
	hasMore := end < len(orgs)
	return orgs[start:end], nextPageMeta(pageReq, pageFromCursor(pageReq.LastID), hasMore)
}

func (h *SourceControlHandler) HandleListOrgs(w http.ResponseWriter, r *http.Request) {
	traced(w, r, "list_orgs", func(req *http.Request) error {
		sub, err := subjectFrom(req)
		if err != nil {
			return err
		}
		if err := validateQueryParams(req, "limit", "cursor"); err != nil {
			return err
		}
		pageReq, err := h.parsePage(req, middleware.BuildFilterHash(listOrgsFilter, "conn="+req.PathValue("id")))
		if err != nil {
			return err
		}
		orgs, err := h.svc.ListOrganizations(req.Context(), contracts.Ref{TenantID: sub.TenantID, Actor: sub.ID, PublicID: req.PathValue("id")})
		if err != nil {
			return err
		}
		trimmed, page := paginateOrgsSlice(orgs, pageReq, pageReq.Limit)
		middleware.WriteVersionedSuccessEnvelope(w, middleware.WithPageMeta(req, page), http.StatusOK, trimmed, 0)
		return nil
	})
}

func (h *SourceControlHandler) HandleListRemoteRepos(w http.ResponseWriter, r *http.Request) {
	traced(w, r, "list_remote_repos", func(req *http.Request) error {
		sub, err := subjectFrom(req)
		if err != nil {
			return err
		}
		if err := validateQueryParams(req, "limit", "cursor", "org", "refresh"); err != nil {
			return err
		}
		ctx := snapshot.FromRefresh(req.Context(), req.URL.Query().Get("refresh"))
		org := req.URL.Query().Get("org")
		pageReq, err := h.parsePage(req, middleware.BuildFilterHash(listRemoteReposFilter, "conn="+req.PathValue("id"), "org="+org))
		if err != nil {
			return err
		}
		pageNum, limit := pageFromCursor(pageReq.LastID), pageReq.Limit
		repos, err := h.svc.ListRemoteRepositories(ctx, contracts.Ref{TenantID: sub.TenantID, Actor: sub.ID, PublicID: req.PathValue("id")}, org, contracts.ExplorerPage{Page: pageNum, PerPage: limit})
		if err != nil {
			return err
		}
		hasMore := len(repos) >= limit
		if hasMore {
			repos = repos[:limit]
		}
		middleware.WriteVersionedSuccessEnvelope(w, middleware.WithPageMeta(req, nextPageMeta(pageReq, pageNum, hasMore)), http.StatusOK, repos, 0)
		return nil
	})
}

func (h *SourceControlHandler) HandleSyncRepos(w http.ResponseWriter, r *http.Request) {
	traced(w, r, "sync_repositories", func(req *http.Request) error {
		sub, err := subjectFrom(req)
		if err != nil {
			return err
		}
		var body syncReposBody
		if st, code, dErr := middleware.DecodeStrictJSON(req, &body); dErr != nil {
			return decodeValidationErr(st, code, dErr)
		}
		synced, skipped, err := h.svc.SyncRepositories(req.Context(), contracts.SyncRepositoriesCommand{
			TenantID: sub.TenantID, Actor: sub.ID, ConnectionID: req.PathValue("id"),
			Org: body.Org, BranchPolicy: body.BranchPolicy, Purposes: body.Purposes,
		})
		if err != nil {
			return err
		}
		views := make([]repositoryView, 0, len(synced))
		for _, item := range synced {
			views = append(views, viewRepository(item))
		}
		if warnings := skipped.Warnings(); len(warnings) > 0 {
			req = middleware.WithPageMeta(req, &types.PageMeta{Partial: true, Warnings: warnings})
		}
		middleware.WriteVersionedSuccessEnvelope(w, req, http.StatusOK, views, 0)
		return nil
	})
}

func (h *SourceControlHandler) HandleListBranches(w http.ResponseWriter, r *http.Request) {
	traced(w, r, "list_branches", func(req *http.Request) error {
		sub, err := subjectFrom(req)
		if err != nil {
			return err
		}
		if err := validateQueryParams(req, "limit", "cursor"); err != nil {
			return err
		}
		pageReq, err := h.parsePage(req, middleware.BuildFilterHash(listBranchesFilter, "repo="+req.PathValue("id")))
		if err != nil {
			return err
		}
		pageNum, limit := pageFromCursor(pageReq.LastID), pageReq.Limit
		branches, err := h.svc.ListBranches(req.Context(), contracts.BranchQuery{
			TenantID: sub.TenantID, RepositoryID: req.PathValue("id"), Page: contracts.ExplorerPage{Page: pageNum, PerPage: limit},
		})
		if err != nil {
			return err
		}
		hasMore := len(branches) >= limit
		if hasMore {
			branches = branches[:limit]
		}
		middleware.WriteVersionedSuccessEnvelope(w, middleware.WithPageMeta(req, nextPageMeta(pageReq, pageNum, hasMore)), http.StatusOK, branches, 0)
		return nil
	})
}

func (h *SourceControlHandler) HandleGetBranch(w http.ResponseWriter, r *http.Request) {
	traced(w, r, "get_branch", func(req *http.Request) error {
		sub, err := subjectFrom(req)
		if err != nil {
			return err
		}
		if err := validateQueryParams(req); err != nil {
			return err
		}
		branch, err := h.svc.GetBranch(req.Context(), contracts.BranchQuery{
			TenantID: sub.TenantID, RepositoryID: req.PathValue("id"), Branch: req.PathValue("branch"),
		})
		if err != nil {
			return err
		}
		middleware.WriteVersionedSuccessEnvelope(w, req, http.StatusOK, branch, 0)
		return nil
	})
}

func (h *SourceControlHandler) HandleGetBranchProtection(w http.ResponseWriter, r *http.Request) {
	traced(w, r, "get_branch_protection", func(req *http.Request) error {
		sub, err := subjectFrom(req)
		if err != nil {
			return err
		}
		if err := validateQueryParams(req); err != nil {
			return err
		}
		prot, err := h.svc.GetBranchProtection(req.Context(), contracts.BranchQuery{
			TenantID: sub.TenantID, RepositoryID: req.PathValue("id"), Branch: req.PathValue("branch"),
		})
		if err != nil {
			return err
		}
		middleware.WriteVersionedSuccessEnvelope(w, req, http.StatusOK, prot, 0)
		return nil
	})
}

func (h *SourceControlHandler) buildCommitQuery(req *http.Request, tenantID string) (contracts.CommitQuery, middleware.PageRequest, error) {
	qv := req.URL.Query()
	id := req.PathValue("id")
	pageReq, err := h.parsePage(req, middleware.BuildFilterHash(listCommitsFilter, "repo="+id, "branch="+qv.Get("branch"), "author="+qv.Get("author"), "path="+qv.Get("path"), "since="+qv.Get("since"), "until="+qv.Get("until")))
	if err != nil {
		return contracts.CommitQuery{}, pageReq, err
	}
	return contracts.CommitQuery{
		TenantID: tenantID, RepositoryID: id, Branch: qv.Get("branch"), Author: qv.Get("author"),
		Path: qv.Get("path"), Since: qv.Get("since"), Until: qv.Get("until"),
		Page: contracts.ExplorerPage{Page: pageFromCursor(pageReq.LastID), PerPage: pageReq.Limit},
	}, pageReq, nil
}

func (h *SourceControlHandler) HandleListCommits(w http.ResponseWriter, r *http.Request) {
	traced(w, r, "list_commits", func(req *http.Request) error {
		sub, err := subjectFrom(req)
		if err != nil {
			return err
		}
		if err := validateQueryParams(req, "limit", "cursor", "branch", "author", "path", "since", "until"); err != nil {
			return err
		}
		query, pageReq, err := h.buildCommitQuery(req, sub.TenantID)
		if err != nil {
			return err
		}
		commits, err := h.svc.ListCommits(req.Context(), query)
		if err != nil {
			return err
		}
		trimmed, page := trimUpstreamPage(commits, pageReq, pageFromCursor(pageReq.LastID), pageReq.Limit)
		middleware.WriteVersionedSuccessEnvelope(w, middleware.WithPageMeta(req, page), http.StatusOK, trimmed, 0)
		return nil
	})
}

func (h *SourceControlHandler) HandleCompareRefs(w http.ResponseWriter, r *http.Request) {
	traced(w, r, "compare_refs", func(req *http.Request) error {
		sub, err := subjectFrom(req)
		if err != nil {
			return err
		}
		if err := validateQueryParams(req, "base", "head"); err != nil {
			return err
		}
		res, err := h.svc.CompareRefs(req.Context(), contracts.CompareQuery{
			TenantID: sub.TenantID, RepositoryID: req.PathValue("id"),
			Base: req.URL.Query().Get("base"), Head: req.URL.Query().Get("head"),
		})
		if err != nil {
			return err
		}
		middleware.WriteVersionedSuccessEnvelope(w, req, http.StatusOK, res, 0)
		return nil
	})
}

func (h *SourceControlHandler) readWebhookBody(w http.ResponseWriter, r *http.Request) ([]byte, error) {
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, h.maxWebhookBody))
	var maxErr *http.MaxBytesError
	if errors.As(err, &maxErr) {
		return nil, contracts.ErrWebhookTooLarge
	}
	if err != nil {
		return nil, contracts.ErrInvalid
	}
	return raw, nil
}

func (h *SourceControlHandler) ingestWebhook(w http.ResponseWriter, r *http.Request) error {
	body, err := h.readWebhookBody(w, r)
	if err != nil {
		return err
	}
	res, err := h.svc.IngestWebhook(r.Context(), contracts.WebhookDelivery{
		Provider: "github",
		Headers:  flattenHeaders(r.Header),
		Body:     body,
	})
	if err != nil {
		return err
	}
	status := http.StatusAccepted
	if res.Status == contracts.WebhookDuplicate {
		status = http.StatusOK
	}
	middleware.WriteVersionedSuccessEnvelope(w, r, status, webhookView{Status: res.Status, DeliveryID: res.DeliveryID}, 0)
	return nil
}

func (h *SourceControlHandler) HandleGitHubWebhook(w http.ResponseWriter, r *http.Request) {
	if err := h.ingestWebhook(w, r); err != nil {
		if logged := fail(w, r, err); logged != nil {
			instrument.Log(r.Context(), observability.LogLevelWarn, "github webhook rejected", observability.Field{Key: "error", Value: logged.Error()})
		}
	}
}

/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL GITHUB & WEBHOOK REST HANDLERS (V.3 role 02, M-03, H-31)

 1. Role:
    - Handles Phase 1-2 GitHub explorer, OAuth exchange, repository sync, branch/commit/compare/protection routes, and raw-body webhooks.
 2. Invariants:
    - Webhooks verify raw-body HMAC signature and timestamp tolerance before any JSON decoding.
    - OAuth exchange never returns a raw token, only the opaque SecretRef and login metadata. Zero inline comments below this header.
*/
package restv1

import (
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
	"internal-developer-platform/src/infra/middleware"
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

func explorerPage(r *http.Request) contracts.ExplorerPage {
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}
	perPage, _ := strconv.Atoi(r.URL.Query().Get("per_page"))
	if perPage < 1 {
		perPage = defaultExplorerPerPage
	}
	perPage = min(perPage, maxExplorerPerPage)
	return contracts.ExplorerPage{Page: page, PerPage: perPage}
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

func (h *SourceControlHandler) HandleListOrgs(w http.ResponseWriter, r *http.Request) {
	traced(w, r, "list_orgs", func(req *http.Request) error {
		sub, err := subjectFrom(req)
		if err != nil {
			return err
		}
		orgs, err := h.svc.ListOrganizations(req.Context(), contracts.Ref{TenantID: sub.TenantID, Actor: sub.ID, PublicID: req.PathValue("id")})
		if err != nil {
			return err
		}
		middleware.WriteVersionedSuccessEnvelope(w, req, http.StatusOK, orgs, 0)
		return nil
	})
}

func (h *SourceControlHandler) HandleListRemoteRepos(w http.ResponseWriter, r *http.Request) {
	traced(w, r, "list_remote_repos", func(req *http.Request) error {
		sub, err := subjectFrom(req)
		if err != nil {
			return err
		}
		repos, err := h.svc.ListRemoteRepositories(req.Context(),
			contracts.Ref{TenantID: sub.TenantID, Actor: sub.ID, PublicID: req.PathValue("id")},
			req.URL.Query().Get("org"),
			explorerPage(req),
		)
		if err != nil {
			return err
		}
		middleware.WriteVersionedSuccessEnvelope(w, req, http.StatusOK, repos, 0)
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
		synced, err := h.svc.SyncRepositories(req.Context(), contracts.SyncRepositoriesCommand{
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
		branches, err := h.svc.ListBranches(req.Context(), contracts.BranchQuery{
			TenantID: sub.TenantID, RepositoryID: req.PathValue("id"), Page: explorerPage(req),
		})
		if err != nil {
			return err
		}
		middleware.WriteVersionedSuccessEnvelope(w, req, http.StatusOK, branches, 0)
		return nil
	})
}

func (h *SourceControlHandler) HandleGetBranch(w http.ResponseWriter, r *http.Request) {
	traced(w, r, "get_branch", func(req *http.Request) error {
		sub, err := subjectFrom(req)
		if err != nil {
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

func (h *SourceControlHandler) HandleListCommits(w http.ResponseWriter, r *http.Request) {
	traced(w, r, "list_commits", func(req *http.Request) error {
		sub, err := subjectFrom(req)
		if err != nil {
			return err
		}
		branch := req.URL.Query().Get("sha")
		if branch == "" {
			branch = req.URL.Query().Get("branch")
		}
		commits, err := h.svc.ListCommits(req.Context(), contracts.CommitQuery{
			TenantID: sub.TenantID, RepositoryID: req.PathValue("id"), Branch: branch, Page: explorerPage(req),
		})
		if err != nil {
			return err
		}
		middleware.WriteVersionedSuccessEnvelope(w, req, http.StatusOK, commits, 0)
		return nil
	})
}

func (h *SourceControlHandler) HandleCompareRefs(w http.ResponseWriter, r *http.Request) {
	traced(w, r, "compare_refs", func(req *http.Request) error {
		sub, err := subjectFrom(req)
		if err != nil {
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

func (h *SourceControlHandler) ingestWebhook(w http.ResponseWriter, r *http.Request, provider, connectionID string) error {
	body, err := h.readWebhookBody(w, r)
	if err != nil {
		return err
	}
	res, err := h.svc.IngestWebhook(r.Context(), contracts.WebhookDelivery{
		ConnectionID: connectionID,
		Provider:     provider,
		Headers:      flattenHeaders(r.Header),
		Body:         body,
	})
	if err != nil {
		return err
	}
	status := http.StatusAccepted
	if res.Status == contracts.WebhookDuplicate {
		status = http.StatusOK
	}
	middleware.WriteSuccessEnvelope(w, r, status, webhookView{Status: res.Status, DeliveryID: res.DeliveryID})
	return nil
}

func (h *SourceControlHandler) HandleGitHubWebhook(w http.ResponseWriter, r *http.Request) {
	if err := h.ingestWebhook(w, r, "github", ""); err != nil {
		_ = fail(w, r, err)
	}
}

func (h *SourceControlHandler) HandleProviderWebhook(w http.ResponseWriter, r *http.Request) {
	if err := h.ingestWebhook(w, r, reqPathOrDefault(r, "provider"), r.PathValue("connectionId")); err != nil {
		_ = fail(w, r, err)
	}
}

func reqPathOrDefault(r *http.Request, key string) string {
	return r.PathValue(key)
}

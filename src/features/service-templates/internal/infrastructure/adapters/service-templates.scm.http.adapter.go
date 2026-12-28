/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SCM & GITOPS COMMITTER ADAPTER (D-SCM, T-3, V-37, V-52)

 1. Role:
    - Implements ports.SCMPort isolating D-SCM (GitHub/GitLab/other).
    - Uses src/infra/clients/gitops.GitManifestCommitter for cryptographic commit/tree signing
    and resilience.NewHTTPClient for allowlisted Git host API calls.
 2. Invariants:
    - Zero &http.Client{} instantiations (I-146); fails closed when base URL or bot identity is unset.
    - Zero comments below the package declaration; <= 30 lines and <= 5 params per function.
*/
package adapters

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/service-templates/internal/contracts"
	"internal-developer-platform/src/features/service-templates/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/clients/gitops"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/kernel"
)

type SCMConfig struct {
	BaseURL        string
	BotAuthor      string
	BotEmail       string
	BearerToken    string
	SigningSecret  []byte
	RequestTimeout time.Duration
	AllowedHosts   []string
	Resilience     resilience.ResilienceConfig
}

type HTTPSCMRepositoryAdapter struct {
	cfg       SCMConfig
	client    *http.Client
	committer *gitops.GitManifestCommitter
	executor  *resilience.ResilienceExecutor
}

var _ ports.SCMPort = (*HTTPSCMRepositoryAdapter)(nil)

func NewHTTPSCMRepositoryAdapter(cfg SCMConfig) *HTTPSCMRepositoryAdapter {
	return &HTTPSCMRepositoryAdapter{
		cfg:       cfg,
		client:    resilience.NewHTTPClient(resilience.HTTPClientConfig{Timeout: cfg.RequestTimeout, BlockRedirects: true}),
		committer: gitops.NewGitManifestCommitter(cfg.SigningSecret),
		executor:  newAdapterExecutor("service-templates-scm", cfg.Resilience),
	}
}

func (a *HTTPSCMRepositoryAdapter) CreateProtectedRepo(ctx context.Context, in ports.CreateRepoInput) (ports.CreateRepoResult, error) {
	return instrument.ClientSpanResult(ctx, "scm.service_templates.create_repo", func(c context.Context) (ports.CreateRepoResult, error) {
		if strings.TrimSpace(a.cfg.BaseURL) == "" {
			return ports.CreateRepoResult{}, instrument.FromExternal(&kernel.PortError{Kind: kernel.PortErrorUnavailable, Message: "D-SCM base URL is not configured", Retryable: true})
		}
		if err := validateAdapterURL(a.cfg.BaseURL, a.cfg.AllowedHosts); err != nil {
			return ports.CreateRepoResult{}, err
		}
		commitRes, err := a.committer.Commit(c, buildGitopsCommitReq(a.cfg, in))
		if err != nil {
			return ports.CreateRepoResult{}, instrument.FromExternal(err)
		}
		raw, mErr := json.Marshal(createRepoHTTPPayload{
			TenantID: in.TenantID, OwnerGroup: in.OwnerGroup, ServiceName: in.ServiceName,
			BaseBranch: in.BaseBranch, CommitSHA: commitRes.CommitSHA, Signature: commitRes.Signature,
		})
		if mErr != nil {
			return ports.CreateRepoResult{}, instrument.FromExternal(mErr)
		}
		if err := a.executor.Execute(c, false, func(execCtx context.Context) error { return a.postSCMJSON(execCtx, "/api/v1/repos", raw) }); err != nil {
			return ports.CreateRepoResult{}, err
		}
		repoURL := strings.TrimRight(a.cfg.BaseURL, "/") + "/" + in.TenantID + "/" + in.ServiceName + ".git"
		return ports.CreateRepoResult{RepoURL: repoURL, InitialCommitSHA: commitRes.CommitSHA, BaseBranch: in.BaseBranch}, nil
	}, attribute.String("tenant.id", in.TenantID), attribute.String("service.name", in.ServiceName))
}

func (a *HTTPSCMRepositoryAdapter) FetchRepoFiles(ctx context.Context, in ports.FetchRepoTreeInput) ([]contracts.RenderedFile, error) {
	return instrument.ClientSpanResult(ctx, "scm.service_templates.fetch_tree", func(c context.Context) ([]contracts.RenderedFile, error) {
		if strings.TrimSpace(a.cfg.BaseURL) == "" {
			return nil, instrument.FromExternal(&kernel.PortError{Kind: kernel.PortErrorUnavailable, Message: "D-SCM base URL is not configured", Retryable: true})
		}
		if err := validateAdapterURL(a.cfg.BaseURL, a.cfg.AllowedHosts); err != nil {
			return nil, err
		}
		target := fmt.Sprintf("%s/trees?repo=%s&branch=%s", strings.TrimRight(a.cfg.BaseURL, "/"), url.QueryEscape(in.RepoURL), url.QueryEscape(in.Branch))
		var files []contracts.RenderedFile
		err := a.executor.Execute(c, true, func(execCtx context.Context) error {
			req, rErr := http.NewRequestWithContext(execCtx, http.MethodGet, target, nil)
			if rErr != nil {
				return instrument.FromExternal(rErr)
			}
			res, fErr := a.doFetchFiles(req)
			files = res
			return fErr
		})
		return files, err
	}, attribute.String("tenant.id", in.TenantID), attribute.String("git.branch", in.Branch))
}

func (a *HTTPSCMRepositoryAdapter) OpenUpgradePR(ctx context.Context, in ports.OpenUpgradePRInput) (ports.OpenUpgradePRResult, error) {
	return instrument.ClientSpanResult(ctx, "scm.service_templates.open_upgrade_pr", func(c context.Context) (ports.OpenUpgradePRResult, error) {
		if strings.TrimSpace(a.cfg.BaseURL) == "" {
			return ports.OpenUpgradePRResult{}, instrument.FromExternal(&kernel.PortError{Kind: kernel.PortErrorUnavailable, Message: "D-SCM base URL is not configured", Retryable: true})
		}
		if err := validateAdapterURL(a.cfg.BaseURL, a.cfg.AllowedHosts); err != nil {
			return ports.OpenUpgradePRResult{}, err
		}
		commitRes, err := a.committer.Commit(c, buildUpgradeCommitReq(a.cfg, in))
		if err != nil {
			return ports.OpenUpgradePRResult{}, instrument.FromExternal(err)
		}
		raw, mErr := json.Marshal(openPRHTTPPayload{
			TenantID: in.TenantID, RepoURL: in.RepoURL, BranchName: in.BranchName,
			Title: in.Title, CommitSHA: commitRes.CommitSHA, HasConflicts: in.HasConflicts,
		})
		if mErr != nil {
			return ports.OpenUpgradePRResult{}, instrument.FromExternal(mErr)
		}
		if err := a.executor.Execute(c, false, func(execCtx context.Context) error { return a.postSCMJSON(execCtx, "/api/v1/pulls", raw) }); err != nil {
			return ports.OpenUpgradePRResult{}, err
		}
		prURL := strings.TrimRight(in.RepoURL, ".git") + "/pull/" + in.BranchName
		return ports.OpenUpgradePRResult{PRURL: prURL, CommitSHA: commitRes.CommitSHA}, nil
	}, attribute.String("tenant.id", in.TenantID), attribute.String("service.name", in.ServiceName))
}

type createRepoHTTPPayload struct {
	TenantID    string `json:"tenantId"`
	OwnerGroup  string `json:"ownerGroup"`
	ServiceName string `json:"serviceName"`
	BaseBranch  string `json:"baseBranch"`
	CommitSHA   string `json:"commitSha"`
	Signature   string `json:"signature"`
}

type openPRHTTPPayload struct {
	TenantID     string `json:"tenantId"`
	RepoURL      string `json:"repoUrl"`
	BranchName   string `json:"branchName"`
	Title        string `json:"title"`
	CommitSHA    string `json:"commitSha"`
	HasConflicts bool   `json:"hasConflicts"`
}

func buildGitopsCommitReq(cfg SCMConfig, in ports.CreateRepoInput) gitops.CommitRequest {
	files := make([]gitops.ManifestFile, 0, len(in.Files))
	for _, f := range in.Files {
		files = append(files, gitops.ManifestFile{Path: f.Path, Content: f.Content})
	}
	return gitops.CommitRequest{
		Author: cfg.BotAuthor, Email: cfg.BotEmail,
		Message: "chore(platform): scaffold " + in.ServiceName, Branch: in.BaseBranch,
		Files: files, SignKeyID: in.BotSigningKeyID,
	}
}

func buildUpgradeCommitReq(cfg SCMConfig, in ports.OpenUpgradePRInput) gitops.CommitRequest {
	files := make([]gitops.ManifestFile, 0, len(in.MergedFiles))
	for _, f := range in.MergedFiles {
		files = append(files, gitops.ManifestFile{Path: f.Path, Content: f.Content})
	}
	return gitops.CommitRequest{
		Author: cfg.BotAuthor, Email: cfg.BotEmail,
		Message: in.Title, Branch: in.BranchName,
		Files: files, SignKeyID: in.BotSigningKeyID,
	}
}

func (a *HTTPSCMRepositoryAdapter) postSCMJSON(ctx context.Context, path string, raw []byte) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(a.cfg.BaseURL, "/")+path, bytes.NewReader(raw))
	if err != nil {
		return instrument.FromExternal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	if a.cfg.BearerToken != "" {
		req.Header.Set("Authorization", "Bearer "+a.cfg.BearerToken)
	}
	instrument.InjectHTTPHeaders(ctx, req.Header)
	resp, err := a.client.Do(req)
	if err != nil {
		instrument.Log(ctx, observability.LogLevelError, "scm http request failed", observability.String("path", path))
		return instrument.FromExternal(&kernel.PortError{Kind: kernel.PortErrorUnavailable, Message: "D-SCM request failed", Cause: err, Retryable: true})
	}
	defer resp.Body.Close()
	return mapSCMHTTPStatus(resp.StatusCode)
}

func (a *HTTPSCMRepositoryAdapter) doFetchFiles(req *http.Request) ([]contracts.RenderedFile, error) {
	if a.cfg.BearerToken != "" {
		req.Header.Set("Authorization", "Bearer "+a.cfg.BearerToken)
	}
	instrument.InjectHTTPHeaders(req.Context(), req.Header)
	resp, err := a.client.Do(req)
	if err != nil {
		instrument.Log(req.Context(), observability.LogLevelError, "scm fetch tree failed")
		return nil, instrument.FromExternal(&kernel.PortError{Kind: kernel.PortErrorUnavailable, Message: "D-SCM fetch tree failed", Cause: err, Retryable: true})
	}
	defer resp.Body.Close()
	if err := mapSCMHTTPStatus(resp.StatusCode); err != nil {
		return nil, err
	}
	var dto struct {
		Files []contracts.RenderedFileDTO `json:"files"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&dto); err != nil {
		return nil, instrument.FromExternal(err)
	}
	out := make([]contracts.RenderedFile, 0, len(dto.Files))
	for _, f := range dto.Files {
		out = append(out, contracts.RenderedFile{Path: f.Path, Content: f.Content})
	}
	return out, nil
}

func mapSCMHTTPStatus(code int) error {
	if code >= 200 && code < 300 {
		return nil
	}
	if code == http.StatusConflict {
		return instrument.FromExternal(&kernel.PortError{Kind: kernel.PortErrorConflict, Message: "SCM resource conflict"})
	}
	if code == http.StatusNotFound {
		return instrument.FromExternal(&kernel.PortError{Kind: kernel.PortErrorNotFound, Message: "SCM resource not found"})
	}
	return instrument.FromExternal(&kernel.PortError{Kind: kernel.PortErrorUnavailable, Message: fmt.Sprintf("SCM HTTP %d", code), Retryable: code >= 500})
}

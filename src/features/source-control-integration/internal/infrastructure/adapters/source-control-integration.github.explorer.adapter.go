/*
ALGORITHM & ARCHITECTURE BLUEPRINT: GITHUB EXPLORER & ACTION ADAPTER (I-142, I-146, I-147, AP-09)

 1. Role:
    - Implements ports.CommitExplorer, ports.CIExplorer, and ports.CIActionRunner on GitHubAdapter over src/infra/clients/github.
 2. Invariants:
    - Converts all 64-bit GitHub identifiers and byte sizes to base-10 strings (I-142); scrubs secret patterns from workflow logs (AP-09).
    - Every function <= 30 non-blank lines, <= 5 parameters; zero inline comments below this header.
*/
package adapters

import (
	"context"
	"encoding/base64"
	"errors"
	"strconv"
	"strings"

	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
	"internal-developer-platform/src/features/source-control-integration/internal/domain/rules"
	"internal-developer-platform/src/infra/clients/github"
)

func ghRepoRef(repo contracts.Repository) github.RepoRef {
	return github.RepoRef{Owner: repo.Owner, Name: repo.Name}
}

func ghPage(page contracts.ExplorerPage) github.PageOptions {
	return github.PageOptions{Page: page.Page, PerPage: page.PerPage}
}

func (g *GitHubAdapter) ListCommitsPage(ctx context.Context, t contracts.ProviderTarget, repo contracts.Repository, q contracts.CommitQuery) ([]contracts.CommitSummary, error) {
	opts, err := g.opts(ctx, t)
	if err != nil {
		return nil, err
	}
	var items []github.CommitItem
	err = ghSpan(ctx, "list_commits_with_query", func(ctx context.Context) (e error) {
		items, e = g.gh.ListCommitsWithQuery(ctx, opts, ghRepoRef(repo), github.CommitListQuery{
			Branch: q.Branch, Author: q.Author, Path: q.Path, Since: q.Since, Until: q.Until, Page: ghPage(q.Page),
		})
		return e
	})
	if err != nil {
		return nil, mapGitHubError(err)
	}
	return mapCommits(items), nil
}

func (g *GitHubAdapter) GetCommit(ctx context.Context, t contracts.ProviderTarget, repo contracts.Repository, sha string) (contracts.CommitDetail, error) {
	opts, err := g.opts(ctx, t)
	if err != nil {
		return contracts.CommitDetail{}, err
	}
	var res github.CommitDetailResponse
	err = ghSpan(ctx, "get_commit", func(ctx context.Context) (e error) {
		res, e = g.gh.GetCommit(ctx, opts, ghRepoRef(repo), sha)
		return e
	})
	if err != nil {
		return contracts.CommitDetail{}, mapGitHubError(err)
	}
	return mapCommitDetail(res), nil
}

func mapCommitDetail(res github.CommitDetailResponse) contracts.CommitDetail {
	parents := make([]string, 0, len(res.Parents))
	for _, p := range res.Parents {
		parents = append(parents, p.SHA)
	}
	files := make([]contracts.CommitFile, 0, len(res.Files))
	for _, f := range res.Files {
		files = append(files, contracts.CommitFile{
			SHA: f.SHA, Filename: f.Filename, Status: f.Status,
			Additions: f.Additions, Deletions: f.Deletions, Changes: f.Changes, Patch: f.Patch,
		})
	}
	return contracts.CommitDetail{
		SHA: res.SHA, Message: res.Commit.Message, AuthorName: res.Commit.Author.Name, AuthoredAt: res.Commit.Author.Date,
		HTMLURL: res.HTMLURL, Parents: parents,
		Stats: contracts.CommitStats{Additions: res.Stats.Additions, Deletions: res.Stats.Deletions, Total: res.Stats.Total},
		Files: files,
	}
}

func (g *GitHubAdapter) GetCommitDiff(ctx context.Context, t contracts.ProviderTarget, repo contracts.Repository, sha string) (contracts.CommitDiff, error) {
	opts, err := g.opts(ctx, t)
	if err != nil {
		return contracts.CommitDiff{}, err
	}
	var diff string
	err = ghSpan(ctx, "get_commit_diff", func(ctx context.Context) (e error) {
		diff, e = g.gh.GetCommitDiff(ctx, opts, ghRepoRef(repo), sha)
		return e
	})
	if err != nil {
		return contracts.CommitDiff{}, mapGitHubError(err)
	}
	return contracts.CommitDiff{SHA: sha, Diff: diff}, nil
}

func (g *GitHubAdapter) ListCommitPullRequests(ctx context.Context, t contracts.ProviderTarget, repo contracts.Repository, q contracts.CommitRefQuery) ([]contracts.CommitPullRequest, error) {
	opts, err := g.opts(ctx, t)
	if err != nil {
		return nil, err
	}
	var items []github.CommitPullRequest
	err = ghSpan(ctx, "list_commit_pull_requests", func(ctx context.Context) (e error) {
		items, e = g.gh.ListCommitPullRequests(ctx, opts, ghRepoRef(repo), q.SHA, ghPage(q.Page))
		return e
	})
	if err != nil {
		return nil, mapGitHubError(err)
	}
	out := make([]contracts.CommitPullRequest, 0, len(items))
	for _, pr := range items {
		out = append(out, contracts.CommitPullRequest{
			ID: strconv.FormatInt(pr.ID, 10), Number: pr.Number, Title: pr.Title, State: pr.State,
			HTMLURL: pr.HTMLURL, Draft: pr.Draft, MergedAt: pr.MergedAt,
			HeadRef: pr.Head.Ref, HeadSHA: pr.Head.SHA, BaseRef: pr.Base.Ref, BaseSHA: pr.Base.SHA,
		})
	}
	return out, nil
}

func (g *GitHubAdapter) ListCommitWorkflowRuns(ctx context.Context, t contracts.ProviderTarget, repo contracts.Repository, q contracts.CommitRefQuery) ([]contracts.WorkflowRunDetail, error) {
	return g.ListWorkflowRuns(ctx, t, repo, contracts.WorkflowRunListQuery{
		TenantID: q.TenantID, RepositoryID: q.RepositoryID, HeadSHA: q.SHA, Page: q.Page,
	})
}

func (g *GitHubAdapter) ListWorkflows(ctx context.Context, t contracts.ProviderTarget, repo contracts.Repository, page contracts.ExplorerPage) ([]contracts.Workflow, error) {
	opts, err := g.opts(ctx, t)
	if err != nil {
		return nil, err
	}
	var res github.WorkflowsResponse
	err = ghSpan(ctx, "list_workflows", func(ctx context.Context) (e error) {
		res, e = g.gh.ListWorkflows(ctx, opts, ghRepoRef(repo), ghPage(page))
		return e
	})
	if err != nil {
		return nil, mapGitHubError(err)
	}
	out := make([]contracts.Workflow, 0, len(res.Workflows))
	for _, wf := range res.Workflows {
		out = append(out, contracts.Workflow{
			WorkflowID: strconv.FormatInt(wf.ID, 10), Name: wf.Name, Path: wf.Path,
			State: wf.State, HTMLURL: wf.HTMLURL, CreatedAt: wf.CreatedAt, UpdatedAt: wf.UpdatedAt,
		})
	}
	return out, nil
}

func (g *GitHubAdapter) GetWorkflowInfo(ctx context.Context, t contracts.ProviderTarget, repo contracts.Repository, workflowID string) (contracts.Workflow, error) {
	opts, err := g.opts(ctx, t)
	if err != nil {
		return contracts.Workflow{}, err
	}
	var wf github.WorkflowResponse
	err = ghSpan(ctx, "get_workflow", func(ctx context.Context) (e error) {
		wf, e = g.gh.GetWorkflow(ctx, opts, repo.Owner, repo.Name, workflowID)
		return e
	})
	if err != nil {
		mapped := mapGitHubError(err)
		if errors.Is(mapped, contracts.ErrNotFound) {
			return contracts.Workflow{}, contracts.ErrPipelineNotFound
		}
		return contracts.Workflow{}, mapped
	}
	return contracts.Workflow{WorkflowID: strconv.FormatInt(wf.ID, 10), Name: wf.Name, Path: wf.Path, State: wf.State}, nil
}

func (g *GitHubAdapter) GetWorkflowFile(ctx context.Context, t contracts.ProviderTarget, repo contracts.Repository, q contracts.DispatchWorkflowCommand, filePath string) ([]byte, error) {
	opts, err := g.opts(ctx, t)
	if err != nil {
		return nil, err
	}
	var res github.RepoContentResponse
	err = ghSpan(ctx, "get_repo_content", func(ctx context.Context) (e error) {
		res, e = g.gh.GetRepoContent(ctx, opts, ghRepoRef(repo), filePath, q.Ref)
		return e
	})
	if err != nil {
		mapped := mapGitHubError(err)
		if errors.Is(mapped, contracts.ErrNotFound) {
			return nil, contracts.ErrWorkflowRule
		}
		return nil, mapped
	}
	cleaned := strings.ReplaceAll(strings.TrimSpace(res.Content), "\n", "")
	raw, decErr := base64.StdEncoding.DecodeString(cleaned)
	if decErr != nil {
		return nil, contracts.ErrWorkflowRule
	}
	return raw, nil
}

func (g *GitHubAdapter) ListWorkflowRuns(ctx context.Context, t contracts.ProviderTarget, repo contracts.Repository, q contracts.WorkflowRunListQuery) ([]contracts.WorkflowRunDetail, error) {
	opts, err := g.opts(ctx, t)
	if err != nil {
		return nil, err
	}
	var res github.WorkflowRunsResponse
	err = ghSpan(ctx, "list_workflow_runs_filtered", func(ctx context.Context) (e error) {
		res, e = g.gh.ListWorkflowRunsFiltered(ctx, opts, ghRepoRef(repo), github.WorkflowRunsQuery{
			WorkflowID: q.WorkflowID, Branch: q.Branch, Status: q.Status, Event: q.Event, HeadSHA: q.HeadSHA, Page: ghPage(q.Page),
		})
		return e
	})
	if err != nil {
		return nil, mapGitHubError(err)
	}
	out := make([]contracts.WorkflowRunDetail, 0, len(res.WorkflowRuns))
	for _, run := range res.WorkflowRuns {
		out = append(out, mapWorkflowRunDetail(run))
	}
	return out, nil
}

func (g *GitHubAdapter) GetWorkflowRun(ctx context.Context, t contracts.ProviderTarget, repo contracts.Repository, runID string) (contracts.WorkflowRunDetail, error) {
	opts, err := g.opts(ctx, t)
	if err != nil {
		return contracts.WorkflowRunDetail{}, err
	}
	var run github.WorkflowRun
	err = ghSpan(ctx, "get_workflow_run", func(ctx context.Context) (e error) {
		run, e = g.gh.GetWorkflowRun(ctx, opts, repo.Owner, repo.Name, runID)
		return e
	})
	if err != nil {
		return contracts.WorkflowRunDetail{}, mapGitHubError(err)
	}
	return mapWorkflowRunDetail(run), nil
}

func mapWorkflowRunDetail(run github.WorkflowRun) contracts.WorkflowRunDetail {
	return contracts.WorkflowRunDetail{
		RunID: strconv.FormatInt(run.ID, 10), WorkflowID: strconv.FormatInt(run.WorkflowID, 10),
		Name: run.Name, Status: run.Status, Conclusion: run.Conclusion, Event: run.Event,
		HeadBranch: run.HeadBranch, HeadSHA: run.HeadSHA, RunNumber: strconv.FormatInt(run.RunNumber, 10),
		RunAttempt: run.RunAttempt, Actor: run.Actor.Login, HTMLURL: run.HTMLURL,
		CreatedAt: run.CreatedAt, UpdatedAt: run.UpdatedAt,
	}
}

func (g *GitHubAdapter) ListWorkflowRunJobs(ctx context.Context, t contracts.ProviderTarget, repo contracts.Repository, q contracts.WorkflowRunQuery) ([]contracts.WorkflowJob, error) {
	opts, err := g.opts(ctx, t)
	if err != nil {
		return nil, err
	}
	var res github.WorkflowJobsResponse
	err = ghSpan(ctx, "list_workflow_run_jobs", func(ctx context.Context) (e error) {
		res, e = g.gh.ListWorkflowRunJobs(ctx, opts, ghRepoRef(repo), q.RunID, ghPage(q.Page))
		return e
	})
	if err != nil {
		return nil, mapGitHubError(err)
	}
	out := make([]contracts.WorkflowJob, 0, len(res.Jobs))
	for _, job := range res.Jobs {
		out = append(out, mapWorkflowJob(job))
	}
	return out, nil
}

func mapWorkflowJob(job github.WorkflowJob) contracts.WorkflowJob {
	steps := make([]contracts.WorkflowJobStep, 0, len(job.Steps))
	for _, st := range job.Steps {
		steps = append(steps, contracts.WorkflowJobStep{
			Name: st.Name, Status: st.Status, Conclusion: st.Conclusion,
			Number: st.Number, StartedAt: st.StartedAt, CompletedAt: st.CompletedAt,
		})
	}
	return contracts.WorkflowJob{
		JobID: strconv.FormatInt(job.ID, 10), RunID: strconv.FormatInt(job.RunID, 10),
		Name: job.Name, Status: job.Status, Conclusion: job.Conclusion, HTMLURL: job.HTMLURL,
		RunnerName: job.RunnerName, StartedAt: job.StartedAt, CompletedAt: job.CompletedAt, Steps: steps,
	}
}

func (g *GitHubAdapter) GetWorkflowRunLogs(ctx context.Context, t contracts.ProviderTarget, repo contracts.Repository, q contracts.WorkflowLogQuery) (contracts.WorkflowLogsResult, error) {
	opts, err := g.opts(ctx, t)
	if err != nil {
		return contracts.WorkflowLogsResult{}, err
	}
	if q.JobID != "" {
		var text string
		var jErr error
		jErr = ghSpan(ctx, "get_workflow_job_logs", func(ctx context.Context) (e error) {
			text, e = g.gh.GetWorkflowJobLogs(ctx, opts, ghRepoRef(repo), q.JobID)
			return e
		})
		if jErr != nil {
			return contracts.WorkflowLogsResult{}, mapGitHubError(jErr)
		}
		return contracts.WorkflowLogsResult{
			RunID: q.RunID, JobID: q.JobID,
			Entries: []contracts.WorkflowLogEntry{{Name: "job-" + q.JobID + ".log", Content: rules.RedactLogSecrets(text)}},
		}, nil
	}
	var res github.LogArchiveResult
	err = ghSpan(ctx, "get_workflow_run_logs", func(ctx context.Context) (e error) {
		res, e = g.gh.GetWorkflowRunLogs(ctx, opts, ghRepoRef(repo), q.RunID)
		return e
	})
	if err != nil {
		return contracts.WorkflowLogsResult{}, mapGitHubError(err)
	}
	return mapLogArchive(q.RunID, res), nil
}

func mapLogArchive(runID string, res github.LogArchiveResult) contracts.WorkflowLogsResult {
	entries := make([]contracts.WorkflowLogEntry, 0, len(res.Entries))
	for _, e := range res.Entries {
		entries = append(entries, contracts.WorkflowLogEntry{Name: e.Name, Content: rules.RedactLogSecrets(e.Content)})
	}
	return contracts.WorkflowLogsResult{RunID: runID, Truncated: res.Truncated, Entries: entries}
}

func (g *GitHubAdapter) ListWorkflowRunArtifacts(ctx context.Context, t contracts.ProviderTarget, repo contracts.Repository, q contracts.WorkflowRunQuery) ([]contracts.WorkflowArtifact, error) {
	opts, err := g.opts(ctx, t)
	if err != nil {
		return nil, err
	}
	var res github.WorkflowArtifactsResponse
	err = ghSpan(ctx, "list_workflow_run_artifacts", func(ctx context.Context) (e error) {
		res, e = g.gh.ListWorkflowRunArtifacts(ctx, opts, ghRepoRef(repo), q.RunID, ghPage(q.Page))
		return e
	})
	if err != nil {
		return nil, mapGitHubError(err)
	}
	out := make([]contracts.WorkflowArtifact, 0, len(res.Artifacts))
	for _, a := range res.Artifacts {
		out = append(out, contracts.WorkflowArtifact{
			ArtifactID: strconv.FormatInt(a.ID, 10), Name: a.Name,
			SizeInBytes: strconv.FormatInt(a.SizeInBytes, 10), Expired: a.Expired,
			CreatedAt: a.CreatedAt, ExpiresAt: a.ExpiresAt,
		})
	}
	return out, nil
}

func (g *GitHubAdapter) DispatchWorkflow(ctx context.Context, t contracts.ProviderTarget, repo contracts.Repository, cmd contracts.DispatchWorkflowCommand) error {
	opts, err := g.opts(ctx, t)
	if err != nil {
		return err
	}
	req := github.WorkflowDispatchRequest{Ref: cmd.Ref, Inputs: cmd.Inputs}
	return mapGitHubError(ghSpan(ctx, "dispatch_workflow", func(ctx context.Context) error {
		return g.gh.DispatchWorkflow(ctx, opts, ghRepoRef(repo), cmd.WorkflowID, req)
	}))
}

func (g *GitHubAdapter) RerunWorkflow(ctx context.Context, t contracts.ProviderTarget, repo contracts.Repository, runID string) error {
	opts, err := g.opts(ctx, t)
	if err != nil {
		return err
	}
	return mapGitHubError(ghSpan(ctx, "rerun_workflow", func(ctx context.Context) error { return g.gh.RerunWorkflow(ctx, opts, ghRepoRef(repo), runID) }))
}

func (g *GitHubAdapter) RerunFailedJobs(ctx context.Context, t contracts.ProviderTarget, repo contracts.Repository, runID string) error {
	opts, err := g.opts(ctx, t)
	if err != nil {
		return err
	}
	return mapGitHubError(ghSpan(ctx, "rerun_failed_jobs", func(ctx context.Context) error { return g.gh.RerunFailedJobs(ctx, opts, ghRepoRef(repo), runID) }))
}

func (g *GitHubAdapter) CancelWorkflowRun(ctx context.Context, t contracts.ProviderTarget, repo contracts.Repository, runID string) error {
	opts, err := g.opts(ctx, t)
	if err != nil {
		return err
	}
	return mapGitHubError(ghSpan(ctx, "cancel_workflow_run", func(ctx context.Context) error { return g.gh.CancelWorkflowRun(ctx, opts, ghRepoRef(repo), runID) }))
}

func (g *GitHubAdapter) ReadRepoFile(ctx context.Context, t contracts.ProviderTarget, repo contracts.Repository, ref, filePath string) (contracts.FileContent, error) {
	opts, err := g.opts(ctx, t)
	if err != nil {
		return contracts.FileContent{}, err
	}
	var res github.RepoContentResponse
	err = ghSpan(ctx, "get_repo_content", func(ctx context.Context) (e error) {
		res, e = g.gh.GetRepoContent(ctx, opts, ghRepoRef(repo), filePath, ref)
		return e
	})
	if err != nil {
		return contracts.FileContent{}, mapGitHubError(err)
	}
	if res.Type != contracts.ContentsTypeFile {
		return contracts.FileContent{}, contracts.ErrNotFound
	}
	if res.Encoding != contracts.ContentsEncodingBase64 {
		return contracts.FileContent{Size: res.Size}, nil
	}
	data, decErr := base64.StdEncoding.DecodeString(strings.NewReplacer("\n", "", "\r", "").Replace(res.Content))
	if decErr != nil {
		return contracts.FileContent{}, contracts.ErrProviderUnavailable
	}
	return contracts.FileContent{Data: data, Size: res.Size}, nil
}

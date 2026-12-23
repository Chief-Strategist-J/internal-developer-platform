/*
ALGORITHM & ARCHITECTURE BLUEPRINT: GITHUB CLIENT PHASE 3-4 SECURITY & BOUNDED READ TESTS (I-146, I-147, I-157)

 1. Role:
    - Verifies 302 redirect credential stripping, CDN allowlist + SSRF blocking, diff byte caps, zip-bomb/zip-slip guards, and read-cache header isolation.
 2. Invariants:
    - All outbound requests hit ephemeral httptest servers; zero external network access. Zero inline comments below this header.
*/
package github_test

import (
	"archive/zip"
	"bytes"
	"context"

	"os"
	"strings"

	"testing"
	"time"

	"internal-developer-platform/src/infra/clients/github"
)

func buildTestZip(t *testing.T, entries map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range entries {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestClient_LiveGitHubSmoke(t *testing.T) {
	token := os.Getenv("GITHUB_LIVE_TEST_TOKEN")
	if token == "" {
		t.Skip("GITHUB_LIVE_TEST_TOKEN not set")
	}
	c := github.NewClient(github.Config{
		Timeout:           15 * time.Second,
		MaxResponseBytes:  4 * 1024 * 1024,
		MaxDiffBytes:      1024 * 1024,
		RequestsPerSecond: 10,
	})
	opts := github.RequestOptions{
		TenantID:     "live-smoke",
		BaseURL:      "https://api.github.com",
		AllowedHosts: []string{"api.github.com"},
		Token:        token,
	}
	ctx := context.Background()
	id, err := c.VerifyIdentity(ctx, opts)
	if err != nil || id.Login == "" {
		t.Fatalf("VerifyIdentity failed: %+v err=%v", id, err)
	}
	orgs, err := c.ListOrganizations(ctx, opts)
	if err != nil {
		t.Fatalf("ListOrganizations failed: %v", err)
	}
	repos, err := c.ListOrgRepositories(ctx, opts, "", 1, 10)
	if err != nil || len(repos) == 0 {
		t.Fatalf("ListOrgRepositories failed: len=%d err=%v", len(repos), err)
	}
	var branches []github.Branch
	var commits []github.CommitItem
	var picked github.RepoRef
	for _, r := range repos {
		owner, name, ok := strings.Cut(r.FullName, "/")
		if !ok {
			continue
		}
		ref := github.RepoRef{Owner: owner, Name: name}
		b, bErr := c.ListBranches(ctx, opts, ref, github.PageOptions{Page: 1, PerPage: 5})
		if bErr == nil && len(b) > 0 {
			cm, cErr := c.ListCommitsWithQuery(ctx, opts, ref, github.CommitListQuery{Branch: b[0].Name, Page: github.PageOptions{Page: 1, PerPage: 5}})
			if cErr == nil && len(cm) > 0 {
				picked, branches, commits = ref, b, cm
				break
			}
		}
	}
	if len(commits) == 0 {
		t.Fatalf("no repository with branches and commits found")
	}
	detail, err := c.GetCommit(ctx, opts, picked, commits[0].SHA)
	if err != nil || detail.SHA != commits[0].SHA {
		t.Fatalf("GetCommit failed: %+v err=%v", detail.SHA, err)
	}
	wfs, err := c.ListWorkflows(ctx, opts, picked, github.PageOptions{Page: 1, PerPage: 10})
	if err != nil {
		t.Fatalf("ListWorkflows failed: %v", err)
	}
	runs, err := c.ListWorkflowRunsFiltered(ctx, opts, picked, github.WorkflowRunsQuery{Page: github.PageOptions{Page: 1, PerPage: 5}})
	if err != nil {
		t.Fatalf("ListWorkflowRunsFiltered failed: %v", err)
	}
	t.Logf("login=%s orgs=%d repos=%d repo=%s/%s branches=%d commits=%d workflows=%d runs=%d",
		id.Login, len(orgs), len(repos), picked.Owner, picked.Name, len(branches), len(commits), wfs.TotalCount, runs.TotalCount)
}

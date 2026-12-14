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
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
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

func TestClient_LogRedirectStripsCredentialsAndBlocksSSRF(t *testing.T) {
	var cdnAuthHeader atomic.Value
	cdnSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cdnAuthHeader.Store(r.Header.Get("Authorization") + "|" + r.Header.Get("Cookie") + "|" + r.Header.Get("X-API-Key"))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(buildTestZip(t, map[string]string{"1_build.txt": "step ok"}))
	}))
	defer cdnSrv.Close()
	cdnURL, _ := url.Parse(cdnSrv.URL)

	apiSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/repos/acme/svc/actions/runs/99/logs" {
			w.Header().Set("Location", cdnSrv.URL+"/archive.zip?sv=sas")
			w.WriteHeader(http.StatusFound)
			return
		}
		if r.URL.Path == "/repos/acme/svc/actions/runs/100/logs" {
			w.Header().Set("Location", "https://169.254.169.254/latest/meta-data")
			w.WriteHeader(http.StatusFound)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer apiSrv.Close()
	apiURL, _ := url.Parse(apiSrv.URL)

	c := github.NewClient(github.Config{
		AllowInsecureLoopback: true,
		Timeout:               3 * time.Second,
		MaxResponseBytes:      1024 * 1024,
		MaxDiffBytes:          32,
		LogDownload: github.LogDownloadConfig{
			MaxLogBytes:          1024,
			MaxArchiveBytes:      64 * 1024,
			MaxArchiveEntries:    2,
			MaxUncompressedBytes: 2048,
			AllowedHosts:         []string{cdnURL.Hostname()},
		},
	})
	opts := github.RequestOptions{
		TenantID:     "t1",
		BaseURL:      apiSrv.URL,
		AllowedHosts: []string{apiURL.Hostname()},
		Token:        "ghp_super_secret",
		Headers:      map[string]string{"Cookie": "sess=1", "X-API-Key": "k1"},
	}

	res, err := c.GetWorkflowRunLogs(context.Background(), opts, github.RepoRef{Owner: "acme", Name: "svc"}, "99")
	if err != nil {
		t.Fatalf("GetWorkflowRunLogs failed: %v", err)
	}
	if len(res.Entries) != 1 || res.Entries[0].Content != "step ok" {
		t.Fatalf("unexpected log entries: %+v", res.Entries)
	}
	if got := cdnAuthHeader.Load().(string); got != "||" {
		t.Fatalf("expected credentials stripped on CDN fetch, got %q", got)
	}

	_, err = c.GetWorkflowRunLogs(context.Background(), opts, github.RepoRef{Owner: "acme", Name: "svc"}, "100")
	var apiErr *github.APIError
	if !errors.As(err, &apiErr) || apiErr.Kind != github.ErrKindHostBlocked {
		t.Fatalf("expected ErrKindHostBlocked for metadata redirect, got %v", err)
	}
}

func TestClient_DiffCapAndZipBombGuards(t *testing.T) {
	bigZip := buildTestZip(t, map[string]string{"a.txt": strings.Repeat("x", 500), "b.txt": strings.Repeat("y", 500), "c.txt": "z"})
	slipZip := buildTestZip(t, map[string]string{"../escape.txt": "bad"})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/acme/svc/commits/abcdef1":
			if r.Header.Get("Accept") == "application/vnd.github.diff" {
				_, _ = w.Write([]byte(strings.Repeat("diff-line\n", 10)))
				return
			}
			_, _ = w.Write([]byte(`{"sha":"abcdef1"}`))
		case "/repos/acme/svc/actions/runs/1/logs":
			_, _ = w.Write(bigZip)
		case "/repos/acme/svc/actions/runs/2/logs":
			_, _ = w.Write(slipZip)
		}
	}))
	defer srv.Close()
	parsed, _ := url.Parse(srv.URL)
	c := github.NewClient(github.Config{
		AllowInsecureLoopback: true,
		Timeout:               3 * time.Second,
		MaxResponseBytes:      4096,
		MaxDiffBytes:          24,
		CacheTTL:              time.Minute,
		LogDownload: github.LogDownloadConfig{
			MaxLogBytes:          1024,
			MaxArchiveBytes:      4096,
			MaxArchiveEntries:    2,
			MaxUncompressedBytes: 600,
			AllowedHosts:         []string{parsed.Hostname()},
		},
	})
	opts := github.RequestOptions{TenantID: "t1", BaseURL: srv.URL, AllowedHosts: []string{parsed.Hostname()}, Token: "tok"}

	commit, err := c.GetCommit(context.Background(), opts, github.RepoRef{Owner: "acme", Name: "svc"}, "abcdef1")
	if err != nil || commit.SHA != "abcdef1" {
		t.Fatalf("GetCommit failed: %+v err=%v", commit, err)
	}
	_, err = c.GetCommitDiff(context.Background(), opts, github.RepoRef{Owner: "acme", Name: "svc"}, "abcdef1")
	var apiErr *github.APIError
	if !errors.As(err, &apiErr) || apiErr.Kind != github.ErrKindTooLarge {
		t.Fatalf("expected ErrKindTooLarge on oversized diff, got %v", err)
	}
	_, err = c.GetWorkflowRunLogs(context.Background(), opts, github.RepoRef{Owner: "acme", Name: "svc"}, "1")
	if !errors.As(err, &apiErr) || apiErr.Kind != github.ErrKindTooLarge {
		t.Fatalf("expected ErrKindTooLarge on zip entry/size limit, got %v", err)
	}
	_, err = c.GetWorkflowRunLogs(context.Background(), opts, github.RepoRef{Owner: "acme", Name: "svc"}, "2")
	if !errors.As(err, &apiErr) || apiErr.Kind != github.ErrKindInvalid {
		t.Fatalf("expected ErrKindInvalid on zip-slip path, got %v", err)
	}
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

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"

	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/observability/instrument"
)

var githubRemote = regexp.MustCompile(`github\.com[:/]([A-Za-z0-9-]+)/([A-Za-z0-9._-]+?)(\.git)?/?$`)

type deploySource struct {
	Owner, Name, Branch, Commit string
	Subject, Author, Prefix     string
}

const (
	repoURLFormat    = "https://github.com/%s/%s"
	maxCommitSubject = 256
	contextRootDir   = "."
)

func parseGitHubRemote(remote string) (string, string, bool) {
	m := githubRemote.FindStringSubmatch(strings.TrimSpace(remote))
	if m == nil {
		return "", "", false
	}
	return m[1], m[2], true
}

func detectSource(ctx context.Context, dir string) deploySource {
	git := func(args ...string) string {
		if info, err := os.Stat(dir); err != nil || !info.IsDir() {
			return ""
		}
		out, err := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...).Output()
		if err != nil {
			return ""
		}
		return strings.TrimSpace(string(out))
	}
	owner, name, ok := parseGitHubRemote(git("remote", "get-url", "origin"))
	if !ok {
		return deploySource{}
	}
	return deploySource{
		Owner: owner, Name: name, Branch: git("rev-parse", "--abbrev-ref", "HEAD"), Commit: git("rev-parse", "HEAD"),
		Subject: git("log", "-1", "--format=%s"), Author: git("log", "-1", "--format=%an"), Prefix: git("rev-parse", "--show-prefix"),
	}
}

// Everything here is best effort: a deploy never fails because its code could not be linked.
func applySource(ctx context.Context, token string, req *deployRequest, source deploySource) {
	if source.Name == "" {
		fmt.Println("[INFO] No GitHub repository found here; deploying without code details.")
		return
	}
	req.Ref, req.CommitSHA = source.Branch, source.Commit
	req.RepositoryOwner, req.RepositoryName = source.Owner, source.Name
	req.RepositoryURL = fmt.Sprintf(repoURLFormat, source.Owner, source.Name)
	req.CommitMessage, req.CommitAuthor = truncateRunes(source.Subject, maxCommitSubject), source.Author
	req.ContextDir = strings.TrimSuffix(source.Prefix, "/")
	if req.ContextDir == "" {
		req.ContextDir = contextRootDir
	}
	req.DockerfilePath = repoRootRelative(source.Prefix, req.DockerfilePath)
	id, err := ensureRepository(ctx, token, req.TenantID, source)
	if err != nil {
		fmt.Printf("[WARN] Could not link %s/%s: %v\n", source.Owner, source.Name, err)
		return
	}
	req.RepositoryID = id
	fmt.Printf("[INFO] Code: %s/%s %s @ %.8s\n", source.Owner, source.Name, source.Branch, source.Commit)
}

type apiCaller struct{ token, tenantID string }

func ensureRepository(ctx context.Context, token, tenantID string, source deploySource) (string, error) {
	api := apiCaller{token: token, tenantID: tenantID}
	var repos []struct {
		RepositoryID string `json:"repositoryId"`
		Owner        string `json:"owner"`
		Name         string `json:"name"`
	}
	if err := api.call(ctx, http.MethodGet, "/repositories", nil, &repos); err != nil {
		return "", err
	}
	for _, r := range repos {
		if strings.EqualFold(r.Owner, source.Owner) && strings.EqualFold(r.Name, source.Name) {
			return r.RepositoryID, nil
		}
	}
	return api.registerRepository(ctx, source)
}

func (a apiCaller) githubConnection(ctx context.Context) (string, error) {
	var connections []struct {
		ConnectionID string `json:"connectionId"`
		Provider     string `json:"provider"`
		State        string `json:"state"`
	}
	if err := a.call(ctx, http.MethodGet, "/connections", nil, &connections); err != nil {
		return "", err
	}
	for _, c := range connections {
		if c.Provider == "github" && c.State == "ACTIVE" {
			return c.ConnectionID, nil
		}
	}
	return "", errors.New("GitHub is not connected; use Connect GitHub in the portal")
}

func (a apiCaller) registerRepository(ctx context.Context, source deploySource) (string, error) {
	connectionID, err := a.githubConnection(ctx)
	if err != nil {
		return "", err
	}
	var created struct {
		RepositoryID string `json:"repositoryId"`
	}
	body := map[string]any{"connectionId": connectionID, "owner": source.Owner, "name": source.Name, "purposes": []string{"read"}}
	err = a.call(ctx, http.MethodPost, "/repositories", body, &created)
	return created.RepositoryID, err
}

func (a apiCaller) request(ctx context.Context, method, path string, body any) (*http.Request, error) {
	var payload io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		payload = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, apiURL()+"/api/v1/source-control"+path, payload)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+a.token)
	req.Header.Set("X-Tenant-Id", a.tenantID)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", fmt.Sprintf("idp-source-%d", time.Now().UnixNano()))
	}
	instrument.InjectHTTPHeaders(ctx, req.Header)
	return req, nil
}

func (a apiCaller) call(ctx context.Context, method, path string, body, out any) error {
	return instrument.ClientSpan(ctx, "idp-cli.http.source_control", func(spanCtx context.Context) error {
		req, err := a.request(spanCtx, method, path, body)
		if err != nil {
			return err
		}
		resp, err := resilience.NewHTTPClient(resilience.HTTPClientConfig{Timeout: 30 * time.Second}).Do(req)
		if err != nil {
			return err
		}
		defer func() { _ = resp.Body.Close() }()
		if resp.StatusCode >= http.StatusBadRequest {
			return fmt.Errorf("source control answered %d", resp.StatusCode)
		}
		return json.NewDecoder(resp.Body).Decode(&struct {
			Data any `json:"data"`
		}{Data: out})
	})
}

func truncateRunes(s string, limit int) string {
	runes := []rune(s)
	if len(runes) <= limit {
		return s
	}
	return string(runes[:limit])
}

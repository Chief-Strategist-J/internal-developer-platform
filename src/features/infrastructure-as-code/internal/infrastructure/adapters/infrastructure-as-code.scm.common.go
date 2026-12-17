/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INFRASTRUCTURE AS CODE SCM COMMON TRANSPORT (V.3 role 11, I-146)

1. Purpose:
   - Shared layout, deterministic file path, commit message and resilient JSON transport used by the GitHub and GitLab SCMPort adapters; the target (repository, branch, token) is per tenant and arrives from the resolved connection.
2. Invariants:
   - The file path derives only from run data: root/tenant/stack/file name; the commit message carries the idempotency key as a trailer line.
   - Reads are retried by the shared resilience executor; writes never are. Upstream bodies are never echoed.
   - Zero inline comments below this header.
*/

package adapters

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"

	"internal-developer-platform/src/features/infrastructure-as-code/internal/contracts"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/shared/kernel"
)

const (
	scmBodyLimit    = 4 << 20
	scmHistoryLimit = 100
	scmKeyTrailer   = "Idempotency-Key: "
	scmMessageForm  = "iac %s %s run %s\n\n%s%s"
)

type SCMLayout struct {
	RootPath string
	FileName string
}

type scmTransport struct {
	target contracts.SCMTarget
	layout SCMLayout
	client *http.Client
	exec   *resilience.ResilienceExecutor
}

func newSCMTransport(target contracts.SCMTarget, layout SCMLayout, exec *resilience.ResilienceExecutor) scmTransport {
	target.BaseURL = strings.TrimRight(target.BaseURL, "/")
	return scmTransport{
		target: target, layout: layout, exec: exec,
		client: resilience.NewHTTPClient(resilience.HTTPClientConfig{BlockRedirects: true}),
	}
}

func (t scmTransport) filePath(run contracts.Run) string {
	return path.Join(t.layout.RootPath, run.TenantID, run.StackKey, t.layout.FileName)
}

func scmMessage(run contracts.Run, key string) string {
	return fmt.Sprintf(scmMessageForm, run.Operation, run.StackKey, run.PublicID, scmKeyTrailer, key)
}

func scmHasKey(message, key string) bool {
	for _, line := range strings.Split(message, "\n") {
		if strings.TrimSpace(line) == scmKeyTrailer+key {
			return true
		}
	}
	return false
}

func escapeSegments(p string) string {
	parts := strings.Split(p, "/")
	for i, part := range parts {
		parts[i] = url.PathEscape(part)
	}
	return strings.Join(parts, "/")
}

func (t scmTransport) call(ctx context.Context, method, target string, headers map[string]string, in, out any) (int, error) {
	var raw []byte
	if in != nil {
		var err error
		if raw, err = json.Marshal(in); err != nil {
			return 0, &kernel.PortError{Kind: kernel.PortErrorInternal, Message: "encode scm request", Cause: err}
		}
	}
	status := 0
	err := t.exec.Execute(ctx, method == http.MethodGet, func(callCtx context.Context) error {
		var err error
		status, err = t.roundTrip(callCtx, method, target, headers, raw, out)
		return err
	})
	return status, err
}

func (t scmTransport) roundTrip(ctx context.Context, method, target string, headers map[string]string, raw []byte, out any) (int, error) {
	req, err := http.NewRequestWithContext(ctx, method, target, bytes.NewReader(raw))
	if err != nil {
		return 0, unavailable("build scm request", err)
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := t.client.Do(req)
	if err != nil {
		return 0, unavailable("scm unreachable", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, scmBodyLimit))
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return resp.StatusCode, nil
	case resp.StatusCode >= http.StatusInternalServerError || resp.StatusCode == http.StatusTooManyRequests:
		return resp.StatusCode, unavailable("scm unavailable", nil)
	case resp.StatusCode >= http.StatusBadRequest:
		return resp.StatusCode, &kernel.PortError{Kind: kernel.PortErrorRejected, Message: "scm rejected the request"}
	}
	if out == nil {
		return resp.StatusCode, nil
	}
	if err := json.Unmarshal(body, out); err != nil {
		return resp.StatusCode, &kernel.PortError{Kind: kernel.PortErrorInternal, Message: "decode scm response", Cause: err}
	}
	return resp.StatusCode, nil
}

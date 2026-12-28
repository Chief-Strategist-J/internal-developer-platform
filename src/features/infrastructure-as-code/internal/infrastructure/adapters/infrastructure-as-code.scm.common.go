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

	"go.opentelemetry.io/otel/attribute"
	"internal-developer-platform/src/features/infrastructure-as-code/internal/contracts"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/observability/instrument"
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

type scmRequest struct {
	method  string
	target  string
	headers map[string]string
	in      any
	out     any
}

func (t scmTransport) call(ctx context.Context, r scmRequest) (int, error) {
	if err := validateOutboundHTTPURL(r.target); err != nil {
		return 0, err
	}
	var raw []byte
	if r.in != nil {
		var err error
		if raw, err = json.Marshal(r.in); err != nil {
			return 0, &kernel.PortError{Kind: kernel.PortErrorInternal, Message: "encode scm request", Cause: err}
		}
	}
	status := 0
	err := instrument.ClientSpan(ctx, r.method+" "+contracts.PeerSCM, func(ctx context.Context) error {
		return t.exec.Execute(ctx, r.method == http.MethodGet, func(callCtx context.Context) error {
			var err error
			status, err = t.roundTrip(callCtx, r, raw)
			return err
		})
	}, attribute.String(contracts.AttrPeerService, contracts.PeerSCM))
	return status, err
}

func (t scmTransport) roundTrip(ctx context.Context, r scmRequest, raw []byte) (int, error) {
	req, err := http.NewRequestWithContext(ctx, r.method, r.target, bytes.NewReader(raw))
	if err != nil {
		return 0, unavailable("build scm request", err)
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range r.headers {
		req.Header.Set(k, v)
	}
	instrument.InjectHTTPHeaders(ctx, req.Header)
	resp, err := t.client.Do(req)
	if err != nil {
		return 0, unavailable("scm unreachable", instrument.FromExternal(err))
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, scmBodyLimit))
	if err != nil {
		return resp.StatusCode, unavailable("scm response unreadable", instrument.FromExternal(err))
	}
	return decodeSCMResponse(resp.StatusCode, body, r.out)
}

func decodeSCMResponse(status int, body []byte, out any) (int, error) {
	switch {
	case status == http.StatusNotFound:
		return status, nil
	case status >= http.StatusInternalServerError || status == http.StatusTooManyRequests:
		return status, unavailable("scm unavailable", nil)
	case status >= http.StatusBadRequest:
		return status, &kernel.PortError{Kind: kernel.PortErrorRejected, Message: "scm rejected the request"}
	}
	if out == nil {
		return status, nil
	}
	if err := json.Unmarshal(body, out); err != nil {
		return status, &kernel.PortError{Kind: kernel.PortErrorInternal, Message: "decode scm response", Cause: instrument.FromExternal(err)}
	}
	return status, nil
}

/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DOCKER ENGINE HTTP ADAPTER (V.3 role 11)

 1. Role:
    - Implements the transport of DockerEnginePort over the Docker Engine HTTP API using net/http only: unix socket or TCP with TLS (client certificate from the resolved credential bundle).
 2. Invariants:
    - One short-lived http.Client per call, addressed by the DockerTarget; nothing is shared between tenants or hosts.
    - Responses are size-bounded (MaxResponseBytes); engine error text is never relayed, only the mapped status.
    - Deadlines come from the caller context; the client timeout is only the outer bound derived from the tenant's resolved settings carried on the DockerTarget; zero inline comments below this header.
*/
package adapters

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/domain/rules"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

const (
	engineSchemeHTTP    = "http"
	engineSchemeHTTPS   = "https"
	engineHeaderCT      = "Content-Type"
	engineContentJSON   = "application/json"
	engineBadCertSubstr = "bad certificate"
)

type DockerEngineAdapter struct {
	params contracts.DockerParams
}

func NewDockerEngineAdapter(params contracts.DockerParams) *DockerEngineAdapter {
	return &DockerEngineAdapter{params: params}
}

type engineStatusError struct {
	Status int
}

func (e *engineStatusError) Error() string { return http.StatusText(e.Status) }

func dockerTLSConfig(bundle, serverName string) (*tls.Config, error) {
	cfg := &tls.Config{MinVersion: tls.VersionTLS12, ServerName: serverName}
	if bundle == "" {
		return cfg, nil
	}
	cert, err := tls.X509KeyPair([]byte(bundle), []byte(bundle))
	if err != nil {
		return nil, sharedErrors.NewRuleViolationError("DOCKER_CREDENTIAL_INVALID", "credential is not a PEM client certificate and private key bundle")
	}
	cfg.Certificates = []tls.Certificate{cert}
	return cfg, nil
}

func (a *DockerEngineAdapter) client(t contracts.DockerTarget) (*http.Client, string, error) {
	scheme, target := rules.DockerEndpointNetAddr(t.Address)
	transport := &http.Transport{DisableKeepAlives: true}
	var base string
	switch {
	case t.Type == contracts.DockerEndpointUnixSocket && scheme == contracts.DockerSchemeUnix && target != "":
		transport.DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, contracts.DockerSchemeUnix, target)
		}
		base = engineSchemeHTTP + "://" + contracts.DockerUnixURLHost
	case t.Type == contracts.DockerEndpointTCPTLS && scheme == contracts.DockerSchemeTCP && target != "":
		host, _, _ := net.SplitHostPort(target)
		cfg, err := dockerTLSConfig(t.TLSBundle, host)
		if err != nil {
			return nil, "", err
		}
		transport.TLSClientConfig = cfg
		base = engineSchemeHTTPS + "://" + target
	default:
		return nil, "", sharedErrors.NewRuleViolationError("DOCKER_ENDPOINT_TYPE_UNSUPPORTED", "docker host endpoint type or address is not supported")
	}
	return resilience.NewHTTPClient(resilience.HTTPClientConfig{
		Timeout:        t.Settings.RequestTimeout() + t.Settings.PullTimeout(),
		BlockRedirects: true,
		Transport:      transport,
	}), base + "/" + contracts.DockerAPIVersionPrefix + strings.TrimPrefix(a.params.EngineAPIVersion, contracts.DockerAPIVersionPrefix), nil
}

type engineRequest struct {
	target contracts.DockerTarget
	method string
	path   string
	query  url.Values
	in     any
	out    any
}

func buildEngineRequest(ctx context.Context, base string, r engineRequest) (*http.Request, error) {
	var body io.Reader
	if r.in != nil {
		raw, err := json.Marshal(r.in)
		if err != nil {
			return nil, sharedErrors.NewInternalError("docker request could not be encoded")
		}
		body = bytes.NewReader(raw)
	}
	target := base + r.path
	if len(r.query) > 0 {
		target += "?" + r.query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, r.method, target, body)
	if err != nil {
		return nil, sharedErrors.NewInternalError("docker request could not be built")
	}
	if r.in != nil {
		req.Header.Set(engineHeaderCT, engineContentJSON)
	}
	return req, nil
}

func (a *DockerEngineAdapter) send(ctx context.Context, r engineRequest) (*http.Response, error) {
	hc, base, err := a.client(r.target)
	if err != nil {
		return nil, err
	}
	req, err := buildEngineRequest(ctx, base, r)
	if err != nil {
		return nil, err
	}
	resp, err := hc.Do(req)
	if err != nil {
		hc.CloseIdleConnections()
		return nil, err
	}
	if resp.StatusCode >= http.StatusBadRequest {
		_ = resp.Body.Close()
		return nil, &engineStatusError{Status: resp.StatusCode}
	}
	return resp, nil
}

func (a *DockerEngineAdapter) doRaw(ctx context.Context, r engineRequest) error {
	return instrument.ClientSpan(ctx, contracts.SpanDockerEngine, func(c context.Context) error {
		resp, err := a.send(c, r)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if r.out == nil {
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, a.params.MaxResponseBytes))
			return nil
		}
		if err = json.NewDecoder(io.LimitReader(resp.Body, a.params.MaxResponseBytes)).Decode(r.out); err != nil {
			return sharedErrors.NewDownstreamUnavailableError("docker engine returned an unreadable response")
		}
		return nil
	}, attribute.String(contracts.AttrOperation, r.method+" "+r.path), attribute.String(contracts.AttrDockerHostID, r.target.HostID))
}

func (a *DockerEngineAdapter) stream(ctx context.Context, r engineRequest, read func(io.Reader) error) error {
	return instrument.ClientSpan(ctx, contracts.SpanDockerEngine, func(c context.Context) error {
		resp, err := a.send(c, r)
		if err != nil {
			return mapEngineError(err)
		}
		defer resp.Body.Close()
		return read(resp.Body)
	}, attribute.String(contracts.AttrOperation, r.method+" "+r.path), attribute.String(contracts.AttrDockerHostID, r.target.HostID))
}

func (a *DockerEngineAdapter) do(ctx context.Context, r engineRequest) error {
	return mapEngineError(a.doRaw(ctx, r))
}

func mapEngineError(err error) error {
	if err == nil {
		return nil
	}
	var appErr *sharedErrors.ApplicationError
	if errors.As(err, &appErr) {
		return err
	}
	var st *engineStatusError
	if errors.As(err, &st) {
		return mapEngineStatus(st.Status)
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return sharedErrors.NewDeadlineExceededError("docker host did not answer in time")
	}
	if strings.Contains(err.Error(), engineBadCertSubstr) {
		return sharedErrors.NewRuleViolationError("DOCKER_CREDENTIAL_REJECTED", "docker host rejected the client credential")
	}
	return sharedErrors.NewDownstreamUnavailableError("docker host is unreachable")
}

func mapEngineStatus(status int) error {
	switch status {
	case http.StatusNotFound:
		return sharedErrors.NewNotFoundError("docker object was not found on the host")
	case http.StatusConflict:
		return sharedErrors.NewConflictError("docker engine rejected the request because of the current object state")
	case http.StatusBadRequest, http.StatusUnprocessableEntity:
		return sharedErrors.NewValidationError("docker engine rejected the request")
	case http.StatusUnauthorized, http.StatusForbidden:
		return sharedErrors.NewRuleViolationError("DOCKER_CREDENTIAL_REJECTED", "docker host rejected the credential")
	}
	return sharedErrors.NewDownstreamUnavailableError("docker engine failed to process the request")
}

func idPath(kind, id string) string {
	return "/" + kind + "/" + url.PathEscape(id)
}

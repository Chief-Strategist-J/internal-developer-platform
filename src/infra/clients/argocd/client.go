package argocd

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/shared/constants"
	apperrors "internal-developer-platform/src/shared/errors"
)

const defaultMaxResponseBytes int64 = 4 << 20

type ArgoCDClient struct {
	httpClient       *http.Client
	baseURL          string
	authToken        string
	maxResponseBytes int64
	executor         *resilience.ResilienceExecutor
}

func NewArgoCDClient(config ArgoCDClientConfig, resConfig resilience.ResilienceConfig) *ArgoCDClient {
	timeout := config.Timeout
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	maxBytes := config.MaxResponseBytes
	if maxBytes <= 0 {
		maxBytes = defaultMaxResponseBytes
	}
	transport := &http.Transport{
		MaxIdleConns:        100,
		MaxIdleConnsPerHost: 20,
		IdleConnTimeout:     90 * time.Second,
		TLSClientConfig:     &tls.Config{MinVersion: tls.VersionTLS12},
	}

	return &ArgoCDClient{
		httpClient: resilience.NewHTTPClient(resilience.HTTPClientConfig{
			Transport:      transport,
			Timeout:        timeout,
			BlockRedirects: true,
		}),
		baseURL:          strings.TrimRight(config.BaseURL, "/"),
		authToken:        config.AuthToken,
		maxResponseBytes: maxBytes,
		executor:         resilience.NewResilienceExecutor(withArgoKillSwitch(resConfig)),
	}
}

func withArgoKillSwitch(cfg resilience.ResilienceConfig) resilience.ResilienceConfig {
	if cfg.IntegrationID == "" {
		cfg.IntegrationID = "gitops-reconciliation-argocd"
	}
	if cfg.KillSwitchKey == "" {
		cfg.KillSwitchKey = "enable_gitops_argocd_sync"
	}
	return cfg
}

func (c *ArgoCDClient) TriggerSync(ctx context.Context, appName string, revision string, prune bool, dryRun bool) (*ApplicationStatusResponse, error) {
	if appName == "" {
		return nil, apperrors.NewValidationError("appName is required")
	}

	rawBody, idempotencyKey, err := buildSyncPayloadAndKey(appName, revision, prune, dryRun)
	if err != nil {
		return nil, err
	}

	url := fmt.Sprintf("%s"+EndpointApplicationSync, c.baseURL, appName)
	return c.doStatusRequest(ctx, http.MethodPost, url, idempotencyKey, rawBody)
}

func (c *ArgoCDClient) GetApplication(ctx context.Context, appName string) (*ApplicationStatusResponse, error) {
	if appName == "" {
		return nil, apperrors.NewValidationError("appName is required")
	}

	url := fmt.Sprintf("%s"+EndpointApplicationGet, c.baseURL, appName)
	return c.doStatusRequest(ctx, http.MethodGet, url, "", nil)
}

func (c *ArgoCDClient) ListApplications(ctx context.Context) (*ApplicationList, error) {
	var list ApplicationList
	err := c.executor.Execute(ctx, true, func(opCtx context.Context) error {
		req, reqErr := c.newRequest(opCtx, http.MethodGet, c.baseURL+EndpointApplicationList, "", nil)
		if reqErr != nil {
			return reqErr
		}
		return c.executeAndDecode(req, &list, false)
	})
	if err != nil {
		return nil, err
	}
	return &list, nil
}

func (c *ArgoCDClient) RefreshApplication(ctx context.Context, appName string) error {
	if appName == "" {
		return apperrors.NewValidationError("appName is required")
	}
	url := fmt.Sprintf("%s"+EndpointApplicationGet+queryRefresh, c.baseURL, appName)
	_, err := c.doStatusRequest(ctx, http.MethodGet, url, "", nil)
	return err
}

func buildSyncPayloadAndKey(appName string, revision string, prune bool, dryRun bool) ([]byte, string, error) {
	payload := SyncRequestPayload{
		Revision: revision,
		Prune:    prune,
		DryRun:   dryRun,
	}

	rawBody, err := json.Marshal(payload)
	if err != nil {
		return nil, "", apperrors.NewValidationError("failed to serialize sync request payload: " + err.Error())
	}

	h := sha256.New()
	h.Write([]byte(appName + ":" + revision + fmt.Sprintf(":%t:%t", prune, dryRun)))
	return rawBody, hex.EncodeToString(h.Sum(nil)), nil
}

func (c *ArgoCDClient) doStatusRequest(ctx context.Context, method string, url string, idempotencyKey string, rawBody []byte) (*ApplicationStatusResponse, error) {
	var statusResp ApplicationStatusResponse
	execErr := c.executor.Execute(ctx, method == http.MethodGet, func(opCtx context.Context) error {
		req, reqErr := c.newRequest(opCtx, method, url, idempotencyKey, rawBody)
		if reqErr != nil {
			return reqErr
		}
		return c.executeAndDecode(req, &statusResp, rawBody != nil)
	})

	if execErr != nil {
		return nil, execErr
	}
	return &statusResp, nil
}

func (c *ArgoCDClient) newRequest(ctx context.Context, method string, url string, idempotencyKey string, rawBody []byte) (*http.Request, error) {
	var bodyReader io.Reader
	if rawBody != nil {
		bodyReader = bytes.NewReader(rawBody)
	}

	req, reqErr := http.NewRequestWithContext(ctx, method, url, bodyReader)
	if reqErr != nil {
		return nil, apperrors.NewConflictError("failed to construct http request: " + reqErr.Error())
	}

	c.attachHeaders(req, idempotencyKey)
	return req, nil
}

func (c *ArgoCDClient) readBoundedBody(body io.Reader) ([]byte, error) {
	limit := c.maxResponseBytes
	if limit <= 0 {
		limit = defaultMaxResponseBytes
	}
	raw, err := io.ReadAll(io.LimitReader(body, limit+1))
	if err != nil {
		return nil, apperrors.NewDownstreamUnavailableError("failed to read response body: " + err.Error())
	}
	if int64(len(raw)) > limit {
		return nil, apperrors.NewDownstreamUnavailableError("argocd response exceeded size limit")
	}
	return raw, nil
}

func (c *ArgoCDClient) executeAndDecode(req *http.Request, out any, allowEmpty bool) error {
	resp, respErr := c.httpClient.Do(req)
	if respErr != nil {
		return apperrors.NewDownstreamUnavailableError("argocd api network failure: " + respErr.Error())
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return c.mapHTTPError(resp)
	}

	bodyBytes, readErr := c.readBoundedBody(resp.Body)
	if readErr != nil {
		return readErr
	}

	if allowEmpty && len(bodyBytes) == 0 {
		return nil
	}

	if parseErr := json.Unmarshal(bodyBytes, out); parseErr != nil {
		return apperrors.NewDownstreamUnavailableError("failed to parse argocd response: " + parseErr.Error())
	}
	return nil
}

func (c *ArgoCDClient) attachHeaders(req *http.Request, idempotencyKey string) {
	req.Header.Set(constants.HeaderContentType, constants.ContentTypeJSON)
	req.Header.Set(constants.HeaderAccept, constants.ContentTypeJSON)
	if c.authToken != "" {
		req.Header.Set(constants.HeaderAuthorization, "Bearer "+c.authToken)
	}
	if idempotencyKey != "" {
		req.Header.Set(constants.HeaderXIdempotencyKey, idempotencyKey)
	}
}

func (c *ArgoCDClient) mapHTTPError(resp *http.Response) error {
	body, _ := c.readBoundedBody(resp.Body)
	msg := fmt.Sprintf("argocd api error HTTP %d: %s", resp.StatusCode, string(body))

	switch resp.StatusCode {
	case http.StatusNotFound:
		return apperrors.NewNotFoundError(msg)
	case http.StatusConflict:
		return apperrors.NewConflictError(msg)
	case http.StatusUnauthorized:
		return apperrors.NewUnauthorizedError(msg)
	case http.StatusForbidden:
		return apperrors.NewForbiddenError(msg)
	case http.StatusTooManyRequests:
		return apperrors.NewDownstreamRateLimitedError(msg)
	case http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return apperrors.NewDownstreamUnavailableError(msg)
	default:
		return apperrors.NewDownstreamUnavailableError(msg)
	}
}

func (c *ArgoCDClient) Resilience() *resilience.ResilienceExecutor {
	return c.executor
}

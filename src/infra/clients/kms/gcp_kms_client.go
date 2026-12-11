package kms

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"

	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/constants"
	apperrors "internal-developer-platform/src/shared/errors"
)

const (
	gcpKMSScope       = "https://www.googleapis.com/auth/cloudkms"
	gcpOpEncrypt      = "encrypt"
	gcpOpDecrypt      = "decrypt"
	gcpSpanPrefix     = "kms.gcp."
	gcpAttrOperation  = "kms.operation"
	gcpAPIVersionPath = "/v1/"
)

type GCPKMSConfig struct {
	BaseURL          string
	RequestTimeout   time.Duration
	MaxResponseBytes int64
	Resilience       resilience.ResilienceConfig
}

type GCPKMSClient struct {
	httpClient *http.Client
	tokens     oauth2.TokenSource
	executor   *resilience.ResilienceExecutor
	baseURL    string
	timeout    time.Duration
	maxBody    int64
}

type gcpEncryptRequest struct {
	Plaintext []byte `json:"plaintext"`
}

type gcpEncryptResponse struct {
	Ciphertext []byte `json:"ciphertext"`
}

type gcpDecryptRequest struct {
	Ciphertext []byte `json:"ciphertext"`
}

type gcpDecryptResponse struct {
	Plaintext []byte `json:"plaintext"`
}

func NewGCPTokenSource(ctx context.Context) (oauth2.TokenSource, error) {
	ts, err := google.DefaultTokenSource(ctx, gcpKMSScope)
	if err != nil {
		return nil, apperrors.NewDownstreamUnavailableError("kms gcp credential source unavailable")
	}
	return ts, nil
}

func NewGCPKMSClient(cfg GCPKMSConfig, tokens oauth2.TokenSource) (*GCPKMSClient, error) {
	if strings.TrimSpace(cfg.BaseURL) == "" || cfg.RequestTimeout <= 0 || cfg.MaxResponseBytes <= 0 || tokens == nil {
		return nil, apperrors.NewValidationError("kms gcp client requires base url, request timeout, max response bytes and token source")
	}
	return &GCPKMSClient{
		httpClient: resilience.NewHTTPClient(resilience.HTTPClientConfig{Timeout: cfg.RequestTimeout, BlockRedirects: true}),
		tokens:     tokens,
		executor:   resilience.NewResilienceExecutor(cfg.Resilience),
		baseURL:    strings.TrimRight(cfg.BaseURL, "/"),
		timeout:    cfg.RequestTimeout,
		maxBody:    cfg.MaxResponseBytes,
	}, nil
}

func (c *GCPKMSClient) Encrypt(ctx context.Context, keyURI string, plaintext []byte) ([]byte, error) {
	body, err := json.Marshal(gcpEncryptRequest{Plaintext: plaintext})
	if err != nil {
		return nil, apperrors.NewInternalError("kms encrypt request encoding failed")
	}
	defer Zeroize(body)
	var out gcpEncryptResponse
	if err := c.call(ctx, keyURI, gcpOpEncrypt, body, &out); err != nil {
		return nil, err
	}
	return out.Ciphertext, nil
}

func (c *GCPKMSClient) Decrypt(ctx context.Context, keyURI string, ciphertext []byte) ([]byte, error) {
	body, err := json.Marshal(gcpDecryptRequest{Ciphertext: ciphertext})
	if err != nil {
		return nil, apperrors.NewInternalError("kms decrypt request encoding failed")
	}
	var out gcpDecryptResponse
	if err := c.call(ctx, keyURI, gcpOpDecrypt, body, &out); err != nil {
		return nil, err
	}
	return out.Plaintext, nil
}

func (c *GCPKMSClient) call(ctx context.Context, keyURI string, op string, body []byte, out any) error {
	if err := validateGCPKeyURI(keyURI); err != nil {
		return err
	}
	return instrument.ClientSpan(ctx, gcpSpanPrefix+op, func(spanCtx context.Context) error {
		return c.executor.Execute(spanCtx, true, func(attemptCtx context.Context) error {
			return c.do(attemptCtx, keyURI, op, body, out)
		})
	}, attribute.String(gcpAttrOperation, op))
}

func validateGCPKeyURI(keyURI string) error {
	if keyURI == "" || strings.HasPrefix(keyURI, "/") || strings.ContainsAny(keyURI, "?#\\ ") || strings.Contains(keyURI, "..") {
		return apperrors.NewValidationError("kms key uri is invalid")
	}
	return nil
}

func (c *GCPKMSClient) do(ctx context.Context, keyURI string, op string, body []byte, out any) error {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	req, err := c.newRequest(ctx, keyURI, op, body)
	if err != nil {
		return err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return apperrors.NewDownstreamUnavailableError("kms api network failure")
	}
	defer resp.Body.Close()
	return c.decodeResponse(resp, out)
}

func (c *GCPKMSClient) newRequest(ctx context.Context, keyURI string, op string, body []byte) (*http.Request, error) {
	tok, err := c.tokens.Token()
	if err != nil || tok == nil || tok.AccessToken == "" {
		return nil, apperrors.NewUnauthorizedError("kms gcp credential acquisition failed")
	}
	target := c.baseURL + gcpAPIVersionPath + keyURI + ":" + op
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, bytes.NewReader(body))
	if err != nil {
		return nil, apperrors.NewInternalError("kms request construction failed")
	}
	req.Header.Set(constants.HeaderContentType, constants.ContentTypeJSON)
	req.Header.Set(constants.HeaderAccept, constants.ContentTypeJSON)
	req.Header.Set(constants.HeaderAuthorization, "Bearer "+tok.AccessToken)
	return req, nil
}

func (c *GCPKMSClient) decodeResponse(resp *http.Response, out any) error {
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return mapGCPStatus(resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, c.maxBody+1))
	defer Zeroize(raw)
	if err != nil || int64(len(raw)) > c.maxBody {
		return apperrors.NewDownstreamUnavailableError("kms api response unreadable or oversized")
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return apperrors.NewDownstreamUnavailableError("kms api response malformed")
	}
	return nil
}

func mapGCPStatus(status int) error {
	msg := "kms api error HTTP " + http.StatusText(status)
	switch status {
	case http.StatusBadRequest:
		return apperrors.NewValidationError(msg)
	case http.StatusNotFound:
		return apperrors.NewNotFoundError(msg)
	case http.StatusUnauthorized:
		return apperrors.NewUnauthorizedError(msg)
	case http.StatusForbidden:
		return apperrors.NewForbiddenError(msg)
	case http.StatusTooManyRequests:
		return apperrors.NewDownstreamRateLimitedError(msg)
	default:
		return apperrors.NewDownstreamUnavailableError(msg)
	}
}

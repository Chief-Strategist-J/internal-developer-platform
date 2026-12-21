/*
ALGORITHM & ARCHITECTURE BLUEPRINT: S3-COMPATIBLE FORENSIC STORE ADAPTER (V.3 role 11, I-03, I-146, OB v4.0, RB-10)

1. Purpose:
   - Implements ForensicStorePort for any S3-compatible object store (MinIO or S3) with AWS Signature V4 over the
     standard library, so no cloud SDK is linked. Objects are written under a tenant-scoped key (D-RB-QUARANTINE).
2. Invariants:
   - Path-style addressing: {endpoint}/{bucket}/{key}; credentials come from config and never reach logs or spans.
   - The object key is built and validated by contracts.ForensicObjectKey before it reaches this adapter.
   - Outbound HTTP uses resilience.NewHTTPClient with redirects blocked.
   - Zero inline comments below this header.
*/

package adapters

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strings"
	"time"

	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/observability/instrument"
	sharederrors "internal-developer-platform/src/shared/errors"
)

const (
	s3Scheme        = "s3://"
	s3SignedHeaders = "host;x-amz-content-sha256;x-amz-date"
	s3Algorithm     = "AWS4-HMAC-SHA256"
	s3Service       = "s3"
	s3Terminator    = "aws4_request"
	s3DateLayout    = "20060102T150405Z"
	s3DayLayout     = "20060102"
)

type ForensicStoreSettings struct {
	Endpoint  string
	Bucket    string
	Region    string
	AccessKey string
	SecretKey string
	Token     string
	Timeout   time.Duration
}

type S3ForensicStoreAdapter struct {
	s        ForensicStoreSettings
	client   *http.Client
	executor *resilience.ResilienceExecutor
	now      func() time.Time
}

func NewS3ForensicStoreAdapter(s ForensicStoreSettings) *S3ForensicStoreAdapter {
	s.Endpoint = strings.TrimRight(s.Endpoint, "/")
	return &S3ForensicStoreAdapter{
		s: s, now: time.Now,
		client:   resilience.NewHTTPClient(resilience.HTTPClientConfig{Timeout: s.Timeout, BlockRedirects: true}),
		executor: newAdapterExecutor("automated-rollback-forensic-store"),
	}
}

func (a *S3ForensicStoreAdapter) PutObject(ctx context.Context, _, key string, body []byte) (string, error) {
	start := time.Now()
	ref, err := instrument.ClientSpanResult(ctx, "PUT s3 forensic_object", func(cctx context.Context) (string, error) {
		if uErr := validateOutboundURL(a.s.Endpoint); uErr != nil {
			return "", uErr
		}
		err := a.executor.Execute(cctx, true, func(execCtx context.Context) error {
			req, reqErr := http.NewRequestWithContext(execCtx, http.MethodPut, a.s.Endpoint+"/"+a.s.Bucket+"/"+key, bytes.NewReader(body))
			if reqErr != nil {
				return instrument.FromExternal(reqErr)
			}
			a.sign(req, body, a.now())
			instrument.InjectHTTPHeaders(execCtx, req.Header)
			return executeStorePut(a.client, req)
		})
		if err != nil {
			return "", err
		}
		return s3Scheme + a.s.Bucket + "/" + key, nil
	})
	return ref, recordCPMetric("automated-rollback-forensic-store", "put_object_s3", start, err)
}

func (a *S3ForensicStoreAdapter) sign(req *http.Request, body []byte, t time.Time) {
	payload := sha256.Sum256(body)
	payloadHash := hex.EncodeToString(payload[:])
	amzDate := t.UTC().Format(s3DateLayout)
	req.Header.Set("x-amz-date", amzDate)
	req.Header.Set("x-amz-content-sha256", payloadHash)
	canonical := strings.Join([]string{
		req.Method, req.URL.EscapedPath(), "",
		"host:" + req.URL.Host, "x-amz-content-sha256:" + payloadHash, "x-amz-date:" + amzDate, "",
		s3SignedHeaders, payloadHash,
	}, "\n")
	scope := strings.Join([]string{t.UTC().Format(s3DayLayout), a.s.Region, s3Service, s3Terminator}, "/")
	digest := sha256.Sum256([]byte(canonical))
	toSign := strings.Join([]string{s3Algorithm, amzDate, scope, hex.EncodeToString(digest[:])}, "\n")
	signature := hex.EncodeToString(hmacSHA256(a.signingKey(t), toSign))
	req.Header.Set("Authorization", s3Algorithm+" Credential="+a.s.AccessKey+"/"+scope+", SignedHeaders="+s3SignedHeaders+", Signature="+signature)
}

func (a *S3ForensicStoreAdapter) signingKey(t time.Time) []byte {
	key := hmacSHA256([]byte("AWS4"+a.s.SecretKey), t.UTC().Format(s3DayLayout))
	for _, part := range []string{a.s.Region, s3Service, s3Terminator} {
		key = hmacSHA256(key, part)
	}
	return key
}

func hmacSHA256(key []byte, data string) []byte {
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte(data))
	return mac.Sum(nil)
}

func executeStorePut(client *http.Client, req *http.Request) error {
	resp, err := client.Do(req)
	if err != nil {
		return instrument.FromExternal(sharederrors.NewDownstreamUnavailableError("forensic store request failed"))
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return instrument.NewError("unavailable", "forensic store returned a non-2xx status")
	}
	return nil
}

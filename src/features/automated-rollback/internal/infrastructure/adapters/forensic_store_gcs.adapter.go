/*
ALGORITHM & ARCHITECTURE BLUEPRINT: GCS FORENSIC STORE ADAPTER (V.3 role 11, I-03, I-146, OB v4.0, RB-10)

1. Purpose:
   - Implements ForensicStorePort for Google Cloud Storage over its JSON upload API, the second adapter of the port
     next to the S3-compatible one; the backend is chosen by config (D-RB-QUARANTINE).
2. Invariants:
   - The OAuth access token comes from config (cfg.gcp.oauth_access_token) and never reaches logs or spans.
   - The object name is built and validated by contracts.ForensicObjectKey and query-escaped here.
   - Outbound HTTP uses resilience.NewHTTPClient with redirects blocked.
   - Zero inline comments below this header.
*/

package adapters

import (
	"bytes"
	"context"
	"net/http"
	"net/url"
	"strings"
	"time"

	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/observability/instrument"
)

const (
	gcsScheme     = "gs://"
	gcsUploadPath = "/upload/storage/v1/b/"
	gcsObjectPath = "/o"
)

type GCSForensicStoreAdapter struct {
	s        ForensicStoreSettings
	client   *http.Client
	executor *resilience.ResilienceExecutor
}

func NewGCSForensicStoreAdapter(s ForensicStoreSettings) *GCSForensicStoreAdapter {
	s.Endpoint = strings.TrimRight(s.Endpoint, "/")
	return &GCSForensicStoreAdapter{
		s:        s,
		client:   resilience.NewHTTPClient(resilience.HTTPClientConfig{Timeout: s.Timeout, BlockRedirects: true}),
		executor: newAdapterExecutor("automated-rollback-forensic-store"),
	}
}

func (a *GCSForensicStoreAdapter) PutObject(ctx context.Context, _, key string, body []byte) (string, error) {
	start := time.Now()
	ref, err := instrument.ClientSpanResult(ctx, "POST gcs forensic_object", func(cctx context.Context) (string, error) {
		if uErr := validateOutboundURL(a.s.Endpoint); uErr != nil {
			return "", uErr
		}
		query := url.Values{"uploadType": {"media"}, "name": {key}}
		target := a.s.Endpoint + gcsUploadPath + url.PathEscape(a.s.Bucket) + gcsObjectPath + "?" + query.Encode()
		err := a.executor.Execute(cctx, true, func(execCtx context.Context) error {
			req, reqErr := http.NewRequestWithContext(execCtx, http.MethodPost, target, bytes.NewReader(body))
			if reqErr != nil {
				return instrument.FromExternal(reqErr)
			}
			req.Header.Set("Authorization", "Bearer "+a.s.Token)
			req.Header.Set("Content-Type", "application/octet-stream")
			instrument.InjectHTTPHeaders(execCtx, req.Header)
			return executeStorePut(a.client, req)
		})
		if err != nil {
			return "", err
		}
		return gcsScheme + a.s.Bucket + "/" + key, nil
	})
	return ref, recordCPMetric("automated-rollback-forensic-store", "put_object_gcs", start, err)
}

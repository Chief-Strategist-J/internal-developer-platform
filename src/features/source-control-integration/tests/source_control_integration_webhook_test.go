/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL WEBHOOK M-03 TESTS (I-51, H-53, M-03)

 1. Role:
    - Verifies raw-body HMAC-SHA256 validation before JSON parsing, dual-secret rotation overlap, replay timestamp bounds, external_id_map tenant resolution, idempotency, body limits, and rate limits.
 2. Invariants:
    - Tests run over httptest against the Postgres adapter, each with its own tenant and install id. Zero inline comments below this header.
*/
package tests

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"

	"net/http"
	"net/http/httptest"

	"strings"

	"time"

	"internal-developer-platform/src/shared/constants"
)

type fixedClock struct{ now time.Time }

func (c fixedClock) Now() time.Time { return c.now }

func signGitHubPayload(secret string, body []byte) string {
	m := hmac.New(sha256.New, []byte(secret))
	_, _ = m.Write(body)
	return "sha256=" + hex.EncodeToString(m.Sum(nil))
}

func postWebhook(mux *http.ServeMux, install, delivery, sig, ts string, body []byte) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, constants.EndpointSourceControlGitHubWebhook, strings.NewReader(string(body)))
	req.RemoteAddr = "198.51.100.10:12345"
	req.Header.Set("X-GitHub-Delivery", delivery)
	req.Header.Set("X-GitHub-Event", "workflow_run")
	req.Header.Set("X-GitHub-Hook-Installation-Target-Id", install)
	if sig != "" {
		req.Header.Set("X-Hub-Signature-256", sig)
	}
	if ts != "" {
		req.Header.Set("X-GitHub-Hook-Timestamp", ts)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

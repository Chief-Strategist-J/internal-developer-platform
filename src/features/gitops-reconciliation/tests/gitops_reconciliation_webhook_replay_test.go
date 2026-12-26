package tests

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	restv1 "internal-developer-platform/src/features/gitops-reconciliation/internal/api/rest/v1"
	"internal-developer-platform/src/features/gitops-reconciliation/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/gitops-reconciliation/internal/service"

	"github.com/stretchr/testify/require"
)

func TestWebhookReplayWithNewTenantAndDeliveryHeadersIsRejected(t *testing.T) {
	db := openDatabase(t)
	secret := unique("secret")
	handler := restv1.NewGitOpsReconciliationHandlerWithSecret(service.NewGitOpsReconciliationService(
		adapters.NewPostgresGitOpsRepositoryAdapter(db), adapters.NewUnconfiguredArgoCDAdapter()), secret)
	body := fmt.Sprintf(`{"repositoryUrl":"https://github.com/org/app.git","branch":"main","commitSha":"%s"}`, unique("sha"))
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(body))
	signature := "sha256=" + hex.EncodeToString(mac.Sum(nil))

	send := func() int {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/gitops", strings.NewReader(body))
		req.Header.Set("X-Hub-Signature-256", signature)
		req.Header.Set("X-Hub-Timestamp", strconv.FormatInt(time.Now().Unix(), 10))
		req.Header.Set("X-Tenant-Id", unique("tenant"))
		req.Header.Set("X-GitOps-Delivery", unique("delivery"))
		rec := httptest.NewRecorder()
		handler.HandleWebhook(rec, req)
		return rec.Code
	}

	require.Equal(t, http.StatusAccepted, send())
	require.Equal(t, http.StatusConflict, send())
}

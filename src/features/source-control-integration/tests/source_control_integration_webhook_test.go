/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL WEBHOOK M-03 TESTS (I-51, H-53, M-03)

 1. Role:
    - Verifies raw-body HMAC-SHA256 validation before JSON parsing, dual-secret rotation overlap, replay timestamp bounds, external_id_map tenant resolution, idempotency, body limits, and rate limits.
 2. Invariants:
    - Tests run over httptest against the Postgres adapter, each with its own tenant and install id. Zero inline comments below this header.
*/
package tests

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	restv1 "internal-developer-platform/src/features/source-control-integration/internal/api/rest/v1"
	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
	"internal-developer-platform/src/features/source-control-integration/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/source-control-integration/internal/infrastructure/lifecycle"
	"internal-developer-platform/src/features/source-control-integration/internal/service"
	"internal-developer-platform/src/shared/constants"
)

type recordingNotifier struct {
	tenant string
	events []contracts.WebhookEvent
	err    error
}

func (n *recordingNotifier) Notify(_ context.Context, tenantID string, ev contracts.WebhookEvent) error {
	if n.err != nil {
		return n.err
	}
	if tenantID == n.tenant {
		n.events = append(n.events, ev)
	}
	return nil
}

type fixedClock struct{ now time.Time }

func (c fixedClock) Now() time.Time { return c.now }

type webhookFixture struct {
	mux      *http.ServeMux
	repo     *adapters.PostgresAdapter
	tenant   string
	connPub  string
	install  string
	secrets  *memSecretStore
	svc      *service.SourceControlService
	notifier *recordingNotifier
	now      time.Time
}

func newWebhookFixture(t *testing.T, rpm int, maxBody int) webhookFixture {
	t.Helper()
	now := time.Unix(1700000000, 0).UTC()
	cfg := fullValidConfig()
	cfg.WebhookRatePerMinute = rpm
	cfg.WebhookMaxBodyBytes = maxBody
	cfg.Providers["github"] = contracts.ProviderSpec{
		Type:                   "github",
		WebhookScheme:          contracts.SchemeHMACPrefixed,
		WebhookSignatureHeader: "X-Hub-Signature-256",
		WebhookDeliveryHeader:  "X-GitHub-Delivery",
		WebhookEventHeader:     "X-GitHub-Event",
	}
	pool := sciOpenReady(t)
	repo := adapters.NewPostgresAdapter(pool)
	secrets := newMemSecretStore()
	tenant := sciUniqueTenant(t, "t")
	install := strconv.FormatInt(time.Now().UnixMicro(), 10)
	notifier := &recordingNotifier{tenant: tenant}
	connPub := seedWebhookState(t, repo, secrets, now, tenant, install)
	svc := service.NewSourceControlService(service.Deps{
		Repo: newSciScopedRepo(pool, tenant), Providers: adapters.NewRegistryAdapter(cfg, nil), Secrets: secrets, Notifier: notifier,
		Guard: adapters.NewNetworkGuard(nil, true), Runtime: contracts.Runtime{IDs: contracts.DefaultRuntime().IDs, Clock: fixedClock{now: now}}, Config: cfg,
	})
	mux := http.NewServeMux()
	restv1.NewSourceControlRouter(restv1.NewSourceControlHandler(svc, cfg), nil, nil).RegisterRoutes(mux)
	return webhookFixture{mux: mux, repo: repo, tenant: tenant, connPub: connPub, install: install, secrets: secrets, svc: svc, notifier: notifier, now: now}
}

func seedWebhookState(t *testing.T, repo *adapters.PostgresAdapter, secrets *memSecretStore, now time.Time, tenant, install string) string {
	t.Helper()
	ctx := context.Background()
	curRef, _ := secrets.Store(ctx, tenant, "wh-cur", contracts.NewCredential("current-secret"))
	prevRef, _ := secrets.Store(ctx, tenant, "wh-prev", contracts.NewCredential("previous-secret"))
	rot := now.Add(-10 * time.Minute)
	connID, connPub := sciNewPrefixed(t, contracts.IDPrefixConnection)
	repoID, repoPub := sciNewPrefixed(t, contracts.IDPrefixRepository)
	extID, _ := sciNewPrefixed(t, contracts.IDPrefixConnection)
	conn := contracts.Connection{ID: connID, PublicID: connPub, TenantID: tenant, Provider: "github", Name: "corp-" + connPub[len(connPub)-8:], BaseURL: "https://api.github.com", AuthScheme: "app", State: contracts.ConnectionActive, Version: 1, CreatedAt: now, UpdatedAt: now}
	repoRec := contracts.Repository{ID: repoID, PublicID: repoPub, TenantID: tenant, ConnectionID: connPub, Owner: "acme", Name: "api", DefaultBranch: "main", BranchPolicy: "pr-only", State: contracts.RepositoryActive, WebhookSecretRef: curRef, PrevSecretRef: prevRef, SecretRotatedAt: &rot, Version: 1, CreatedAt: now, UpdatedAt: now}
	if err := repo.RunTenant(ctx, tenant, func(ctx context.Context) error {
		if err := repo.InsertConnection(ctx, conn); err != nil {
			return err
		}
		if err := repo.InsertRepository(ctx, repoRec); err != nil {
			return err
		}
		return repo.PutExternalID(ctx, contracts.ExternalID{ID: extID, TenantID: tenant, OwnerKind: contracts.OwnerConnection, OwnerID: connPub, System: "github", Kind: contracts.ExternalInstall, ExternalID: install, CreatedAt: now})
	}); err != nil {
		t.Fatalf("seed webhook state: %v", err)
	}
	return connPub
}

func (f webhookFixture) payload(template string) []byte {
	return []byte(strings.ReplaceAll(template, "777", f.install))
}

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

func TestWebhook_HMACVerifiedBeforeJSONAndTenantResolved(t *testing.T) {
	f := newWebhookFixture(t, 120, 4096)
	badJSON := []byte(`{not-valid-json`)
	if rec := postWebhook(f.mux, f.install, "d-1", "sha256=deadbeef", "", badJSON); rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 before JSON parse on bad HMAC, got %d body=%s", rec.Code, rec.Body.String())
	}
	good := f.payload(`{"installation":{"id":777},"repository":{"full_name":"acme/api"},"workflow_run":{"id":55,"conclusion":"success"},"after":"0123456789abcdef"}`)
	sig := signGitHubPayload("current-secret", good)
	rec := postWebhook(f.mux, f.install, "d-2", sig, strconv.FormatInt(f.now.Unix(), 10), good)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("expected 202 accepted, got %d body=%s", rec.Code, rec.Body.String())
	}
	dup := postWebhook(f.mux, f.install, "d-2", sig, strconv.FormatInt(f.now.Unix(), 10), good)
	if dup.Code != http.StatusOK || !strings.Contains(dup.Body.String(), `"duplicate"`) {
		t.Fatalf("expected 200 duplicate on replay delivery, got %d body=%s", dup.Code, dup.Body.String())
	}
}

func TestWebhook_DualSecretOverlapAndTimestampSkew(t *testing.T) {
	f := newWebhookFixture(t, 120, 4096)
	body := f.payload(`{"installation":{"id":777},"repository":{"full_name":"acme/api"},"after":"0123456789abcdef"}`)
	prevSig := signGitHubPayload("previous-secret", body)
	rec := postWebhook(f.mux, f.install, "d-prev", prevSig, strconv.FormatInt(f.now.Unix(), 10), body)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("expected overlap window acceptance for previous secret, got %d body=%s", rec.Code, rec.Body.String())
	}
	staleTS := strconv.FormatInt(f.now.Add(-10*time.Minute).Unix(), 10)
	curSig := signGitHubPayload("current-secret", body)
	if rec := postWebhook(f.mux, f.install, "d-stale", curSig, staleTS, body); rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on timestamp skew >300s, got %d", rec.Code)
	}
	if rec := postWebhook(f.mux, f.install, "d-nots", curSig, "", body); rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 fail-closed on missing timestamp header, got %d", rec.Code)
	}
}

func TestWebhook_AsyncInboxProcessesAndNotifies(t *testing.T) {
	f := newWebhookFixture(t, 120, 4096)
	body := f.payload(`{"installation":{"id":777},"repository":{"full_name":"acme/api"},"after":"0123456789abcdef"}`)
	rec := postWebhook(f.mux, f.install, "d-async", signGitHubPayload("current-secret", body), strconv.FormatInt(f.now.Unix(), 10), body)
	if rec.Code != http.StatusAccepted || len(f.notifier.events) != 0 {
		t.Fatalf("expected async deferral before inbox processing, code=%d notified=%d", rec.Code, len(f.notifier.events))
	}
	lc := lifecycle.NewWebhookInboxLifecycle(f.svc, fullValidConfig())
	if lc.Name() == "" {
		t.Fatal("expected lifecycle name")
	}
	processed, err := f.svc.ProcessInbox(context.Background(), 10)
	if err != nil || processed != 1 || len(f.notifier.events) != 1 {
		t.Fatalf("expected ProcessInbox to notify 1 event, processed=%d notified=%d err=%v", processed, len(f.notifier.events), err)
	}
}

func TestWebhook_LimitsAndRateLimit(t *testing.T) {
	f := newWebhookFixture(t, 2, 64)
	oversized := []byte(strings.Repeat("a", 128))
	if rec := postWebhook(f.mux, f.install, "d-big", "sha256=00", "", oversized); rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413 on oversized webhook, got %d", rec.Code)
	}
	small := f.payload(`{"installation":{"id":777}}`)
	_ = postWebhook(f.mux, f.install, "d-r1", "sha256=00", "", small)
	rec := postWebhook(f.mux, f.install, "d-r2", "sha256=00", "", small)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 on webhook rate burst, got %d", rec.Code)
	}
}

func TestWebhook_ServiceThrottleAfterHMACAndInactiveEntitySkipsNotify(t *testing.T) {
	f := newWebhookFixture(t, 1, 4096)
	body := f.payload(`{"installation":{"id":777},"repository":{"full_name":"acme/api"},"after":"0123456789abcdef"}`)
	ts := strconv.FormatInt(f.now.Unix(), 10)
	headers := map[string]string{
		"x-github-delivery":                    "d-s1",
		"x-github-event":                       "push",
		"x-github-hook-installation-target-id": f.install,
		"x-github-hook-timestamp":              ts,
		"x-hub-signature-256":                  signGitHubPayload("current-secret", body),
	}
	if _, err := f.svc.IngestWebhook(context.Background(), contracts.WebhookDelivery{Provider: "github", Headers: headers, Body: body}); err != nil {
		t.Fatalf("expected first signed webhook accepted, got %v", err)
	}
	badHeaders := map[string]string{
		"x-github-delivery":                    "d-s2",
		"x-github-event":                       "push",
		"x-github-hook-installation-target-id": f.install,
		"x-github-hook-timestamp":              ts,
		"x-hub-signature-256":                  "sha256=deadbeef",
	}
	if _, err := f.svc.IngestWebhook(context.Background(), contracts.WebhookDelivery{Provider: "github", Headers: badHeaders, Body: body}); !errors.Is(err, contracts.ErrWebhookUnauthorized) {
		t.Fatalf("expected ErrWebhookUnauthorized before DB throttle when HMAC is invalid, got %v", err)
	}
	headers["x-github-delivery"] = "d-s3"
	if _, err := f.svc.IngestWebhook(context.Background(), contracts.WebhookDelivery{Provider: "github", Headers: headers, Body: body}); !errors.Is(err, contracts.ErrWebhookThrottled) {
		t.Fatalf("expected ErrWebhookThrottled after HMAC succeeds past limit, got %v", err)
	}
	err := f.repo.RunTenant(context.Background(), f.tenant, func(ctx context.Context) error {
		conn, getErr := f.repo.GetConnection(ctx, f.tenant, f.connPub)
		if getErr != nil {
			return getErr
		}
		conn.State, conn.Version = contracts.ConnectionRevoked, conn.Version+1
		return f.repo.UpdateConnection(ctx, conn)
	})
	if err != nil {
		t.Fatalf("failed to revoke connection: %v", err)
	}
	processed, err := f.svc.ProcessInbox(context.Background(), 10)
	if err != nil || processed != 1 || len(f.notifier.events) != 0 {
		t.Fatalf("expected revoked connection to mark inbox processed without notifying, processed=%d notified=%d err=%v", processed, len(f.notifier.events), err)
	}
}

func TestWebhook_NotifierErrorMarksInboxFailed(t *testing.T) {
	f := newWebhookFixture(t, 10, 4096)
	f.notifier.err = errors.New("notifier down")
	body := f.payload(`{"installation":{"id":777},"repository":{"full_name":"acme/api"},"after":"0123456789abcdef"}`)
	rec := postWebhook(f.mux, f.install, "d-nerr", signGitHubPayload("current-secret", body), strconv.FormatInt(f.now.Unix(), 10), body)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("expected 202 accepted, got %d", rec.Code)
	}
	for attempt := 0; attempt < 5; attempt++ {
		if _, err := f.svc.ProcessInbox(context.Background(), 10); err == nil {
			t.Fatalf("attempt %d: expected ProcessInbox to return notifier error", attempt+1)
		}
	}
	var items []contracts.InboxEntry
	if err := f.repo.RunRelay(context.Background(), func(ctx context.Context) error {
		var err error
		items, err = f.repo.PendingInbox(ctx, 5, scopedInboxScanLimit)
		return err
	}); err != nil {
		t.Fatalf("pending inbox failed: %v", err)
	}
	for _, it := range items {
		if it.TenantID == f.tenant {
			t.Fatalf("expected inbox entry exhausted after 5 MarkInboxFailed increments, still pending: %+v", it)
		}
	}
}

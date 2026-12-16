/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DISTRIBUTED IDEMPOTENCY MIDDLEWARE

1. Purpose:
  - Enforces AP-41 storage-backed idempotency for mutating endpoints keyed by (principal_id, route_template, idempotency_key).
  - Delegates PostgreSQL persistence exclusively to db.PostgresIdempotencyStore with fail-closed 503 on store outage.

2. Invariants:
  - Zero SQL strings or *sql.DB queries in middleware; every function <= 30 lines and <= 5 parameters.
  - Zero inline comments inside function bodies (C-01).
*/
package middleware

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/constants"
	sharedErrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/types"
)

const (
	msgIdempotencyInProgress = "The first request with this Idempotency-Key is still being processed. Wait for the Retry-After interval, then resend the same request unchanged."
	msgIdempotencyReused     = "This Idempotency-Key was already used with a different request. Use a new Idempotency-Key for a different request, or resend the original request unchanged."
)

const msgIdempotencyUnavailable = "The idempotency store is temporarily unavailable, so this write was not attempted. Wait for the Retry-After interval, then resend the same request with the same Idempotency-Key."

var idempotencyKeyPattern = regexp.MustCompile(`^[A-Za-z0-9._:~=+/-]+$`)

type idempotencyRecord struct {
	State       string
	Fence       int64
	BodyHash    string
	StatusCode  int
	Headers     map[string]string
	Body        []byte
	OperationID string
	LeaseUntil  time.Time
	ExpiresAt   time.Time
}

type idempotencyStorePort interface {
	Acquire(ctx context.Context, scope types.IdempotencyScope, cfg config.APIIdempotencyConfig) (*types.IdempotencyAcquireResult, error)
	Complete(ctx context.Context, in types.IdempotencyCompleteInput)
	MarkPending(ctx context.Context, scope types.IdempotencyScope, fence int64, opID string)
	Release(ctx context.Context, scope types.IdempotencyScope, fence int64)
}

type idempExecCtx struct {
	scope   types.IdempotencyScope
	cfg     config.APIIdempotencyConfig
	tracker *idempotencyTracker
}

type IdempotencyMiddleware struct {
	mu      sync.Mutex
	records map[string]idempotencyRecord
	memory  bool
	store   idempotencyStorePort
	apiCfg  config.APIIdempotencyConfig
	fpKey   []byte
}

type responseRecorder struct {
	http.ResponseWriter
	statusCode int
	body       bytes.Buffer
}

func (rec *responseRecorder) WriteHeader(code int) {
	rec.statusCode = code
	rec.ResponseWriter.WriteHeader(code)
}

func (rec *responseRecorder) Write(b []byte) (int, error) {
	if rec.statusCode == 0 {
		rec.statusCode = http.StatusOK
	}
	rec.body.Write(b)
	return rec.ResponseWriter.Write(b)
}

func NewIdempotencyMiddleware() *IdempotencyMiddleware {
	cfg := CurrentAPIConfig().Idempotency
	return &IdempotencyMiddleware{
		records: make(map[string]idempotencyRecord),
		memory:  true,
		apiCfg:  cfg,
		fpKey:   resolveFingerprintKey(cfg.FingerprintKey),
	}
}

func NewIdempotencyMiddlewareWithStores(sqlDB *sql.DB, apiCfg config.APIConfig) *IdempotencyMiddleware {
	idempCfg := apiCfg.Idempotency
	if idempCfg.RetentionSeconds <= 0 {
		idempCfg = CurrentAPIConfig().Idempotency
	}
	m := &IdempotencyMiddleware{
		records: make(map[string]idempotencyRecord),
		memory:  sqlDB == nil && strings.EqualFold(idempCfg.Store, config.IdempotencyStoreMemory),
		apiCfg:  idempCfg,
		fpKey:   resolveFingerprintKey(idempCfg.FingerprintKey),
	}
	if sqlDB != nil {
		m.store = db.NewPostgresIdempotencyStore(sqlDB)
	}
	return m
}

func resolveFingerprintKey(configured string) []byte {
	if strings.TrimSpace(configured) != "" {
		return []byte(configured)
	}
	return processGeneratedKey()
}

func (m *IdempotencyMiddleware) effectiveCfg() config.APIIdempotencyConfig {
	def := CurrentAPIConfig().Idempotency
	cfg := m.apiCfg
	if cfg.RetentionSeconds <= 0 {
		cfg.RetentionSeconds = def.RetentionSeconds
	}
	if cfg.LeaseSeconds <= 0 {
		cfg.LeaseSeconds = def.LeaseSeconds
	}
	if cfg.RetryAfterSeconds <= 0 {
		cfg.RetryAfterSeconds = def.RetryAfterSeconds
	}
	if cfg.KeyMaxLength <= 0 {
		cfg.KeyMaxLength = def.KeyMaxLength
	}
	return cfg
}

func (m *IdempotencyMiddleware) Wrap(next http.HandlerFunc) http.HandlerFunc {
	return m.wrapRoute("", false, next)
}

func (m *IdempotencyMiddleware) WrapRequired(routeTemplate string, next http.HandlerFunc) http.HandlerFunc {
	return m.wrapRoute(routeTemplate, true, next)
}

func (m *IdempotencyMiddleware) available() bool {
	return m != nil && (m.store != nil || m.memory)
}

func failClosedUnavailable(w http.ResponseWriter, r *http.Request) {
	instrument.AddEvent(r.Context(), "idempotency.store_unavailable")
	writeIdempotencyError(w, r, http.StatusServiceUnavailable, constants.ErrCodeDependencyUnavailable, msgIdempotencyUnavailable)
}

func requiresKey(r *http.Request, required bool) bool {
	return required && (r.Method == http.MethodPost || r.Method == http.MethodPatch)
}

func (m *IdempotencyMiddleware) prepareScope(w http.ResponseWriter, r *http.Request, routeTpl string, required bool) (idempExecCtx, bool) {
	rawKey, hasKey := extractIdempotencyKey(r)
	cfg := m.effectiveCfg()
	if !hasKey {
		if requiresKey(r, required) {
			instrument.AddEvent(r.Context(), "idempotency.key_missing")
			writeIdempotencyError(w, r, http.StatusBadRequest, constants.ErrCodeIdempotencyKeyMissing, "The Idempotency-Key header is required on this operation. Add a unique Idempotency-Key header (a new value per intended operation) and resend.")
		}
		return idempExecCtx{cfg: cfg}, false
	}
	if !validIdempotencyKey(rawKey, cfg.KeyMaxLength) {
		writeIdempotencyError(w, r, http.StatusBadRequest, constants.ErrCodeValidationFailed, fmt.Sprintf("Idempotency-Key must be 1 to %d characters from A-Z a-z 0-9 . _ : ~ = + / -. Generate a new unique key in that format and resend.", cfg.KeyMaxLength))
		return idempExecCtx{}, false
	}
	principal, ok := resolveIdempotencyPrincipal(r)
	if !ok {
		WriteApplicationProblem(w, r, sharedErrors.NewUnauthorizedError("authenticated principal is required"))
		return idempExecCtx{}, false
	}
	tpl := routeTpl
	if tpl == "" {
		tpl = r.URL.Path
	}
	fp, err := m.computeRequestFingerprint(r, tpl)
	if err != nil {
		writeIdempotencyError(w, r, http.StatusBadRequest, constants.ErrCodeValidationFailed, "The request body could not be read. Resend the request with a complete, well-formed body.")
		return idempExecCtx{}, false
	}
	return idempExecCtx{scope: types.IdempotencyScope{PrincipalID: principal, RouteTpl: tpl, Key: rawKey, Fingerprint: fp}, cfg: cfg}, true
}

func (m *IdempotencyMiddleware) wrapRoute(routeTemplate string, required bool, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if m == nil {
			if _, hasKey := extractIdempotencyKey(r); hasKey || requiresKey(r, required) {
				failClosedUnavailable(w, r)
				return
			}
			next(w, r)
			return
		}
		execCtx, proceed := m.prepareScope(w, r, routeTemplate, required)
		if !proceed {
			if _, hasKey := extractIdempotencyKey(r); !hasKey && !requiresKey(r, required) {
				next(w, r)
			}
			return
		}
		if !m.available() {
			failClosedUnavailable(w, r)
			return
		}
		m.execute(w, r, next, execCtx)
	}
}

func (m *IdempotencyMiddleware) execute(w http.ResponseWriter, r *http.Request, next http.HandlerFunc, execCtx idempExecCtx) {
	_ = instrument.Span(r.Context(), "middleware.idempotency.wrap", func(sCtx context.Context) error {
		ctx, tracker := withIdempotencyTracker(sCtx)
		execCtx.tracker = tracker
		req := r.WithContext(ctx)
		if m.store != nil {
			m.executeWithStore(w, req, next, execCtx)
			return nil
		}
		m.executeWithMemory(w, req, next, execCtx)
		return nil
	}, attribute.String("http.route", execCtx.scope.RouteTpl))
}

func (m *IdempotencyMiddleware) executeWithStore(w http.ResponseWriter, r *http.Request, next http.HandlerFunc, execCtx idempExecCtx) {
	res, acquireErr := m.store.Acquire(r.Context(), execCtx.scope, execCtx.cfg)
	if acquireErr != nil {
		instrument.AddEvent(r.Context(), "idempotency.store_unavailable")
		writeIdempotencyError(w, r, http.StatusServiceUnavailable, constants.ErrCodeDependencyUnavailable, msgIdempotencyUnavailable)
		return
	}
	if !renderStorePreconditionOutcome(w, r, res) {
		return
	}
	rec := &responseRecorder{ResponseWriter: w, statusCode: http.StatusOK}
	next(rec, r)
	started, opID := execCtx.tracker.snapshot()
	saveCtx, cancelSave := context.WithTimeout(context.WithoutCancel(r.Context()), time.Duration(execCtx.cfg.LeaseSeconds)*time.Second)
	defer cancelSave()
	if rec.statusCode >= 500 {
		m.settleFailure(saveCtx, execCtx.scope, res.Fence, started, opID)
		return
	}
	m.store.Complete(saveCtx, types.IdempotencyCompleteInput{
		Scope:       execCtx.scope,
		Fence:       res.Fence,
		StatusCode:  rec.statusCode,
		Headers:     extractAllowlistedHeaders(rec.Header()),
		Body:        append([]byte(nil), rec.body.Bytes()...),
		OperationID: opID,
	})
}

func (m *IdempotencyMiddleware) settleFailure(ctx context.Context, scope types.IdempotencyScope, fence int64, started bool, opID string) {
	if started {
		m.store.MarkPending(ctx, scope, fence, opID)
		return
	}
	m.store.Release(ctx, scope, fence)
}

func renderStorePreconditionOutcome(w http.ResponseWriter, r *http.Request, res *types.IdempotencyAcquireResult) bool {
	switch res.Outcome {
	case types.IdempotencyOutcomeReplay:
		instrument.AddEvent(r.Context(), "idempotency.hit_replay")
		writeReplayResponse(w, res.StatusCode, res.Headers, res.Body)
		return false
	case types.IdempotencyOutcomeInProgress:
		instrument.AddEvent(r.Context(), "idempotency.in_progress")
		writeIdempotencyError(w, r, http.StatusConflict, constants.ErrCodeIdempotencyInProgress, msgIdempotencyInProgress)
		return false
	case types.IdempotencyOutcomeReused:
		instrument.AddEvent(r.Context(), "idempotency.key_reused")
		writeIdempotencyError(w, r, http.StatusUnprocessableEntity, constants.ErrCodeIdempotencyKeyReused, msgIdempotencyReused)
		return false
	case types.IdempotencyOutcomePendingConfirmation:
		instrument.AddEvent(r.Context(), "idempotency.pending_confirmation")
		writePendingConfirmation(w, r, res.OperationID)
		return false
	default:
		return true
	}
}

func renderCachedRecord(w http.ResponseWriter, r *http.Request, rec idempotencyRecord, fingerprint string) bool {
	if rec.BodyHash != fingerprint {
		writeIdempotencyError(w, r, http.StatusUnprocessableEntity, constants.ErrCodeIdempotencyKeyReused, msgIdempotencyReused)
		return false
	}
	switch rec.State {
	case constants.IdempotencyStateInProgress:
		writeIdempotencyError(w, r, http.StatusConflict, constants.ErrCodeIdempotencyInProgress, msgIdempotencyInProgress)
	case constants.IdempotencyStatePendingConfirmation:
		writePendingConfirmation(w, r, rec.OperationID)
	default:
		writeReplayResponse(w, rec.StatusCode, rec.Headers, rec.Body)
	}
	return false
}

func (m *IdempotencyMiddleware) acquireMemory(w http.ResponseWriter, r *http.Request, compositeKey string, execCtx idempExecCtx) (int64, bool) {
	now := time.Now().UTC()
	m.mu.Lock()
	defer m.mu.Unlock()
	existing, exists := m.records[compositeKey]
	var fence int64 = 1
	if exists && existing.ExpiresAt.After(now) {
		if existing.State != constants.IdempotencyStateInProgress || existing.LeaseUntil.After(now) {
			return 0, renderCachedRecord(w, r, existing, execCtx.scope.Fingerprint)
		}
		fence = existing.Fence + 1
	} else if exists {
		fence = existing.Fence + 1
	}
	m.records[compositeKey] = idempotencyRecord{
		State:      constants.IdempotencyStateInProgress,
		Fence:      fence,
		BodyHash:   execCtx.scope.Fingerprint,
		LeaseUntil: now.Add(time.Duration(execCtx.cfg.LeaseSeconds) * time.Second),
		ExpiresAt:  now.Add(time.Duration(execCtx.cfg.RetentionSeconds) * time.Second),
	}
	return fence, true
}

func (m *IdempotencyMiddleware) executeWithMemory(w http.ResponseWriter, r *http.Request, next http.HandlerFunc, execCtx idempExecCtx) {
	compositeKey := buildIdempotencyKey(execCtx.scope)
	fence, acquired := m.acquireMemory(w, r, compositeKey, execCtx)
	if !acquired {
		return
	}
	rec := &responseRecorder{ResponseWriter: w, statusCode: http.StatusOK}
	next(rec, r)
	m.finalizeMemory(compositeKey, fence, rec, execCtx)
}

func (m *IdempotencyMiddleware) finalizeMemory(compositeKey string, fence int64, rec *responseRecorder, execCtx idempExecCtx) {
	started, opID := execCtx.tracker.snapshot()
	m.mu.Lock()
	defer m.mu.Unlock()
	cur, ok := m.records[compositeKey]
	if !ok || cur.Fence != fence {
		return
	}
	if rec.statusCode >= 500 {
		if started {
			cur.State = constants.IdempotencyStatePendingConfirmation
			cur.OperationID = opID
			m.records[compositeKey] = cur
			return
		}
		delete(m.records, compositeKey)
		return
	}
	cur.State = constants.IdempotencyStateCompleted
	cur.StatusCode = rec.statusCode
	cur.Headers = extractAllowlistedHeaders(rec.Header())
	cur.Body = append([]byte(nil), rec.body.Bytes()...)
	cur.OperationID = opID
	m.records[compositeKey] = cur
}

func extractIdempotencyKey(r *http.Request) (string, bool) {
	if vals, ok := r.Header[constants.HeaderIdempotencyKey]; ok && len(vals) > 0 {
		return strings.TrimSpace(vals[0]), true
	}
	if vals, ok := r.Header[http.CanonicalHeaderKey(constants.HeaderXIdempotencyKey)]; ok && len(vals) > 0 {
		return strings.TrimSpace(vals[0]), true
	}
	return "", false
}

func resolveIdempotencyPrincipal(r *http.Request) (string, bool) {
	sub := GetSubjectFromContext(r.Context())
	if sub == nil || (sub.ID == "" && sub.TenantID == "") {
		return "", false
	}
	if sub.ID == "" {
		return sub.TenantID, true
	}
	return sub.TenantID + ":" + sub.ID, true
}

func validIdempotencyKey(key string, maxLen int) bool {
	return key != "" && len(key) <= maxLen && idempotencyKeyPattern.MatchString(key)
}

func canonicalBody(raw []byte) []byte {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil || dec.More() {
		return raw
	}
	out, err := json.Marshal(v)
	if err != nil {
		return raw
	}
	return out
}

func (m *IdempotencyMiddleware) computeRequestFingerprint(r *http.Request, routeTpl string) (string, error) {
	var bodyBytes []byte
	if r.Body != nil {
		var err error
		bodyBytes, err = io.ReadAll(r.Body)
		if err != nil {
			return "", err
		}
		_ = r.Body.Close()
		r.Body = io.NopCloser(bytes.NewReader(bodyBytes))
	}
	mac := hmac.New(sha256.New, m.fpKey)
	for _, part := range [][]byte{[]byte(r.Method), []byte(routeTpl), []byte(r.URL.Query().Encode()), canonicalBody(bodyBytes)} {
		mac.Write(part)
		mac.Write([]byte{0})
	}
	return hex.EncodeToString(mac.Sum(nil)), nil
}

func buildIdempotencyKey(scope types.IdempotencyScope) string {
	return scope.PrincipalID + "|" + scope.RouteTpl + "|" + scope.Key
}

func extractAllowlistedHeaders(h http.Header) map[string]string {
	allow := []string{constants.HeaderContentType, constants.HeaderLocation, constants.HeaderETag, constants.HeaderXTraceID, constants.HeaderXRequestID, constants.HeaderXCorrelationID}
	out := make(map[string]string, len(allow))
	for _, k := range allow {
		if v := h.Get(k); v != "" {
			out[k] = v
		}
	}
	return out
}

func writeReplayResponse(w http.ResponseWriter, statusCode int, headers map[string]string, body []byte) {
	for k, v := range headers {
		if v != "" {
			w.Header().Set(k, v)
		}
	}
	if w.Header().Get(constants.HeaderContentType) == "" {
		w.Header().Set(constants.HeaderContentType, constants.ContentTypeJSON)
	}
	w.Header().Set(constants.HeaderCacheControl, constants.CacheControlNoStore)
	w.Header().Set(constants.HeaderXIdempotencyReplay, "true")
	w.WriteHeader(statusCode)
	_, _ = w.Write(body)
}

func writePendingConfirmation(w http.ResponseWriter, r *http.Request, opID string) {
	WriteSuccessEnvelope(w, r, http.StatusAccepted, types.PendingConfirmationPayload{
		Status:      constants.IdempotencyStatePendingConfirmation,
		OperationID: opID,
	})
}

func writeIdempotencyError(w http.ResponseWriter, r *http.Request, status int, code string, msg string) {
	WriteProblem(w, r, status, code, msg)
}

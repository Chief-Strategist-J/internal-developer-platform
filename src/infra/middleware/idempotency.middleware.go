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
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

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

type IdempotencyStorePort interface {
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
	store  IdempotencyStorePort
	apiCfg config.APIIdempotencyConfig
	fpKey  []byte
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

func NewIdempotencyMiddlewareWithPort(store IdempotencyStorePort, apiCfg config.APIConfig) *IdempotencyMiddleware {
	idempCfg := apiCfg.Idempotency
	if idempCfg.RetentionSeconds <= 0 {
		idempCfg = CurrentAPIConfig().Idempotency
	}
	return &IdempotencyMiddleware{
		store:  store,
		apiCfg: idempCfg,
		fpKey:  resolveFingerprintKey(idempCfg.FingerprintKey),
	}
}

func NewIdempotencyMiddlewareWithStores(sqlDB *sql.DB, apiCfg config.APIConfig) *IdempotencyMiddleware {
	var store IdempotencyStorePort
	if sqlDB != nil {
		store = db.NewPostgresIdempotencyStore(sqlDB)
	}
	return NewIdempotencyMiddlewareWithPort(store, apiCfg)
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
	return m != nil && m.store != nil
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
	ctx, tracker := withIdempotencyTracker(r.Context())
	execCtx.tracker = tracker
	m.executeWithStore(w, r.WithContext(ctx), next, execCtx)
}

func (m *IdempotencyMiddleware) acquire(w http.ResponseWriter, r *http.Request, execCtx idempExecCtx) (res *types.IdempotencyAcquireResult, proceed bool) {
	instrument.Step(r.Context(), "middleware.idempotency", func(ctx context.Context) string {
		var err error
		if res, err = m.store.Acquire(ctx, execCtx.scope, execCtx.cfg); err != nil {
			failClosedUnavailable(w, r.WithContext(ctx))
			return "unavailable"
		}
		proceed = renderStorePreconditionOutcome(w, r.WithContext(ctx), res)
		return ""
	})
	return res, proceed
}

func (m *IdempotencyMiddleware) executeWithStore(w http.ResponseWriter, r *http.Request, next http.HandlerFunc, execCtx idempExecCtx) {
	res, proceed := m.acquire(w, r, execCtx)
	if !proceed {
		return
	}
	rec := &responseRecorder{ResponseWriter: w, statusCode: http.StatusOK}
	defer m.recoverUnsettled(r.Context(), execCtx, res.Fence)
	next(rec, r)
	m.persistOutcome(r.Context(), execCtx, res.Fence, rec)
}

func (m *IdempotencyMiddleware) recoverUnsettled(ctx context.Context, execCtx idempExecCtx, fence int64) {
	if recPanic := recover(); recPanic != nil {
		started, opID := execCtx.tracker.snapshot()
		saveCtx, cancelSave := context.WithTimeout(context.WithoutCancel(ctx), time.Duration(execCtx.cfg.LeaseSeconds)*time.Second)
		m.settleFailure(saveCtx, execCtx.scope, fence, started, opID)
		cancelSave()
		panic(recPanic)
	}
}

func (m *IdempotencyMiddleware) persistOutcome(ctx context.Context, execCtx idempExecCtx, fence int64, rec *responseRecorder) {
	started, opID := execCtx.tracker.snapshot()
	saveCtx, cancelSave := context.WithTimeout(context.WithoutCancel(ctx), time.Duration(execCtx.cfg.LeaseSeconds)*time.Second)
	defer cancelSave()
	if rec.statusCode >= 500 || isNonReplayableStatus(rec.statusCode) {
		m.settleFailure(saveCtx, execCtx.scope, fence, started, opID)
		return
	}
	m.store.Complete(saveCtx, types.IdempotencyCompleteInput{
		Scope:       execCtx.scope,
		Fence:       fence,
		StatusCode:  rec.statusCode,
		Headers:     extractAllowlistedHeaders(rec.Header()),
		Body:        append([]byte(nil), rec.body.Bytes()...),
		OperationID: opID,
	})
}

func isNonReplayableStatus(status int) bool {
	return status == http.StatusUnauthorized || status == http.StatusForbidden || status == http.StatusTooManyRequests
}

func (m *IdempotencyMiddleware) settleFailure(ctx context.Context, scope types.IdempotencyScope, fence int64, started bool, opID string) {
	if started {
		if opID == "" {
			opID = constants.OperationIDPrefix + rand.Text()
		}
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
	for _, part := range [][]byte{[]byte(r.Method), []byte(routeTpl), []byte(r.URL.Path), []byte(r.URL.Query().Encode()), canonicalBody(bodyBytes)} {
		mac.Write(part)
		mac.Write([]byte{0})
	}
	return hex.EncodeToString(mac.Sum(nil)), nil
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
	if opID != "" {
		w.Header().Set(constants.HeaderLocation, constants.EndpointOperationPrefix+opID)
	}
	WriteSuccessEnvelope(w, r, http.StatusAccepted, types.PendingConfirmationPayload{
		Status:      constants.IdempotencyStatePendingConfirmation,
		OperationID: opID,
	})
}

func writeIdempotencyError(w http.ResponseWriter, r *http.Request, status int, code string, msg string) {
	WriteProblem(w, r, status, code, msg)
}

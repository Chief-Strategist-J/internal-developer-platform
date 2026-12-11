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
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/constants"
	"internal-developer-platform/src/shared/types"
)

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
	mu          sync.Mutex
	records     map[string]idempotencyRecord
	redisClient *redis.Client
	store       idempotencyStorePort
	apiCfg      config.APIIdempotencyConfig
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
	return &IdempotencyMiddleware{
		records: make(map[string]idempotencyRecord),
		apiCfg:  CurrentAPIConfig().Idempotency,
	}
}

func NewIdempotencyMiddlewareWithAddr(redisAddr string) *IdempotencyMiddleware {
	return NewIdempotencyMiddlewareWithStores(nil, redisAddr, CurrentAPIConfig())
}

func NewIdempotencyMiddlewareWithRedis(client *redis.Client) *IdempotencyMiddleware {
	return &IdempotencyMiddleware{
		records:     make(map[string]idempotencyRecord),
		redisClient: client,
		apiCfg:      CurrentAPIConfig().Idempotency,
	}
}

func NewIdempotencyMiddlewareWithStores(sqlDB *sql.DB, redisAddr string, apiCfg config.APIConfig) *IdempotencyMiddleware {
	var rdb *redis.Client
	if redisAddr != "" {
		rdb = redis.NewClient(&redis.Options{
			Addr:        redisAddr,
			DialTimeout: 2 * time.Second,
			ReadTimeout: 2 * time.Second,
		})
	}
	idempCfg := apiCfg.Idempotency
	if idempCfg.RetentionSeconds <= 0 {
		idempCfg = CurrentAPIConfig().Idempotency
	}
	var pgStore idempotencyStorePort
	if sqlDB != nil {
		pgStore = db.NewPostgresIdempotencyStore(sqlDB)
	}
	return &IdempotencyMiddleware{
		records:     make(map[string]idempotencyRecord),
		redisClient: rdb,
		store:       pgStore,
		apiCfg:      idempCfg,
	}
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

func (m *IdempotencyMiddleware) prepareScope(w http.ResponseWriter, r *http.Request, routeTpl string, required bool) (idempExecCtx, bool) {
	rawKey, hasKey := extractIdempotencyKey(r)
	if !hasKey {
		if required && (r.Method == http.MethodPost || r.Method == http.MethodPatch) {
			instrument.AddEvent(r.Context(), "idempotency.key_missing")
			writeIdempotencyError(w, r, http.StatusBadRequest, constants.ErrCodeIdempotencyKeyMissing, "Idempotency-Key header is required")
		}
		return idempExecCtx{cfg: m.effectiveCfg()}, false
	}
	cfg := m.effectiveCfg()
	if rawKey == "" || len(rawKey) > cfg.KeyMaxLength {
		writeIdempotencyError(w, r, http.StatusBadRequest, constants.ErrCodeValidationFailed, "Idempotency-Key exceeds valid length bounds")
		return idempExecCtx{}, false
	}
	tpl := routeTpl
	if tpl == "" {
		tpl = r.URL.Path
	}
	fp, err := computeRequestFingerprint(r, tpl)
	if err != nil {
		writeIdempotencyError(w, r, http.StatusBadRequest, constants.ErrCodeValidationFailed, "invalid request payload")
		return idempExecCtx{}, false
	}
	return idempExecCtx{
		scope: types.IdempotencyScope{PrincipalID: resolveIdempotencyPrincipal(r), RouteTpl: tpl, Key: rawKey, Fingerprint: fp},
		cfg:   cfg,
	}, true
}

func (m *IdempotencyMiddleware) wrapRoute(routeTemplate string, required bool, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		execCtx, proceed := m.prepareScope(w, r, routeTemplate, required)
		if !proceed {
			if _, hasKey := extractIdempotencyKey(r); !hasKey && !(required && (r.Method == http.MethodPost || r.Method == http.MethodPatch)) {
				next(w, r)
			}
			return
		}
		_ = instrument.Span(r.Context(), "middleware.idempotency.wrap", func(sCtx context.Context) error {
			ctx, tracker := withIdempotencyTracker(sCtx)
			execCtx.tracker = tracker
			req := r.WithContext(ctx)
			if m.store != nil {
				m.executeWithStore(w, req, next, execCtx)
				return nil
			}
			if m.redisClient != nil && m.redisClient.Ping(ctx).Err() == nil {
				m.executeWithRedis(w, req, next, execCtx)
				return nil
			}
			m.executeWithMemory(w, req, next, execCtx)
			return nil
		}, attribute.String("http.route", execCtx.scope.RouteTpl))
	}
}

func (m *IdempotencyMiddleware) executeWithStore(w http.ResponseWriter, r *http.Request, next http.HandlerFunc, execCtx idempExecCtx) {
	res, acquireErr := m.store.Acquire(r.Context(), execCtx.scope, execCtx.cfg)
	if acquireErr != nil {
		instrument.AddEvent(r.Context(), "idempotency.store_unavailable")
		writeIdempotencyError(w, r, http.StatusServiceUnavailable, constants.ErrCodeDependencyUnavailable, "idempotency store unavailable")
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
		writeIdempotencyError(w, r, http.StatusConflict, constants.ErrCodeIdempotencyInProgress, "idempotent request is currently in progress")
		return false
	case types.IdempotencyOutcomeReused:
		instrument.AddEvent(r.Context(), "idempotency.key_reused")
		writeIdempotencyError(w, r, http.StatusUnprocessableEntity, constants.ErrCodeIdempotencyKeyReused, "idempotency key reused with different request payload")
		return false
	case types.IdempotencyOutcomePendingConfirmation:
		instrument.AddEvent(r.Context(), "idempotency.pending_confirmation")
		writePendingConfirmation(w, r, res.OperationID)
		return false
	default:
		return true
	}
}

func (m *IdempotencyMiddleware) executeWithRedis(w http.ResponseWriter, r *http.Request, next http.HandlerFunc, execCtx idempExecCtx) {
	ctx := r.Context()
	redisKey := constants.IdempotencyRedisPrefix + buildIdempotencyKey(execCtx.scope)
	if !m.tryAcquireRedis(w, r, redisKey, execCtx) {
		return
	}
	rec := &responseRecorder{ResponseWriter: w, statusCode: http.StatusOK}
	next(rec, r)
	m.finalizeRedis(context.WithoutCancel(ctx), redisKey, rec, execCtx)
}

func (m *IdempotencyMiddleware) tryAcquireRedis(w http.ResponseWriter, r *http.Request, redisKey string, execCtx idempExecCtx) bool {
	ctx := r.Context()
	if recJSON, getErr := m.redisClient.Get(ctx, redisKey).Bytes(); getErr == nil {
		var existing idempotencyRecord
		if json.Unmarshal(recJSON, &existing) == nil {
			return renderCachedRecord(w, r, existing, execCtx.scope.Fingerprint)
		}
	}
	inFlight := idempotencyRecord{
		State:      constants.IdempotencyStateInProgress,
		Fence:      1,
		BodyHash:   execCtx.scope.Fingerprint,
		LeaseUntil: time.Now().UTC().Add(time.Duration(execCtx.cfg.LeaseSeconds) * time.Second),
	}
	raw, _ := json.Marshal(inFlight)
	acquired, setErr := m.redisClient.SetNX(ctx, redisKey, raw, time.Duration(execCtx.cfg.LeaseSeconds)*time.Second).Result()
	if setErr != nil {
		writeIdempotencyError(w, r, http.StatusServiceUnavailable, constants.ErrCodeDependencyUnavailable, "idempotency store unavailable")
		return false
	}
	if !acquired {
		writeIdempotencyError(w, r, http.StatusConflict, constants.ErrCodeIdempotencyInProgress, "idempotent request is currently in progress")
		return false
	}
	return true
}

func (m *IdempotencyMiddleware) finalizeRedis(ctx context.Context, redisKey string, rec *responseRecorder, execCtx idempExecCtx) {
	started, opID := execCtx.tracker.snapshot()
	retention := time.Duration(execCtx.cfg.RetentionSeconds) * time.Second
	if rec.statusCode >= 500 {
		if started {
			raw, _ := json.Marshal(idempotencyRecord{
				State:       constants.IdempotencyStatePendingConfirmation,
				Fence:       1,
				BodyHash:    execCtx.scope.Fingerprint,
				OperationID: opID,
			})
			_ = m.redisClient.Set(ctx, redisKey, raw, retention).Err()
			return
		}
		_ = m.redisClient.Del(ctx, redisKey).Err()
		return
	}
	raw, _ := json.Marshal(idempotencyRecord{
		State:       constants.IdempotencyStateCompleted,
		Fence:       1,
		BodyHash:    execCtx.scope.Fingerprint,
		StatusCode:  rec.statusCode,
		Headers:     extractAllowlistedHeaders(rec.Header()),
		Body:        append([]byte(nil), rec.body.Bytes()...),
		OperationID: opID,
	})
	_ = m.redisClient.Set(ctx, redisKey, raw, retention).Err()
}

func renderCachedRecord(w http.ResponseWriter, r *http.Request, rec idempotencyRecord, fingerprint string) bool {
	if rec.BodyHash != fingerprint {
		writeIdempotencyError(w, r, http.StatusUnprocessableEntity, constants.ErrCodeIdempotencyKeyReused, "idempotency key reused with different request payload")
		return false
	}
	switch rec.State {
	case constants.IdempotencyStateInProgress:
		writeIdempotencyError(w, r, http.StatusConflict, constants.ErrCodeIdempotencyInProgress, "idempotent request is currently in progress")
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

func resolveIdempotencyPrincipal(r *http.Request) string {
	if sub := GetSubjectFromContext(r.Context()); sub != nil {
		if sub.ID != "" {
			return sub.TenantID + ":" + sub.ID
		}
		if sub.TenantID != "" {
			return sub.TenantID
		}
	}
	meta := ExtractIngressMetadata(r)
	if meta.TenantID != "" {
		return meta.TenantID
	}
	return "anonymous"
}

func computeRequestFingerprint(r *http.Request, routeTpl string) (string, error) {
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
	sum := sha256.New()
	sum.Write([]byte(r.Method))
	sum.Write([]byte{0})
	sum.Write([]byte(routeTpl))
	sum.Write([]byte{0})
	sum.Write([]byte(r.URL.RawQuery))
	sum.Write([]byte{0})
	sum.Write(bodyBytes)
	return hex.EncodeToString(sum.Sum(nil)), nil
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

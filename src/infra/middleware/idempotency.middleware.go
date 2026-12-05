/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DISTRIBUTED IDEMPOTENCY MIDDLEWARE

1. Purpose:
   - Enforces AP-41 storage-backed idempotency for mutating endpoints keyed by (principal_id, route_template, idempotency_key).
   - Uses PostgreSQL (platform.idempotency_record) when *sql.DB is supplied, with Redis and fenced memory fallback for unit tests/offline mode.
   - Emits 400 IDEMPOTENCY_KEY_MISSING, 409 IDEMPOTENCY_IN_PROGRESS + Retry-After, 422 IDEMPOTENCY_KEY_REUSED, and 202 pending_confirmation on post-effect 5xx.
2. Invariants:
   - Zero inline comments inside function bodies.
   - Preserves original request body before passing to downstream handlers.
*/
package middleware

import (
	"bytes"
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

	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/shared/constants"
)

const (
	defaultRetentionTTL = 24 * time.Hour
	defaultLockTTL      = 30 * time.Second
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

type IdempotencyMiddleware struct {
	mu          sync.Mutex
	records     map[string]idempotencyRecord
	redisClient *redis.Client
	db          *sql.DB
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

func NewIdempotencyMiddlewareWithStores(db *sql.DB, redisAddr string, apiCfg config.APIConfig) *IdempotencyMiddleware {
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
	return &IdempotencyMiddleware{
		records:     make(map[string]idempotencyRecord),
		redisClient: rdb,
		db:          db,
		apiCfg:      idempCfg,
	}
}

func (m *IdempotencyMiddleware) effectiveCfg() config.APIIdempotencyConfig {
	cfg := m.apiCfg
	if cfg.RetentionSeconds <= 0 {
		cfg = CurrentAPIConfig().Idempotency
	}
	if cfg.LeaseSeconds <= 0 {
		cfg.LeaseSeconds = 30
	}
	if cfg.RetryAfterSeconds <= 0 {
		cfg.RetryAfterSeconds = 1
	}
	if cfg.KeyMaxLength <= 0 {
		cfg.KeyMaxLength = 128
	}
	return cfg
}

func (m *IdempotencyMiddleware) Wrap(next http.HandlerFunc) http.HandlerFunc {
	return m.wrapRoute("", false, next)
}

func (m *IdempotencyMiddleware) WrapRequired(routeTemplate string, next http.HandlerFunc) http.HandlerFunc {
	return m.wrapRoute(routeTemplate, true, next)
}

func (m *IdempotencyMiddleware) wrapRoute(routeTemplate string, required bool, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rawKey, hasKey := extractIdempotencyKey(r)
		if !hasKey {
			if required && (r.Method == http.MethodPost || r.Method == http.MethodPatch) {
				writeIdempotencyError(w, r, http.StatusBadRequest, constants.ErrCodeIdempotencyKeyMissing, "Idempotency-Key header is required")
				return
			}
			next(w, r)
			return
		}
		cfg := m.effectiveCfg()
		if rawKey == "" || len(rawKey) > cfg.KeyMaxLength {
			writeIdempotencyError(w, r, http.StatusBadRequest, constants.ErrCodeValidationFailed, "Idempotency-Key must be between 1 and 128 characters")
			return
		}
		tpl := routeTemplate
		if tpl == "" {
			tpl = r.URL.Path
		}
		principalID := resolveIdempotencyPrincipal(r)
		fp, err := computeRequestFingerprint(r, tpl)
		if err != nil {
			writeIdempotencyError(w, r, http.StatusBadRequest, constants.ErrCodeValidationFailed, "invalid request payload")
			return
		}

		ctx, tracker := withIdempotencyTracker(r.Context())
		req := r.WithContext(ctx)

		if m.db != nil {
			res, acquireErr := m.acquirePG(ctx, principalID, tpl, rawKey, fp, cfg)
			if acquireErr == nil {
				m.handlePGOutcome(w, req, next, principalID, tpl, rawKey, res, tracker)
				return
			}
		}

		compositeKey := buildIdempotencyKey(principalID, tpl, rawKey)
		if m.redisClient != nil && m.handleRedis(w, req, next, compositeKey, fp, cfg, tracker) {
			return
		}
		m.handleMemory(w, req, next, compositeKey, fp, cfg, tracker)
	}
}

func (m *IdempotencyMiddleware) handlePGOutcome(
	w http.ResponseWriter,
	r *http.Request,
	next http.HandlerFunc,
	principalID, tpl, rawKey string,
	res *pgAcquireResult,
	tracker *idempotencyTracker,
) {
	switch res.outcome {
	case pgOutcomeReplay:
		writeReplayResponse(w, res.statusCode, res.headers, res.body)
		return
	case pgOutcomeInProgress:
		writeIdempotencyError(w, r, http.StatusConflict, constants.ErrCodeIdempotencyInProgress, "idempotent request is currently in progress")
		return
	case pgOutcomeReused:
		writeIdempotencyError(w, r, http.StatusUnprocessableEntity, constants.ErrCodeIdempotencyKeyReused, "idempotency key reused with different request payload")
		return
	case pgOutcomePendingConfirmation:
		writePendingConfirmation(w, r, res.operationID)
		return
	}

	rec := &responseRecorder{ResponseWriter: w, statusCode: http.StatusOK}
	next(rec, r)
	started, opID := tracker.snapshot()
	if rec.statusCode >= 500 {
		if started {
			m.markPendingPG(r.Context(), principalID, tpl, rawKey, res.fence, opID)
			return
		}
		m.releasePG(r.Context(), principalID, tpl, rawKey, res.fence)
		return
	}
	m.completePG(r.Context(), principalID, tpl, rawKey, res.fence, rec.statusCode, extractAllowlistedHeaders(rec.Header()), append([]byte(nil), rec.body.Bytes()...), opID)
}

func (m *IdempotencyMiddleware) handleRedis(
	w http.ResponseWriter,
	r *http.Request,
	next http.HandlerFunc,
	compositeKey, fp string,
	cfg config.APIIdempotencyConfig,
	tracker *idempotencyTracker,
) bool {
	ctx := r.Context()
	if m.redisClient.Ping(ctx).Err() != nil {
		return false
	}
	redisKey := "idemp:" + compositeKey
	recJSON, getErr := m.redisClient.Get(ctx, redisKey).Bytes()
	if getErr == nil {
		var rec idempotencyRecord
		if json.Unmarshal(recJSON, &rec) == nil {
			if rec.BodyHash != fp {
				writeIdempotencyError(w, r, http.StatusUnprocessableEntity, constants.ErrCodeIdempotencyKeyReused, "idempotency key reused with different request payload")
				return true
			}
			switch rec.State {
			case "in_progress":
				writeIdempotencyError(w, r, http.StatusConflict, constants.ErrCodeIdempotencyInProgress, "idempotent request is currently in progress")
			case "pending_confirmation":
				writePendingConfirmation(w, r, rec.OperationID)
			default:
				writeReplayResponse(w, rec.StatusCode, rec.Headers, rec.Body)
			}
			return true
		}
	}
	inFlight := idempotencyRecord{State: "in_progress", Fence: 1, BodyHash: fp, LeaseUntil: time.Now().UTC().Add(time.Duration(cfg.LeaseSeconds) * time.Second)}
	inFlightBytes, _ := json.Marshal(inFlight)
	acquired, setErr := m.redisClient.SetNX(ctx, redisKey, inFlightBytes, time.Duration(cfg.LeaseSeconds)*time.Second).Result()
	if setErr == nil && !acquired {
		writeIdempotencyError(w, r, http.StatusConflict, constants.ErrCodeIdempotencyInProgress, "idempotent request is currently in progress")
		return true
	}
	rec := &responseRecorder{ResponseWriter: w, statusCode: http.StatusOK}
	next(rec, r)
	started, opID := tracker.snapshot()
	if rec.statusCode >= 500 {
		if started {
			pending := idempotencyRecord{State: "pending_confirmation", Fence: 1, BodyHash: fp, OperationID: opID}
			pendingBytes, _ := json.Marshal(pending)
			_ = m.redisClient.Set(ctx, redisKey, pendingBytes, time.Duration(cfg.RetentionSeconds)*time.Second).Err()
			return true
		}
		_ = m.redisClient.Del(ctx, redisKey).Err()
		return true
	}
	finalRec := idempotencyRecord{
		State:       "completed",
		Fence:       1,
		BodyHash:    fp,
		StatusCode:  rec.statusCode,
		Headers:     extractAllowlistedHeaders(rec.Header()),
		Body:        append([]byte(nil), rec.body.Bytes()...),
		OperationID: opID,
	}
	finalBytes, _ := json.Marshal(finalRec)
	_ = m.redisClient.Set(ctx, redisKey, finalBytes, time.Duration(cfg.RetentionSeconds)*time.Second).Err()
	return true
}

func (m *IdempotencyMiddleware) handleMemory(
	w http.ResponseWriter,
	r *http.Request,
	next http.HandlerFunc,
	compositeKey, fp string,
	cfg config.APIIdempotencyConfig,
	tracker *idempotencyTracker,
) {
	now := time.Now().UTC()
	m.mu.Lock()
	existing, exists := m.records[compositeKey]
	var fence int64 = 1
	if exists && existing.ExpiresAt.After(now) {
		if existing.BodyHash != fp {
			m.mu.Unlock()
			writeIdempotencyError(w, r, http.StatusUnprocessableEntity, constants.ErrCodeIdempotencyKeyReused, "idempotency key reused with different request payload")
			return
		}
		switch existing.State {
		case "completed":
			m.mu.Unlock()
			writeReplayResponse(w, existing.StatusCode, existing.Headers, existing.Body)
			return
		case "pending_confirmation":
			m.mu.Unlock()
			writePendingConfirmation(w, r, existing.OperationID)
			return
		case "in_progress":
			if existing.LeaseUntil.After(now) {
				m.mu.Unlock()
				writeIdempotencyError(w, r, http.StatusConflict, constants.ErrCodeIdempotencyInProgress, "idempotent request is currently in progress")
				return
			}
			fence = existing.Fence + 1
		}
	} else if exists {
		fence = existing.Fence + 1
	}
	m.records[compositeKey] = idempotencyRecord{
		State:      "in_progress",
		Fence:      fence,
		BodyHash:   fp,
		LeaseUntil: now.Add(time.Duration(cfg.LeaseSeconds) * time.Second),
		ExpiresAt:  now.Add(time.Duration(cfg.RetentionSeconds) * time.Second),
	}
	m.mu.Unlock()

	rec := &responseRecorder{ResponseWriter: w, statusCode: http.StatusOK}
	next(rec, r)
	started, opID := tracker.snapshot()
	m.mu.Lock()
	defer m.mu.Unlock()
	cur, ok := m.records[compositeKey]
	if !ok || cur.Fence != fence {
		return
	}
	if rec.statusCode >= 500 {
		if started {
			m.records[compositeKey] = idempotencyRecord{
				State:       "pending_confirmation",
				Fence:       fence,
				BodyHash:    fp,
				OperationID: opID,
				LeaseUntil:  cur.LeaseUntil,
				ExpiresAt:   cur.ExpiresAt,
			}
			return
		}
		delete(m.records, compositeKey)
		return
	}
	m.records[compositeKey] = idempotencyRecord{
		State:       "completed",
		Fence:       fence,
		BodyHash:    fp,
		StatusCode:  rec.statusCode,
		Headers:     extractAllowlistedHeaders(rec.Header()),
		Body:        append([]byte(nil), rec.body.Bytes()...),
		OperationID: opID,
		LeaseUntil:  cur.LeaseUntil,
		ExpiresAt:   cur.ExpiresAt,
	}
}

func extractIdempotencyKey(r *http.Request) (string, bool) {
	if vals, ok := r.Header["Idempotency-Key"]; ok && len(vals) > 0 {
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

func buildIdempotencyKey(principalID, routeTpl, key string) string {
	return principalID + "|" + routeTpl + "|" + key
}

func extractAllowlistedHeaders(h http.Header) map[string]string {
	allow := []string{"Content-Type", "Location", "ETag", "X-Trace-Id", constants.HeaderXRequestID, constants.HeaderXCorrelationID}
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
	if w.Header().Get("Content-Type") == "" {
		w.Header().Set("Content-Type", "application/json")
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Idempotency-Replayed", "true")
	w.WriteHeader(statusCode)
	_, _ = w.Write(body)
}

func writePendingConfirmation(w http.ResponseWriter, r *http.Request, opID string) {
	payload := map[string]any{
		"status": "pending_confirmation",
	}
	if opID != "" {
		payload["operationId"] = opID
	}
	WriteSuccessEnvelope(w, r, http.StatusAccepted, payload)
}

func writeIdempotencyError(w http.ResponseWriter, r *http.Request, status int, code string, msg string) {
	WriteProblem(w, r, status, code, msg)
}

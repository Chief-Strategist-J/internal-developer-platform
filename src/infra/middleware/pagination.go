/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SIGNED OPAQUE CURSOR PAGINATION (AP-50)

1. Purpose:
  - Parses and strictly validates ?limit and ?cursor query parameters across collection GET endpoints.
  - Issues and verifies HMAC-SHA256 signed base64url opaque cursors using configured api.page.cursor_secret.
  - Emits OB v4.0 span events when pagination limits or cursors fail validation.

2. Invariants:
  - Every function <= 30 lines and <= 5 parameters; zero hardcoded defaults outside src/infra/config.
  - Always returns a non-nil slice when paginating so JSON serialization never emits null data.
  - Zero inline comments inside function bodies (C-01).
*/
package middleware

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/observability/instrument"
	appErrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/types"
)

type pageMetaContextKey struct{}

type nextOperationsContextKey struct{}

type PageRequest struct {
	Limit      int
	LastID     string
	SortKey    string
	Tenant     string
	FilterHash string
}

type opaqueCursor struct {
	Tenant     string `json:"t"`
	FilterHash string `json:"f"`
	SortKey    string `json:"s"`
	LastID     string `json:"i"`
}

func WithPageMeta(r *http.Request, page *types.PageMeta) *http.Request {
	if r == nil || page == nil {
		return r
	}
	return r.WithContext(context.WithValue(r.Context(), pageMetaContextKey{}, page))
}

func WithNextOperations(r *http.Request, ops []string) *http.Request {
	if r == nil || len(ops) == 0 {
		return r
	}
	return r.WithContext(context.WithValue(r.Context(), nextOperationsContextKey{}, ops))
}

func nextOperationsFromContext(ctx context.Context) []string {
	if ctx == nil {
		return nil
	}
	ops, _ := ctx.Value(nextOperationsContextKey{}).([]string)
	return ops
}

func pageMetaFromContext(ctx context.Context) *types.PageMeta {
	if ctx == nil {
		return nil
	}
	if p, ok := ctx.Value(pageMetaContextKey{}).(*types.PageMeta); ok {
		return p
	}
	return nil
}

func BuildFilterHash(pairs ...string) string {
	normalized := append([]string(nil), pairs...)
	sort.Strings(normalized)
	sum := sha256.Sum256([]byte(strings.Join(normalized, "|")))
	return base64.RawURLEncoding.EncodeToString(sum[:8])
}

func parsePageLimit(ctx context.Context, rawLimit string) (int, error) {
	cfg := CurrentAPIConfig().Page
	defCfg := config.DefaultAPIConfig().Page
	defaultLimit := cfg.DefaultLimit
	if defaultLimit <= 0 {
		defaultLimit = defCfg.DefaultLimit
	}
	maxLimit := cfg.MaxLimit
	if maxLimit <= 0 {
		maxLimit = defCfg.MaxLimit
	}
	trimmed := strings.TrimSpace(rawLimit)
	if trimmed == "" {
		return defaultLimit, nil
	}
	parsed, err := strconv.Atoi(trimmed)
	if err != nil || parsed <= 0 || parsed > maxLimit {
		instrument.AddEvent(ctx, "pagination.limit_invalid", attribute.String("limit", trimmed))
		return 0, appErrors.NewValidationError(fmt.Sprintf("limit must be an integer between 1 and %d", maxLimit))
	}
	return parsed, nil
}

func ParsePageRequest(r *http.Request, filterHash string) (PageRequest, error) {
	q := r.URL.Query()
	limit, err := parsePageLimit(r.Context(), q.Get("limit"))
	if err != nil {
		return PageRequest{}, err
	}
	tenant := resolvePaginationTenant(r)
	req := PageRequest{Limit: limit, SortKey: "id", Tenant: tenant, FilterHash: filterHash}
	if rawCursor := strings.TrimSpace(q.Get("cursor")); rawCursor != "" {
		cur, cErr := DecodeCursor(rawCursor, tenant, filterHash)
		if cErr != nil {
			instrument.AddEvent(r.Context(), "pagination.cursor_invalid")
			return PageRequest{}, cErr
		}
		req.LastID = cur.LastID
		req.SortKey = cur.SortKey
	}
	return req, nil
}

func EncodeCursor(tenant, filterHash, sortKey, lastID string) string {
	payloadBytes, _ := json.Marshal(opaqueCursor{
		Tenant:     tenant,
		FilterHash: filterHash,
		SortKey:    sortKey,
		LastID:     lastID,
	})
	mac := computeCursorMAC(payloadBytes)
	return base64.RawURLEncoding.EncodeToString(payloadBytes) + "." + base64.RawURLEncoding.EncodeToString(mac)
}

func DecodeCursor(token, expectedTenant, expectedFilterHash string) (opaqueCursor, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return opaqueCursor{}, appErrors.NewCursorInvalidError("The pagination cursor is malformed. Restart the listing without a cursor and use the nextCursor value from the latest response unchanged.")
	}
	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return opaqueCursor{}, appErrors.NewCursorInvalidError("The pagination cursor could not be decoded. Restart the listing without a cursor and use the nextCursor value from the latest response unchanged.")
	}
	sigBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil || !hmac.Equal(sigBytes, computeCursorMAC(payloadBytes)) {
		return opaqueCursor{}, appErrors.NewCursorInvalidError("The pagination cursor is not valid for this service. Restart the listing without a cursor and use only the nextCursor value returned by the API.")
	}
	var cur opaqueCursor
	if uErr := json.Unmarshal(payloadBytes, &cur); uErr != nil || cur.LastID == "" {
		return opaqueCursor{}, appErrors.NewCursorInvalidError("The pagination cursor is not valid. Restart the listing without a cursor and use only the nextCursor value returned by the API.")
	}
	if cur.Tenant != expectedTenant || cur.FilterHash != expectedFilterHash {
		return opaqueCursor{}, appErrors.NewCursorInvalidError("The pagination cursor was issued for different filters or another tenant. Restart the listing without a cursor and keep the filters unchanged between pages.")
	}
	return cur, nil
}

func findCursorStartIndex[T any](items []T, idFn func(T) string, lastID string) int {
	if lastID == "" {
		return 0
	}
	for i, item := range items {
		if idFn(item) == lastID {
			return i + 1
		}
	}
	return -1
}

func PaginateSlice[T any](r *http.Request, items []T, idFn func(T) string, filterHash string) ([]T, *http.Request, error) {
	pageReq, err := ParsePageRequest(r, filterHash)
	if err != nil {
		return nil, r, err
	}
	startIdx := findCursorStartIndex(items, idFn, pageReq.LastID)
	if startIdx < 0 {
		return nil, r, appErrors.NewCursorInvalidError("The row this cursor points at no longer exists. Restart the listing without a cursor.")
	}
	endIdx := startIdx + min(pageReq.Limit, len(items)-startIdx)
	paged := append([]T{}, items[startIdx:endIdx]...)
	hasMore := endIdx < len(items)
	nextCursor := ""
	if hasMore && len(paged) > 0 {
		nextCursor = EncodeCursor(pageReq.Tenant, pageReq.FilterHash, pageReq.SortKey, idFn(paged[len(paged)-1]))
	}
	return paged, WithPageMeta(r, &types.PageMeta{NextCursor: nextCursor, HasMore: hasMore}), nil
}

func FinalizeCursorPage[T any](r *http.Request, pageReq PageRequest, items []T, idFn func(T) string) ([]T, *http.Request) {
	hasMore := len(items) > pageReq.Limit
	if hasMore {
		items = items[:pageReq.Limit]
	}
	nextCursor := ""
	if hasMore && len(items) > 0 {
		nextCursor = EncodeCursor(pageReq.Tenant, pageReq.FilterHash, pageReq.SortKey, idFn(items[len(items)-1]))
	}
	if items == nil {
		items = []T{}
	}
	return items, WithPageMeta(r, &types.PageMeta{NextCursor: nextCursor, HasMore: hasMore})
}

func computeCursorMAC(payload []byte) []byte {
	mac := hmac.New(sha256.New, cursorSigningKey())
	mac.Write(payload)
	return mac.Sum(nil)
}

func resolvePaginationTenant(r *http.Request) string {
	if sub := GetSubjectFromContext(r.Context()); sub != nil {
		return sub.TenantID
	}
	return ""
}

// PageMetaOf returns the page meta attached to r, or nil.
func PageMetaOf(r *http.Request) *types.PageMeta {
	page, _ := r.Context().Value(pageMetaContextKey{}).(*types.PageMeta)
	return page
}

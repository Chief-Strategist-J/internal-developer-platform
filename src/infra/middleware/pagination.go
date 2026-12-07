/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SIGNED OPAQUE CURSOR PAGINATION (AP-50)

1. Purpose:
   - Parses and strictly validates ?limit and ?cursor query parameters across collection GET endpoints.
   - Issues and verifies HMAC-SHA256 signed base64url opaque cursors using configured api.page.cursor_secret.
   - Rejects invalid limits with 400 VALIDATION_FAILED and tampered, malformed, cross-tenant, or cross-filter cursors with 400 CURSOR_INVALID.
2. Invariants:
   - Every function <= 30 lines and <= 5 parameters.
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

	"internal-developer-platform/src/shared/constants"
	appErrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/types"
)

type pageMetaContextKey struct{}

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

func parsePageLimit(rawLimit string) (int, error) {
	cfg := CurrentAPIConfig().Page
	defaultLimit := cfg.DefaultLimit
	if defaultLimit <= 0 {
		defaultLimit = 50
	}
	maxLimit := cfg.MaxLimit
	if maxLimit <= 0 {
		maxLimit = 200
	}
	trimmed := strings.TrimSpace(rawLimit)
	if trimmed == "" {
		return defaultLimit, nil
	}
	parsed, err := strconv.Atoi(trimmed)
	if err != nil || parsed <= 0 || parsed > maxLimit {
		return 0, appErrors.NewValidationError(fmt.Sprintf("limit must be an integer between 1 and %d", maxLimit))
	}
	return parsed, nil
}

func ParsePageRequest(r *http.Request, filterHash string) (PageRequest, error) {
	q := r.URL.Query()
	limit, err := parsePageLimit(q.Get("limit"))
	if err != nil {
		return PageRequest{}, err
	}
	tenant := resolvePaginationTenant(r)
	req := PageRequest{Limit: limit, SortKey: "id", Tenant: tenant, FilterHash: filterHash}
	if rawCursor := strings.TrimSpace(q.Get("cursor")); rawCursor != "" {
		cur, cErr := DecodeCursor(rawCursor, tenant, filterHash)
		if cErr != nil {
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
		return opaqueCursor{}, appErrors.NewCursorInvalidError("malformed pagination cursor")
	}
	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return opaqueCursor{}, appErrors.NewCursorInvalidError("invalid pagination cursor encoding")
	}
	sigBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil || !hmac.Equal(sigBytes, computeCursorMAC(payloadBytes)) {
		return opaqueCursor{}, appErrors.NewCursorInvalidError("pagination cursor signature verification failed")
	}
	var cur opaqueCursor
	if uErr := json.Unmarshal(payloadBytes, &cur); uErr != nil || cur.LastID == "" {
		return opaqueCursor{}, appErrors.NewCursorInvalidError("invalid pagination cursor payload")
	}
	if cur.Tenant != expectedTenant || cur.FilterHash != expectedFilterHash {
		return opaqueCursor{}, appErrors.NewCursorInvalidError("pagination cursor does not match request tenant or filters")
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
	return len(items)
}

func PaginateSlice[T any](r *http.Request, items []T, idFn func(T) string, filterHash string) ([]T, *http.Request, error) {
	pageReq, err := ParsePageRequest(r, filterHash)
	if err != nil {
		return nil, r, err
	}
	startIdx := findCursorStartIndex(items, idFn, pageReq.LastID)
	endIdx := startIdx + pageReq.Limit
	if endIdx > len(items) {
		endIdx = len(items)
	}
	paged := make([]T, 0, endIdx-startIdx)
	paged = append(paged, items[startIdx:endIdx]...)
	hasMore := endIdx < len(items)
	nextCursor := ""
	if hasMore && len(paged) > 0 {
		nextCursor = EncodeCursor(pageReq.Tenant, pageReq.FilterHash, pageReq.SortKey, idFn(paged[len(paged)-1]))
	}
	return paged, WithPageMeta(r, &types.PageMeta{NextCursor: nextCursor, HasMore: hasMore}), nil
}

func computeCursorMAC(payload []byte) []byte {
	secret := CurrentAPIConfig().Page.CursorSecret
	if secret == "" {
		secret = defaultAPIConfig().Page.CursorSecret
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(payload)
	return mac.Sum(nil)
}

func resolvePaginationTenant(r *http.Request) string {
	if sub := GetSubjectFromContext(r.Context()); sub != nil && sub.TenantID != "" {
		return sub.TenantID
	}
	return strings.TrimSpace(r.Header.Get(constants.HeaderXTenantID))
}

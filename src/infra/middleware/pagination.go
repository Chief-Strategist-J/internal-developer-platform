/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SIGNED OPAQUE CURSOR PAGINATION (AP-50)

1. Purpose:
   - Parses and strictly validates ?limit and ?cursor query parameters across collection GET endpoints.
   - Issues and verifies HMAC-SHA256 signed base64url opaque cursors bound to tenant, filter hash, sort key, and last item ID.
   - Rejects invalid limits with 400 VALIDATION_FAILED and tampered, malformed, cross-tenant, or cross-filter cursors with 400 CURSOR_INVALID.
2. Invariants:
   - Always returns a non-nil slice when paginating so JSON serialization never emits null data.
   - Zero inline comments inside function bodies.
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

var cursorSigningKey = []byte("idp-cursor-hmac-v2-signing-key-2026")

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

func ParsePageRequest(r *http.Request, filterHash string) (PageRequest, error) {
	cfg := CurrentAPIConfig().Page
	defaultLimit := cfg.DefaultLimit
	if defaultLimit <= 0 {
		defaultLimit = 50
	}
	maxLimit := cfg.MaxLimit
	if maxLimit <= 0 {
		maxLimit = 200
	}
	q := r.URL.Query()
	limit := defaultLimit
	if rawLimit := strings.TrimSpace(q.Get("limit")); rawLimit != "" {
		parsed, err := strconv.Atoi(rawLimit)
		if err != nil || parsed <= 0 || parsed > maxLimit {
			return PageRequest{}, appErrors.NewValidationError(fmt.Sprintf("limit must be an integer between 1 and %d", maxLimit))
		}
		limit = parsed
	}
	tenant := resolvePaginationTenant(r)
	req := PageRequest{
		Limit:      limit,
		SortKey:    "id",
		Tenant:     tenant,
		FilterHash: filterHash,
	}
	if rawCursor := strings.TrimSpace(q.Get("cursor")); rawCursor != "" {
		cur, err := DecodeCursor(rawCursor, tenant, filterHash)
		if err != nil {
			return PageRequest{}, err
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
	if err != nil {
		return opaqueCursor{}, appErrors.NewCursorInvalidError("invalid pagination cursor signature")
	}
	expectedMAC := computeCursorMAC(payloadBytes)
	if !hmac.Equal(sigBytes, expectedMAC) {
		return opaqueCursor{}, appErrors.NewCursorInvalidError("pagination cursor signature verification failed")
	}
	var cur opaqueCursor
	if err := json.Unmarshal(payloadBytes, &cur); err != nil || cur.LastID == "" {
		return opaqueCursor{}, appErrors.NewCursorInvalidError("invalid pagination cursor payload")
	}
	if cur.Tenant != expectedTenant || cur.FilterHash != expectedFilterHash {
		return opaqueCursor{}, appErrors.NewCursorInvalidError("pagination cursor does not match request tenant or filters")
	}
	return cur, nil
}

func PaginateSlice[T any](r *http.Request, items []T, idFn func(T) string, filterHash string) ([]T, *http.Request, error) {
	pageReq, err := ParsePageRequest(r, filterHash)
	if err != nil {
		return nil, r, err
	}
	startIdx := 0
	if pageReq.LastID != "" {
		found := false
		for i, item := range items {
			if idFn(item) == pageReq.LastID {
				startIdx = i + 1
				found = true
				break
			}
		}
		if !found {
			startIdx = len(items)
		}
	}
	if startIdx > len(items) {
		startIdx = len(items)
	}
	endIdx := startIdx + pageReq.Limit
	if endIdx > len(items) {
		endIdx = len(items)
	}
	paged := make([]T, 0, endIdx-startIdx)
	paged = append(paged, items[startIdx:endIdx]...)
	hasMore := endIdx < len(items)
	var nextCursor string
	if hasMore && len(paged) > 0 {
		nextCursor = EncodeCursor(pageReq.Tenant, pageReq.FilterHash, pageReq.SortKey, idFn(paged[len(paged)-1]))
	}
	pageMeta := &types.PageMeta{
		NextCursor: nextCursor,
		HasMore:    hasMore,
	}
	return paged, WithPageMeta(r, pageMeta), nil
}

func computeCursorMAC(payload []byte) []byte {
	mac := hmac.New(sha256.New, cursorSigningKey)
	mac.Write(payload)
	return mac.Sum(nil)
}

func resolvePaginationTenant(r *http.Request) string {
	if sub := GetSubjectFromContext(r.Context()); sub != nil && sub.TenantID != "" {
		return sub.TenantID
	}
	return strings.TrimSpace(r.Header.Get(constants.HeaderXTenantID))
}

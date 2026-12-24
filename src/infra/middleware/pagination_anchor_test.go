// Package middleware_test checks that a cursor whose row was deleted is rejected, never read as the last page.
package middleware_test

import (
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"internal-developer-platform/src/infra/middleware"
)

func TestPaginateSlice_DeletedCursorRow(t *testing.T) {
	cursor := middleware.EncodeCursor("", "", "", "gone")
	req := httptest.NewRequest("GET", "/items?cursor="+cursor, nil)
	_, _, err := middleware.PaginateSlice(req, []string{"a", "b"}, func(s string) string { return s }, "")
	require.ErrorContains(t, err, "no longer exists")
}

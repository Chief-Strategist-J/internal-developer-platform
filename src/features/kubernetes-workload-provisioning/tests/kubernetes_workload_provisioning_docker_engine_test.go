// Package tests verifies the Docker Engine HTTP adapter against an httptest server listening on a unix socket.
package tests

import (
	"encoding/json"
	"errors"

	"net/http"

	"testing"

	"github.com/stretchr/testify/require"

	sharedErrors "internal-developer-platform/src/shared/errors"
)

const dockerTestAPI = "/v1.43"

func dockerJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func dockerStatusOf(t *testing.T, err error) int {
	t.Helper()
	var appErr *sharedErrors.ApplicationError
	require.True(t, errors.As(err, &appErr), "expected ApplicationError, got %v", err)
	return appErr.StatusCode
}

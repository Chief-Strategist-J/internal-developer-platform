package tests

import (
	"github.com/stretchr/testify/require"
	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/middleware/middlewaretest"
	"net/http"
	"net/http/httptest"
	"testing"
)

func loadTestExternalEndpoints(t *testing.T) map[string]string {
	t.Helper()
	cfg, err := config.LoadConfig("../../../../config/default.yaml")
	require.NoError(t, err)
	eps := cfg.Endpoints.External["environment_management"]
	require.NotEmpty(t, eps)
	return eps
}

func doMuxReq(mux *http.ServeMux, req *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	middlewaretest.As(mux).ServeHTTP(rec, req)
	return rec
}

package tests

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	restv1 "internal-developer-platform/src/features/environment-management/internal/api/rest/v1"
	"internal-developer-platform/src/features/environment-management/internal/infrastructure/lifecycle"
	"internal-developer-platform/src/shared/constants"
)

func TestRoutesExposeSpecifiedPaths(t *testing.T) {
	mux := http.NewServeMux()
	restv1.NewEnvironmentManagementRouter(nil, restv1.NewEnvironmentRegistryHandler(nil), nil, nil).RegisterRoutes(mux)
	for _, want := range []struct{ method, path string }{
		{http.MethodPatch, constants.EndpointEnvClasses},
		{http.MethodPatch, constants.EndpointEnvTypes},
		{http.MethodPost, constants.EndpointEnvironmentsPrefix},
	} {
		if _, pattern := mux.Handler(httptest.NewRequest(want.method, want.path, nil)); pattern == "" {
			t.Errorf("route missing: %s %s", want.method, want.path)
		}
	}
}

func TestReaperStartFailsClosedWithoutDriftInterval(t *testing.T) {
	lc := lifecycle.NewPreviewReaperLifecycle(nil, time.Minute)
	if err := lc.Start(context.Background()); err == nil {
		t.Fatal("start must fail without a configured drift interval")
	}
	lc.SetDriftInterval(time.Minute)
	if err := lc.Start(context.Background()); err != nil {
		t.Fatalf("start with drift interval: %v", err)
	}
	_ = lc.Stop(context.Background())
}

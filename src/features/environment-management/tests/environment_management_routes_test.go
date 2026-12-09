package tests

import (
	"context"
	"net/http"
	"testing"
	"time"

	restv1 "internal-developer-platform/src/features/environment-management/internal/api/rest/v1"
	"internal-developer-platform/src/features/environment-management/internal/infrastructure/lifecycle"
	"internal-developer-platform/src/shared/constants"
)

func TestKernelRoutesExposeSpecifiedMethods(t *testing.T) {
	routes := restv1.NewEnvironmentManagementRouter(nil, restv1.NewEnvironmentRegistryHandler(nil), nil, nil).KernelRoutes()
	have := map[string]bool{}
	for _, r := range routes {
		have[r.Method+" "+r.Pattern] = true
	}
	for _, want := range []string{
		http.MethodPatch + " " + constants.EndpointEnvClasses,
		http.MethodPatch + " " + constants.EndpointEnvTypes,
		http.MethodPost + " " + constants.EndpointEnvironmentsPrefix,
	} {
		if !have[want] {
			t.Errorf("kernel route missing: %s", want)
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

package app

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	kubernetesworkloadprovisioning "internal-developer-platform/src/features/kubernetes-workload-provisioning"
	rbac "internal-developer-platform/src/features/role-based-access-control"
	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/constants"
)

func TestViewerReadsTimelineButCannotWriteIt(t *testing.T) {
	t.Setenv("JWT_SECRET", coexClusterID+coexClusterID)
	cfg, err := config.LoadConfig("../../config/default.yaml")
	if err != nil {
		t.Fatal(err)
	}
	db := openCoexistenceDB(t)
	rbacMW := middleware.NewRBACMiddleware(rbac.BuildModule(rbac.ModuleDeps{DB: db, Config: cfg}).Authorizer())
	mux := http.NewServeMux()
	kubernetesworkloadprovisioning.BuildModule(kubernetesworkloadprovisioning.ModuleDeps{DB: db, Config: cfg, RBACMiddleware: rbacMW}).RegisterRoutes(mux)
	id := "viewer-" + coexClusterID
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"sub": id, "jti": id, "tenantId": id, "roles": []string{"Viewer"},
		"iss": cfg.Auth.Issuer, "exp": time.Now().Add(time.Minute).Unix(),
	}).SignedString([]byte(cfg.Auth.JWTSecret))
	if err != nil {
		t.Fatal(err)
	}
	status := func(method, path string) int {
		req := httptest.NewRequest(method, path, nil)
		req.Header.Set(constants.HeaderAuthorization, constants.BearerPrefix+token)
		req.Header.Set(constants.HeaderXTenantID, id)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec.Code
	}
	if got := status(http.MethodGet, constants.EndpointTimelinePrefix+"?workloadId="+id); got != http.StatusOK {
		t.Errorf("viewer GET timeline: want 200, got %d", got)
	}
	if got := status(http.MethodPost, constants.EndpointTimelinePrefix); got != http.StatusForbidden {
		t.Errorf("viewer POST timeline: want 403, got %d", got)
	}
}

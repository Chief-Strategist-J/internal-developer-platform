package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	restv1 "internal-developer-platform/src/features/service-catalog/internal/api/rest/v1"
	catalogContracts "internal-developer-platform/src/features/service-catalog/internal/contracts"
	catalogService "internal-developer-platform/src/features/service-catalog/internal/service"
	"internal-developer-platform/src/infra/middleware/middlewaretest"
	"internal-developer-platform/src/shared/constants"
)

type stubCatalogRepo struct {
	saved []*catalogContracts.ServiceDescriptor
}

func (r *stubCatalogRepo) RegisterService(_ context.Context, desc *catalogContracts.ServiceDescriptor) error {
	r.saved = append(r.saved, desc)
	return nil
}

func (r *stubCatalogRepo) ListServices(_ context.Context, _ string) ([]catalogContracts.ServiceDescriptor, error) {
	return nil, nil
}

func (r *stubCatalogRepo) GetServiceByID(_ context.Context, _, _ string) (*catalogContracts.ServiceDescriptor, error) {
	return nil, nil
}

func TestRegisterServiceSetsLocationHeaderOn201(t *testing.T) {
	svc := catalogService.NewServiceCatalogService(&stubCatalogRepo{})
	h := restv1.NewServiceCatalogHandler(svc)
	mux := http.NewServeMux()
	restv1.NewServiceCatalogRouter(h, nil).RegisterRoutes(mux)

	payload, _ := json.Marshal(catalogContracts.RegisterServiceInput{
		ID: "svc-orders", TenantID: "tenant-a", Name: "orders", Owner: "team-orders",
	})
	req := httptest.NewRequest(http.MethodPost, constants.EndpointServices, bytes.NewReader(payload))
	req.Header.Set(constants.HeaderContentType, constants.ContentTypeJSON)
	rec := httptest.NewRecorder()
	middlewaretest.As(mux, "tenant-a").ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d body=%s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get(constants.HeaderLocation); got != constants.EndpointServices+"/svc-orders" {
		t.Fatalf("expected Location %q, got %q", constants.EndpointServices+"/svc-orders", got)
	}
}

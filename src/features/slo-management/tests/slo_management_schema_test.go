/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SLO MANAGEMENT SCHEMA, ERROR & SPEC PARITY TESTS

 1. Role:
    - Verifies exhaustive DomainErrorKind -> sharedErrors.ApplicationError mapping against the
    problem catalog (AP-04).
    - Verifies CreateSLODTOToDomain / ParseDeploymentType ACL conversions, OpenAPI 3.1.0 parity,
    and AsyncAPI JSON schema parity for all 7 slo-management domain events.
 2. Invariants:
    - Zero inline comments below package declaration; <= 30 non-blank lines and <= 5 params per func.
*/
package tests

import (
	"context"
	"encoding/json"
	stderrors "errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"internal-developer-platform/src/features/slo-management/internal/contracts"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

func TestSchema_ExhaustiveDomainErrorMapping(t *testing.T) {
	cases := []struct {
		kind   contracts.DomainErrorKind
		status int
		code   string
	}{
		{contracts.DomainErrValidation, 400, "VALIDATION_FAILED"},
		{contracts.DomainErrForbidden, 403, "FORBIDDEN"},
		{contracts.DomainErrNotFound, 404, "NOT_FOUND"},
		{contracts.DomainErrConflict, 409, "STATE_CONFLICT"},
		{contracts.DomainErrDuplicate, 409, "DUPLICATE_RESOURCE"},
		{contracts.DomainErrPreconditionFailed, 412, "PRECONDITION_FAILED"},
		{contracts.DomainErrRuleViolated, 422, "RULE_VIOLATED"},
		{contracts.DomainErrPlanLimitReached, 422, "PLAN_LIMIT_REACHED"},
		{contracts.DomainErrDependencyUnavailable, 503, "DEPENDENCY_UNAVAILABLE"},
		{contracts.DomainErrInternal, 500, "INTERNAL_ERROR"},
	}
	for _, tc := range cases {
		domErr := contracts.NewDomainError(tc.kind, "SLO-RULE-X", "detail")
		appErr := contracts.MapDomainErrorToApplicationError(domErr)
		if appErr == nil || appErr.StatusCode != tc.status || appErr.CanonicalCode != tc.code {
			t.Fatalf("kind %s mapped to %+v, want status=%d code=%s", tc.kind, appErr, tc.status, tc.code)
		}
		if _, ok := sharedErrors.CatalogProblemSpec(appErr.CanonicalCode); !ok {
			t.Fatalf("code %s missing from problem catalog", appErr.CanonicalCode)
		}
	}
}

func TestSchema_UnknownErrorMapsInternal(t *testing.T) {
	appErr := contracts.MapDomainErrorToApplicationError(stderrors.New("boom"))
	if appErr.StatusCode != 500 || appErr.CanonicalCode != "INTERNAL_ERROR" {
		t.Fatalf("unexpected mapping: %+v", appErr)
	}
}

func TestSchema_DTOConversionsAndDeploymentType(t *testing.T) {
	ctx := context.Background()
	if _, err := contracts.CreateSLODTOToDomain(ctx, contracts.CreateSLORequestDTO{}); err == nil {
		t.Fatal("expected error for missing serviceName and name")
	}
	slo, err := contracts.CreateSLODTOToDomain(ctx, contracts.CreateSLORequestDTO{
		TenantID: "tenant-alpha", ServiceName: "orders-api", Namespace: "orders-prod",
		OwnerGroup: "payments", Name: "avail", SLIKind: "availability", TargetPpm: 999000,
		WindowDays: 30, GoodEventsQuery: "g", TotalEventsQuery: "t", MinTrafficFloor: 100,
		MinAbsoluteErrorCount: 5, FreezeMode: "enforce", CRDFamily: "pyrra",
	})
	if err != nil || slo.SLIKind != contracts.SLIKindAvailability || slo.CRDFamily != contracts.CRDFamilyPyrra {
		t.Fatalf("unexpected domain SLO: %+v err=%v", slo, err)
	}
	if dt, err := contracts.ParseDeploymentType("reliability"); err != nil || dt != contracts.DeploymentTypeReliability {
		t.Fatalf("unexpected deployment type: %s err=%v", dt, err)
	}
	if _, err := contracts.ParseDeploymentType("YOLO"); err == nil {
		t.Fatal("expected invalid deploymentType to fail")
	}
}

func TestSchema_OpenAPIAndAsyncAPIParity(t *testing.T) {
	openPath := filepath.Join("..", "..", "..", "..", "src", "api", "contracts", "openapi", "slo-management", "v1", "openapi.yaml")
	raw, err := os.ReadFile(openPath)
	if err != nil {
		t.Fatalf("read openapi spec: %v", err)
	}
	var doc struct {
		OpenAPI    string                    `yaml:"openapi"`
		Paths      map[string]map[string]any `yaml:"paths"`
		Components struct {
			Schemas map[string]yaml.Node `yaml:"schemas"`
		} `yaml:"components"`
	}
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("unmarshal openapi: %v", err)
	}
	if !strings.HasPrefix(doc.OpenAPI, "3.1.") || len(doc.Paths) < 8 {
		t.Fatalf("invalid openapi version or path count: %s %d", doc.OpenAPI, len(doc.Paths))
	}
	for _, req := range []string{"ProblemDetails", "ResponseMeta", "PageMeta"} {
		if _, ok := doc.Components.Schemas[req]; !ok {
			t.Fatalf("missing required schema %s", req)
		}
	}
	assertAsyncAPISchemasExist(t)
}

func assertAsyncAPISchemasExist(t *testing.T) {
	t.Helper()
	names := []string{
		"slo.lifecycle", "budget.evaluated", "burn.alert.dispatched",
		"freeze.updated", "override.created", "override.consumed", "scorecard.generated",
	}
	base := filepath.Join("..", "..", "..", "..", "src", "api", "contracts", "asyncapi", "slo-management", "v1")
	for _, n := range names {
		raw, err := os.ReadFile(filepath.Join(base, n+".json"))
		if err != nil {
			t.Fatalf("missing AsyncAPI schema %s.json: %v", n, err)
		}
		var obj map[string]any
		if err := json.Unmarshal(raw, &obj); err != nil {
			t.Fatalf("invalid AsyncAPI JSON %s.json: %v", n, err)
		}
	}
}

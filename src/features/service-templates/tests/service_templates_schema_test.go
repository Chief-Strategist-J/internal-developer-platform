/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SERVICE TEMPLATES SCHEMA & ERROR MAPPING TESTS

 1. Role:
    - Verifies exhaustive DomainErrorKind -> sharedErrors.ApplicationError mapping against the
    problem catalog (AP-04).
    - Verifies PublishDTOToDomain / InstantiateDTOToDomain anti-corruption mappings and
    src/api/contracts/openapi/service-templates/v1/openapi.yaml 3.1.0 parity.
 2. Invariants:
    - Zero comments below package declaration; <= 30 lines and <= 5 params per function.
*/
package tests

import (
	"context"
	stderrors "errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"internal-developer-platform/src/features/service-templates/internal/contracts"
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
		domErr := contracts.NewDomainError(tc.kind, "RULE-X", "detail")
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

func TestSchema_DTOConversions(t *testing.T) {
	ctx := context.Background()
	_, err := contracts.PublishDTOToDomain(ctx, contracts.PublishTemplateRequestDTO{})
	if err == nil {
		t.Fatal("expected error for missing templateId/semver")
	}
	tpl, err := contracts.PublishDTOToDomain(ctx, contracts.PublishTemplateRequestDTO{
		TenantID: "tenant-alpha", TemplateID: "tpl-go", SemVer: "v1.0.0", Variant: "stateless",
	})
	if err != nil || tpl.Variant != contracts.VariantStateless || tpl.Status != contracts.TemplateStatusDraft {
		t.Fatalf("unexpected domain template: %+v err=%v", tpl, err)
	}
	cmd, err := contracts.InstantiateDTOToDomain(ctx, "tpl-ver-1", contracts.InstantiateTemplateRequestDTO{
		TenantID: "tenant-alpha", ServiceName: "orders-api", Namespace: "orders-dev",
	})
	if err != nil || cmd.TemplateVerID != "tpl-ver-1" || cmd.ServiceName != "orders-api" {
		t.Fatalf("unexpected instantiate cmd: %+v err=%v", cmd, err)
	}
}

func TestSchema_OpenAPISpecParity(t *testing.T) {
	path := filepath.Join("..", "..", "..", "..", "src", "api", "contracts", "openapi", "service-templates", "v1", "openapi.yaml")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read openapi spec: %v", err)
	}
	var doc struct {
		OpenAPI string `yaml:"openapi"`
		Paths   map[string]map[string]struct {
			Summary     string `yaml:"summary"`
			Description string `yaml:"description"`
			OperationID string `yaml:"operationId"`
			Responses   map[string]struct {
				Content map[string]struct {
					Schema struct {
						Ref string `yaml:"$ref"`
					} `yaml:"schema"`
				} `yaml:"content"`
			} `yaml:"responses"`
		} `yaml:"paths"`
		Components struct {
			Schemas map[string]yaml.Node `yaml:"schemas"`
		} `yaml:"components"`
	}
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("unmarshal openapi: %v", err)
	}
	if !strings.HasPrefix(doc.OpenAPI, "3.1.") || len(doc.Paths) < 7 {
		t.Fatalf("invalid openapi version or path count: %s %d", doc.OpenAPI, len(doc.Paths))
	}
	for _, req := range []string{"ProblemDetails", "ResponseMeta", "PageMeta"} {
		if _, ok := doc.Components.Schemas[req]; !ok {
			t.Fatalf("missing required schema %s", req)
		}
	}
}

/*
ALGORITHM & ARCHITECTURE BLUEPRINT: OPENAPI, ARAZZO & PROBLEM CATALOG PARITY TEST

1. Purpose:
  - Enforces contract-parity invariants (API-INV-01, AP-31, AP-91, AG-01, AG-08):
  - Unified OpenAPI v1.yaml and all 16 per-feature OpenAPI v1 specs validate cleanly.
  - Every 4xx/5xx error response uses application/problem+json and ProblemDetails schema.
  - Every operation carries operationId, summary, and description.
  - Problem types in problem-types.yaml align with runtime ApplicationError catalog entries.
  - Arazzo workflow files under contracts/openapi/<feature>/v1/workflows/ parse cleanly.

2. Invariants:
  - Every function <= 30 lines and <= 5 parameters; zero inline comments inside function bodies (C-01).
*/
package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	sharedErrors "internal-developer-platform/src/shared/errors"
)

type openAPIOperation struct {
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
}

type openAPIDoc struct {
	OpenAPI    string                                 `yaml:"openapi"`
	Paths      map[string]map[string]openAPIOperation `yaml:"paths"`
	Components struct {
		Schemas map[string]yaml.Node `yaml:"schemas"`
	} `yaml:"components"`
}

func TestOpenAPI_PerFeatureSpecsAndProblemDetailsParity(t *testing.T) {
	root := filepath.Join("..", "..")
	validateOpenAPIFile(t, filepath.Join(root, "contracts", "openapi", "v1.yaml"))
	features := []string{
		"automated-rollback", "autoscaling", "centralized-observability", "cost-allocation", "deployment-orchestrator", "deployment-strategies",
		"disaster-recovery", "environment-management", "gitops-reconciliation", "health-checks",
		"identity-integration", "image-security", "incident-management", "kubernetes-workload-provisioning", "platform-audit-trail", "platform-regime",
		"policy-as-code", "role-based-access-control", "secrets-management", "self-service-provisioning", "service-catalog",
		"slo-management", "source-control-integration",
	}
	for _, feat := range features {
		validateOpenAPIFile(t, filepath.Join(root, "contracts", "openapi", feat, "v1", "openapi.yaml"))
	}
}

func validateOpenAPIFile(t *testing.T, path string) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	var doc openAPIDoc
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	if !strings.HasPrefix(doc.OpenAPI, "3.1.") || len(doc.Paths) == 0 {
		t.Fatalf("%s invalid version (%q) or empty paths", path, doc.OpenAPI)
	}
	for _, reqSchema := range []string{"ProblemDetails", "ResponseMeta", "PageMeta"} {
		if _, ok := doc.Components.Schemas[reqSchema]; !ok {
			t.Fatalf("%s missing schema %s", path, reqSchema)
		}
	}
	for p, methods := range doc.Paths {
		validateOpenAPIPathMethods(t, path, p, methods)
	}
}

func validateOpenAPIPathMethods(t *testing.T, path, route string, methods map[string]openAPIOperation) {
	t.Helper()
	for m, op := range methods {
		if m == "parameters" || m == "servers" {
			continue
		}
		if op.OperationID == "" || op.Summary == "" || op.Description == "" {
			t.Fatalf("%s %s %s missing operationId/summary/description", path, m, route)
		}
		for status, resp := range op.Responses {
			if strings.HasPrefix(status, "4") || strings.HasPrefix(status, "5") {
				c, ok := resp.Content["application/problem+json"]
				if !ok || c.Schema.Ref != "#/components/schemas/ProblemDetails" {
					t.Fatalf("%s %s %s status %s must reference ProblemDetails", path, m, route, status)
				}
			}
		}
	}
}

func TestProblemTypesCatalog_MatchesRuntimeErrorsAndArazzoWorkflows(t *testing.T) {
	root := filepath.Join("..", "..")
	validateProblemCatalogFile(t, filepath.Join(root, "contracts", "problems", "problem-types.yaml"))
	validateArazzoWorkflowFiles(t, root)
}

func validateProblemCatalogFile(t *testing.T, path string) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read problem-types.yaml: %v", err)
	}
	var cat struct {
		Problems map[string]struct {
			Status int `yaml:"status"`
		} `yaml:"problems"`
	}
	if err := yaml.Unmarshal(raw, &cat); err != nil || len(cat.Problems) < 25 {
		t.Fatalf("invalid problem-types.yaml count=%d err=%v", len(cat.Problems), err)
	}
	for code, item := range cat.Problems {
		spec, ok := sharedErrors.CatalogProblemSpec(code)
		if !ok || spec.Status != item.Status {
			t.Fatalf("catalog mismatch for %s: yaml=%d runtime=%+v ok=%v", code, item.Status, spec, ok)
		}
	}
}

func validateArazzoWorkflowFiles(t *testing.T, root string) {
	t.Helper()
	arazzoFiles, err := filepath.Glob(filepath.Join(root, "contracts", "openapi", "*", "v1", "workflows", "*.arazzo.yaml"))
	if err != nil || len(arazzoFiles) < 2 {
		t.Fatalf("expected >= 2 arazzo workflow files, got %v err=%v", arazzoFiles, err)
	}
	for _, af := range arazzoFiles {
		data, rErr := os.ReadFile(af)
		if rErr != nil {
			t.Fatalf("read %s: %v", af, rErr)
		}
		var doc struct {
			Arazzo    string `yaml:"arazzo"`
			Workflows []struct {
				WorkflowID string      `yaml:"workflowId"`
				Steps      []yaml.Node `yaml:"steps"`
			} `yaml:"workflows"`
		}
		if yErr := yaml.Unmarshal(data, &doc); yErr != nil || doc.Arazzo == "" || len(doc.Workflows) == 0 || len(doc.Workflows[0].Steps) == 0 {
			t.Fatalf("invalid arazzo workflow %s: %v", af, yErr)
		}
	}
}

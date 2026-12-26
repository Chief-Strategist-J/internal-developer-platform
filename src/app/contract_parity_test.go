/*
ALGORITHM & ARCHITECTURE BLUEPRINT: OPENAPI, ARAZZO & PROBLEM CATALOG PARITY TEST

1. Purpose:
  - Enforces contract-parity invariants (API-INV-01, AP-31, AP-91, AG-01, AG-08):
  - Unified OpenAPI v1.yaml and all 25 per-feature OpenAPI v1 specs validate cleanly.
  - Every 4xx/5xx error response uses application/problem+json and ProblemDetails schema.
  - Every operation carries operationId, summary, and description.
  - Problem types in problem-types.yaml align with runtime ApplicationError catalog entries.
  - Arazzo workflow files under src/api/contracts/openapi/<feature>/v1/workflows/ parse cleanly.

2. Invariants:
  - Every function <= 30 lines and <= 5 parameters; zero inline comments inside function bodies (C-01).
*/
package app

import (
	"os"
	"path/filepath"
	"sort"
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
		Schemas         map[string]yaml.Node `yaml:"schemas"`
		SecuritySchemes map[string]yaml.Node `yaml:"securitySchemes"`
	} `yaml:"components"`
}

func TestOpenAPI_PerFeatureSpecsAndProblemDetailsParity(t *testing.T) {
	root := filepath.Join("..", "..")
	v1Path := filepath.Join(root, "src", "api", "contracts", "openapi", "v1.yaml")
	validateOpenAPIFile(t, v1Path)
	validateLocalSchemaRefs(t, v1Path, true)
	specs, err := filepath.Glob(filepath.Join(root, "src", "api", "contracts", "openapi", "*", "v1", "openapi.yaml"))
	if err != nil || len(specs) < 25 {
		t.Fatalf("expected >= 25 per-feature openapi specs, got %d err=%v", len(specs), err)
	}
	for _, spec := range specs {
		validateOpenAPIFile(t, spec)
		validateLocalSchemaRefs(t, spec, true)
	}
}

func validateLocalSchemaRefs(t *testing.T, path string, failOnMissing bool) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	var doc openAPIDoc
	var root yaml.Node
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	if err := yaml.Unmarshal(raw, &root); err != nil {
		t.Fatalf("parse yaml node %s: %v", path, err)
	}
	missing := make(map[string]struct{})
	collectMissingSchemaRefs(&root, doc.Components.Schemas, missing)
	if len(missing) == 0 {
		return
	}
	names := make([]string, 0, len(missing))
	for name := range missing {
		names = append(names, name)
	}
	sort.Strings(names)
	if failOnMissing {
		t.Fatalf("%s unresolved local schema $refs: %v", path, names)
	}
	t.Logf("WARN: %s has unresolved local schema $refs: %v", path, names)
}

func collectMissingSchemaRefs(node *yaml.Node, schemas map[string]yaml.Node, missing map[string]struct{}) {
	if node == nil {
		return
	}
	if node.Kind == yaml.MappingNode {
		for i := 0; i+1 < len(node.Content); i += 2 {
			k, v := node.Content[i], node.Content[i+1]
			if k.Value == "$ref" && v.Kind == yaml.ScalarNode {
				recordIfMissingSchemaRef(v.Value, schemas, missing)
			}
			collectMissingSchemaRefs(v, schemas, missing)
		}
		return
	}
	for _, child := range node.Content {
		collectMissingSchemaRefs(child, schemas, missing)
	}
}

func recordIfMissingSchemaRef(ref string, schemas map[string]yaml.Node, missing map[string]struct{}) {
	const prefix = "#/components/schemas/"
	if !strings.HasPrefix(ref, prefix) {
		return
	}
	name := strings.TrimPrefix(ref, prefix)
	if _, ok := schemas[name]; !ok {
		missing[name] = struct{}{}
	}
}

func validateOpenAPIFile(t *testing.T, path string) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	if strings.Contains(string(raw), "x-idempotency-key") {
		t.Fatalf("%s uses lowercase x-idempotency-key; must use Idempotency-Key", path)
	}
	var doc openAPIDoc
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	if !strings.HasPrefix(doc.OpenAPI, "3.1.") || len(doc.Paths) == 0 {
		t.Fatalf("%s invalid version (%q) or empty paths", path, doc.OpenAPI)
	}
	if len(doc.Components.SecuritySchemes) == 0 {
		t.Fatalf("%s missing components.securitySchemes", path)
	}
	for _, reqSchema := range []string{"ProblemDetails", "ResponseMeta", "PageMeta"} {
		if _, ok := doc.Components.Schemas[reqSchema]; !ok {
			t.Fatalf("%s missing schema %s", path, reqSchema)
		}
	}
	validateProblemDetailsSchema(t, path, doc.Components.Schemas["ProblemDetails"])
	for p, methods := range doc.Paths {
		validateOpenAPIPathMethods(t, path, p, methods)
	}
}

func validateProblemDetailsSchema(t *testing.T, path string, node yaml.Node) {
	t.Helper()
	var pd struct {
		Required   []string             `yaml:"required"`
		Properties map[string]yaml.Node `yaml:"properties"`
	}
	if err := node.Decode(&pd); err != nil {
		t.Fatalf("%s decode ProblemDetails: %v", path, err)
	}
	for _, req := range pd.Required {
		if _, ok := pd.Properties[req]; !ok {
			t.Fatalf("%s ProblemDetails required field %q missing from properties", path, req)
		}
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
	validateProblemCatalogFile(t, filepath.Join(root, "src", "api", "contracts", "problems", "problem-types.yaml"))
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
	arazzoFiles, err := filepath.Glob(filepath.Join(root, "src", "api", "contracts", "openapi", "*", "v1", "workflows", "*.arazzo.yaml"))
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

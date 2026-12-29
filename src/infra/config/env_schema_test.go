/*
Package config tests enforce parity between config/default.yaml, config/endpoints.yaml, and config/env.schema.
*/
package config

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"gopkg.in/yaml.v3"
)

type jsonSchemaNode struct {
	Type                 string                    `json:"type"`
	Properties           map[string]jsonSchemaNode `json:"properties"`
	Items                *jsonSchemaNode           `json:"items"`
	Enum                 []any                     `json:"enum"`
	Minimum              *float64                  `json:"minimum"`
	Maximum              *float64                  `json:"maximum"`
	MinLength            *int                      `json:"minLength"`
	AdditionalProperties *bool                     `json:"additionalProperties"`
}

func TestEnvSchemaMatchesDefaultYAML(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("get working dir: %v", err)
	}
	configDir := filepath.Join(wd, "../../../config")

	schemaRaw, err := os.ReadFile(filepath.Join(configDir, "env.schema"))
	if err != nil {
		t.Fatalf("read env.schema: %v", err)
	}
	var schema jsonSchemaNode
	if err := json.Unmarshal(schemaRaw, &schema); err != nil {
		t.Fatalf("parse env.schema JSON: %v", err)
	}
	if schema.Type != "object" || len(schema.Properties) == 0 {
		t.Fatalf("env.schema root must be an object with properties")
	}

	defaultRaw, err := os.ReadFile(filepath.Join(configDir, "default.yaml"))
	if err != nil {
		t.Fatalf("read default.yaml: %v", err)
	}
	var defaultData map[string]any
	if err := yaml.Unmarshal(defaultRaw, &defaultData); err != nil {
		t.Fatalf("parse default.yaml: %v", err)
	}

	// Empty in default.yaml because they are injected via environment variables.
	envSuppliedSecrets := map[string]bool{
		"database.url":    true,
		"auth.jwt_secret": true,
	}

	for key := range schema.Properties {
		if _, ok := defaultData[key]; !ok {
			t.Errorf("env.schema declares top-level key %q absent from default.yaml", key)
		}
	}
	validateNodeAgainstSchema(t, "", defaultData, schema, envSuppliedSecrets)
}

func TestEndpointsYAMLIsValid(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("get working dir: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(wd, "../../../config/endpoints.yaml"))
	if err != nil {
		t.Fatalf("read endpoints.yaml: %v", err)
	}
	var parsed struct {
		BasePath string                       `yaml:"base_path"`
		Routes   map[string]map[string]string `yaml:"routes"`
		External map[string]map[string]string `yaml:"external"`
	}
	if err := yaml.Unmarshal(raw, &parsed); err != nil {
		t.Fatalf("parse endpoints.yaml: %v", err)
	}
	if parsed.BasePath == "" || len(parsed.Routes) == 0 {
		t.Fatalf("endpoints.yaml must define base_path and non-empty routes")
	}
}

func validateNodeAgainstSchema(t *testing.T, path string, val any, node jsonSchemaNode, envSuppliedSecrets map[string]bool) {
	t.Helper()
	switch v := val.(type) {
	case map[string]any:
		if node.Type != "" && node.Type != "object" {
			t.Errorf("%s: expected %s, got object", path, node.Type)
			return
		}
		if len(node.Properties) == 0 {
			return
		}
		for k, child := range v {
			childPath := k
			if path != "" {
				childPath = path + "." + k
			}
			childSchema, ok := node.Properties[k]
			if !ok {
				t.Errorf("%s: missing from config/env.schema", childPath)
				continue
			}
			validateNodeAgainstSchema(t, childPath, child, childSchema, envSuppliedSecrets)
		}
	case []any:
		if node.Type != "" && node.Type != "array" {
			t.Errorf("%s: expected %s, got array", path, node.Type)
			return
		}
		if node.Items != nil {
			for _, item := range v {
				validateNodeAgainstSchema(t, path+"[]", item, *node.Items, envSuppliedSecrets)
			}
		}
	case string:
		if node.Type != "" && node.Type != "string" {
			t.Errorf("%s: expected %s, got string", path, node.Type)
			return
		}
		if envSuppliedSecrets[path] && v == "" {
			return
		}
		if node.MinLength != nil && len(v) < *node.MinLength {
			t.Errorf("%s: length %d < minLength %d", path, len(v), *node.MinLength)
		}
		if len(node.Enum) > 0 && !slices.ContainsFunc(node.Enum, func(e any) bool { return e == v }) {
			t.Errorf("%s: value %q not in enum %v", path, v, node.Enum)
		}
	case bool:
		if node.Type != "" && node.Type != "boolean" {
			t.Errorf("%s: expected %s, got boolean", path, node.Type)
		}
	case int:
		checkNumeric(t, path, float64(v), true, node)
	case int64:
		checkNumeric(t, path, float64(v), true, node)
	case float64:
		isInt := math.Trunc(v) == v
		checkNumeric(t, path, v, isInt, node)
	}
}

func checkNumeric(t *testing.T, path string, v float64, isInt bool, node jsonSchemaNode) {
	t.Helper()
	switch node.Type {
	case "", "number":
	case "integer":
		if !isInt {
			t.Errorf("%s: expected integer, got %v", path, v)
			return
		}
	default:
		t.Errorf("%s: expected %s, got number %v", path, node.Type, v)
		return
	}
	if node.Minimum != nil && v < *node.Minimum {
		t.Errorf("%s: value %v < minimum %v", path, v, *node.Minimum)
	}
	if node.Maximum != nil && v > *node.Maximum {
		t.Errorf("%s: value %v > maximum %v", path, v, *node.Maximum)
	}
}

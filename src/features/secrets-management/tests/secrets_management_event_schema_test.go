package tests

import (
	"encoding/json"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"internal-developer-platform/src/features/secrets-management/internal/contracts"
)

func TestEveryEventHasASchemaMatchingThePayload(t *testing.T) {
	declared := regexp.MustCompile(`eventPrefix \+ "([a-z_]+)" \+ eventSuffix`)
	var names []string
	for _, file := range []string{"secrets-management.types.go", "secrets-management.lease.types.go"} {
		src, err := os.ReadFile("../internal/contracts/" + file)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range declared.FindAllStringSubmatch(string(src), -1) {
			names = append(names, m[1])
		}
	}
	if len(names) == 0 {
		t.Fatal("no events found")
	}
	for _, name := range names {
		raw, err := os.ReadFile("../../../../src/api/contracts/asyncapi/secrets-management/v1/" + name + ".json")
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		var schema struct {
			Properties map[string]any `json:"properties"`
		}
		if err := json.Unmarshal(raw, &schema); err != nil {
			t.Fatal(err)
		}
		payload := reflect.TypeFor[contracts.AuditPayload]()
		for i := range payload.NumField() {
			field, _, _ := strings.Cut(payload.Field(i).Tag.Get("json"), ",")
			if _, ok := schema.Properties[field]; !ok {
				t.Errorf("%s: schema misses %s", name, field)
			}
		}
	}
}

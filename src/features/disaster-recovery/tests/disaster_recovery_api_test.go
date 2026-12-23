// Package tests provides HTTP API integration tests for Disaster Recovery Ingress endpoints.
//
// Architectural Blueprint:
// - Step 14 Tests: Tests complete HTTP REST control plane lifecycle:
//   - Plans: POST/GET /api/v1/dr/plans, :checkReadiness
//   - Incidents: :declare, :approve
//   - Failovers: POST /api/v1/dr/failovers, :approve, :abort
//   - Fencing: :fence, /epoch
//   - Failbacks: POST /api/v1/dr/failbacks
//   - Drills: POST /api/v1/dr/drills
//   - Restores: POST /api/v1/dr/restores
//   - Breakglass: POST /api/v1/dr/breakglass:activate
//
// - Zero inline comments inside function bodies.
package tests

import (
	"encoding/json"

	"testing"

	"internal-developer-platform/src/shared/types"
)

// responseID returns data.<field> of a success envelope; later calls address the record by it.
func responseID(t *testing.T, body []byte, field string) string {
	t.Helper()
	var resp types.ApiResponse
	_ = json.Unmarshal(body, &resp)
	data, _ := resp.Data.(map[string]any)
	id, _ := data[field].(string)
	if id == "" {
		t.Fatalf("expected data.%s in response, got %s", field, body)
	}
	return id
}

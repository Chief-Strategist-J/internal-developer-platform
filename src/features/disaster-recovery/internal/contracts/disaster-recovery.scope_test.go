package contracts

import "testing"

func TestDeclareIncidentScopeMatchesTheDatabaseList(t *testing.T) {
	cmd := DeclareIncidentCommand{TenantID: "t-1", PlanID: "p-1", Declarer: "ops", EvidenceLinks: []string{"https://example.test/1"}}
	for scope, ok := range map[DisasterScope]bool{
		"ZONE": true, "REGION": true, "PROVIDER_GLOBAL": true, "DATA_CORRUPTION": true, "SECURITY_COMPROMISE": true,
		"REGION_WIDE": false, "TRUST_ANCHOR_COMPROMISE": false, "": false,
	} {
		cmd.Scope = scope
		if err := ValidateDeclareIncidentCommand(cmd); (err == nil) != ok {
			t.Errorf("scope %q: err=%v", scope, err)
		}
	}
}

package tests

import (
	"testing"

	catalogContracts "internal-developer-platform/src/features/service-catalog/internal/contracts"
	catalogRules "internal-developer-platform/src/features/service-catalog/internal/domain/rules"
)

func TestCanTransitionServiceStatus(t *testing.T) {
	if !catalogRules.CanTransitionServiceStatus(catalogContracts.ServiceStatusDraft, catalogContracts.ServiceStatusActive) {
		t.Errorf("expected transition draft -> active to be valid")
	}
	if catalogRules.CanTransitionServiceStatus(catalogContracts.ServiceStatusDraft, catalogContracts.ServiceStatusDeprecated) {
		t.Errorf("expected transition draft -> deprecated to be invalid")
	}
}

func TestRegisterServiceRejectsBlankValues(t *testing.T) {
	valid := catalogContracts.RegisterServiceInput{ID: "a", TenantID: "t", Name: "n", Owner: "o"}
	if err := catalogContracts.ValidateRegisterServiceInput(valid); err != nil {
		t.Fatalf("valid input rejected: %v", err)
	}
	for field, input := range map[string]catalogContracts.RegisterServiceInput{
		"id":    {ID: "  ", TenantID: "t", Name: "n", Owner: "o"},
		"name":  {ID: "a", TenantID: "t", Name: "  ", Owner: "o"},
		"owner": {ID: "a", TenantID: "t", Name: "n", Owner: "  "},
	} {
		if catalogContracts.ValidateRegisterServiceInput(input) == nil {
			t.Errorf("blank %s accepted", field)
		}
	}
}

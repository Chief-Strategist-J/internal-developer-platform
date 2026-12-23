package tests

import (
	"internal-developer-platform/src/features/secrets-management/internal/contracts"
	"testing"
)

func smtMust(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func smtUnique(t *testing.T, prefix string) string {
	t.Helper()
	id, err := contracts.DefaultRuntime().IDs.NewID()
	if err != nil {
		t.Fatal(err)
	}
	return prefix + "-" + id
}

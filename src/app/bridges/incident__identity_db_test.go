package bridges_test

import (
	"context"
	"testing"

	"internal-developer-platform/src/app/bridges"
	identityintegration "internal-developer-platform/src/features/identity-integration"
)

func TestBRINC04_UnknownSubjectIsNotATenantMember(t *testing.T) {
	db := openIdentityTestDB(t)
	identity := identityintegration.BuildModule(identityintegration.ModuleDeps{DB: db})
	found, err := bridges.NewIncidentMemberBridge(identity).IsActiveMember(context.Background(), "tenant-incident-bridge", "no-such-subject")
	if err != nil {
		t.Fatal(err)
	}
	if found {
		t.Fatal("an unknown subject was accepted as a tenant member")
	}
}

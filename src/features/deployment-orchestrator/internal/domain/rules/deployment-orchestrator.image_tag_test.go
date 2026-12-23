package rules

import (
	"strings"
	"testing"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
)

func TestImageTagNeedsPermission(t *testing.T) {
	req := contracts.DeployRequest{ImageRepository: "host:5000/app:v1", ImageDigest: "sha256:" + strings.Repeat("a", 64)}
	if validateImageRef(req, BuildPolicy{}) == nil {
		t.Fatal("a tag was accepted")
	}
	if err := validateImageRef(req, BuildPolicy{TagAllowed: true}); err != nil {
		t.Fatal(err)
	}
	req.ImageRepository = "host:5000/app"
	if err := validateImageRef(req, BuildPolicy{}); err != nil {
		t.Fatalf("a registry port is not a tag: %v", err)
	}
}

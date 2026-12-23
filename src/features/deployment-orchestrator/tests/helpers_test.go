package tests

import (
	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	sharedErrors "internal-developer-platform/src/shared/errors"
	"net/http"
)

func isValidationError(err error) bool {
	appErr, ok := sharedErrors.AsApplicationError(err)
	return ok && appErr.StatusCode == http.StatusBadRequest && appErr.CanonicalCode == "VALIDATION_FAILED"
}

func pbRequest(tenant, mode string) contracts.DeployRequest {
	return contracts.DeployRequest{
		TenantID: tenant, ServiceName: "demo-app", Environment: "staging", BuildMode: mode,
		RepositoryID: "repo-1", CommitSHA: pbCommit, DockerfilePath: "Dockerfile", ContextDir: ".", Ref: "main",
	}
}

const (
	pbCommit   = "0123456789abcdef0123456789abcdef01234567"
	pbRegistry = "registry.example/"
	pbDigest   = "sha256:1111111111111111111111111111111111111111111111111111111111111111"
	pbAuthor   = "Jane Doe"
	pbMessage  = "secret commit subject"
)

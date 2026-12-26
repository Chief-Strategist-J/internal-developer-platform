// Package tests checks that cancelling a build that is not running is a conflict, not a server error.
package tests

import (
	"context"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/infrastructure/ports"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

func TestCancelFinishedBuildIsConflict(t *testing.T) {
	env := newEnv(t)
	_, err := env.repo.CancelBuild(context.Background(), env.tenant("a"), uuid.NewString(), contracts.AsyncOperation{}, ports.OutboxEvent{})
	appErr, ok := sharedErrors.AsApplicationError(err)
	require.True(t, ok, "got %v", err)
	require.Equal(t, http.StatusConflict, appErr.StatusCode)
}

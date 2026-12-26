package tests

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"internal-developer-platform/src/features/gitops-reconciliation/internal/contracts"
)

func TestWithCauseKeepsPublicMessageAndBothErrors(t *testing.T) {
	public, cause := errors.New("public"), errors.New("cause")
	err := contracts.WithCause(public, cause)

	require.Equal(t, public.Error(), err.Error())
	require.ErrorIs(t, err, public)
	require.ErrorIs(t, err, cause)
}

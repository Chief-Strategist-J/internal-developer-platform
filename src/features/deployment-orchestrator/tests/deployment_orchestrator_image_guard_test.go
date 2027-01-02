package tests

import (
	"testing"

	"github.com/stretchr/testify/require"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/domain/rules"
)

func TestImageDeletableOnlyWhenProvenUnused(t *testing.T) {
	const digest = "sha256:aaaa"
	require.NoError(t, rules.ImageDeletable([]string{"registry.example/app@sha256:bbbb"}, false, digest))
	require.Error(t, rules.ImageDeletable([]string{"registry.example/other-tenant@" + digest}, false, digest))
	require.Error(t, rules.ImageDeletable(nil, true, digest))
	require.Error(t, rules.ImageDeletable(nil, false, ""))
}

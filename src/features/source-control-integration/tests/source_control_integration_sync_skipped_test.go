package tests

import (
	"testing"

	"internal-developer-platform/src/features/source-control-integration/internal/contracts"

	"github.com/stretchr/testify/require"
)

func TestSCISyncSkippedRepositoriesWarnings(t *testing.T) {
	require.Empty(t, contracts.SkippedRepositories{}.Warnings())
	got := contracts.SkippedRepositories{"b": {"o/three"}, "a": {"o/one", "o/two"}}.Warnings()
	require.Equal(t, []string{"skipped (a): o/one, o/two", "skipped (b): o/three"}, got)
}

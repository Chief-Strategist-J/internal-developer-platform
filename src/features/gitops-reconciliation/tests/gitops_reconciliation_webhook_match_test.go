package tests

import (
	"testing"

	"internal-developer-platform/src/features/gitops-reconciliation/internal/infrastructure/adapters"
	"internal-developer-platform/src/infra/clients/argocd"

	"github.com/stretchr/testify/require"
)

func TestSourceTracksPushedRepositoryAndBranch(t *testing.T) {
	src := argocd.ApplicationSource{RepoURL: "https://github.com/Org/app.git", TargetRevision: "main"}
	require.True(t, adapters.SourceTracks(src, "https://github.com/org/app", "refs/heads/main"))
	require.False(t, adapters.SourceTracks(src, "https://github.com/org/app", "dev"))
	require.False(t, adapters.SourceTracks(src, "https://github.com/org/other", "main"))
	src.TargetRevision = "HEAD"
	require.True(t, adapters.SourceTracks(src, "https://github.com/org/app.git", "main"))
}

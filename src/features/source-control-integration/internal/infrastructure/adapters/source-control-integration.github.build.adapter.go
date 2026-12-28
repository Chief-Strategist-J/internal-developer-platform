/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL GITHUB BUILD SOURCE ADAPTER (V.3 role 11, AP-84)

 1. Role:
    - Implements ports.BuildSourceProvider on the GitHub adapter through the shared client archive and artifact download path.
 2. Invariants:
    - Errors map through mapGitHubError; provider text never crosses the port. Zero inline comments below this header.
*/
package adapters

import (
	"context"

	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
)

func (g *GitHubAdapter) DownloadArchive(ctx context.Context, t contracts.ProviderTarget, repo contracts.Repository, sha string, maxBytes int) ([]byte, error) {
	opts, err := g.opts(ctx, t)
	if err != nil {
		return nil, err
	}
	var raw []byte
	err = ghSpan(ctx, "download_tarball", func(ctx context.Context) (e error) {
		raw, e = g.gh.DownloadTarball(ctx, opts, ghRepoRef(repo), sha, maxBytes)
		return e
	})
	if err != nil {
		return nil, mapGitHubError(err)
	}
	return raw, nil
}

func (g *GitHubAdapter) ReadArtifactFile(ctx context.Context, t contracts.ProviderTarget, repo contracts.Repository, artifactID, fileName string) (string, error) {
	opts, err := g.opts(ctx, t)
	if err != nil {
		return "", err
	}
	var text string
	err = ghSpan(ctx, "read_artifact_file", func(ctx context.Context) (e error) {
		text, e = g.gh.ReadArtifactFile(ctx, opts, ghRepoRef(repo), artifactID, fileName)
		return e
	})
	if err != nil {
		return "", mapGitHubError(err)
	}
	return text, nil
}

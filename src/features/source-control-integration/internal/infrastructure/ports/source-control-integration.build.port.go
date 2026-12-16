/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL BUILD SOURCE PORT (V.3 role 10, AP-84)

 1. Role:
    - Optional provider capability to download a commit archive and read one file of a workflow artifact.
 2. Invariants:
    - Adapters never place the token in a URL and strip it on redirects. Zero inline comments below this header.
*/
package ports

import (
	"context"

	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
)

type BuildSourceProvider interface {
	DownloadArchive(ctx context.Context, t contracts.ProviderTarget, repo contracts.Repository, sha string, maxBytes int) ([]byte, error)
	ReadArtifactFile(ctx context.Context, t contracts.ProviderTarget, repo contracts.Repository, artifactID, fileName string) (string, error)
}

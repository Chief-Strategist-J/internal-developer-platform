/*
ALGORITHM & ARCHITECTURE BLUEPRINT: GITHUB SOURCE ARCHIVE AND ARTIFACT DOWNLOAD (AP-84, I-146, I-56)

 1. Role:
    - Downloads a commit tarball and a workflow artifact file through the same credential-stripping, host-allow-listed redirect path as workflow logs.
 2. Invariants:
    - The token travels only in the Authorization header of the first request; the redirected download is unauthenticated and must pass the host allow list and SSRF block.
    - Size is capped by the caller supplied limit and artifact entries reuse the zip bounds of log archives. Zero inline comments below this header.
*/
package github

import (
	"context"
	"net/http"
	"net/url"
)

func (c *Client) DownloadTarball(ctx context.Context, opts RequestOptions, repo RepoRef, sha string, maxBytes int) ([]byte, error) {
	path := "/repos/" + url.PathEscape(repo.Owner) + "/" + url.PathEscape(repo.Name) + "/tarball/" + url.PathEscape(sha)
	return c.downloadWithSafeRedirect(ctx, opts, path, maxBytes)
}

func (c *Client) ReadArtifactFile(ctx context.Context, opts RequestOptions, repo RepoRef, artifactID, fileName string) (string, error) {
	path := "/repos/" + url.PathEscape(repo.Owner) + "/" + url.PathEscape(repo.Name) + "/actions/artifacts/" + url.PathEscape(artifactID) + "/zip"
	raw, err := c.downloadWithSafeRedirect(ctx, opts, path, c.cfg.LogDownload.MaxArchiveBytes)
	if err != nil {
		return "", err
	}
	res, err := parseLogZip(raw, c.cfg.LogDownload)
	if err != nil {
		return "", err
	}
	for _, e := range res.Entries {
		if e.Name == fileName {
			return e.Content, nil
		}
	}
	return "", &APIError{StatusCode: http.StatusNotFound, Kind: ErrKindNotFound}
}

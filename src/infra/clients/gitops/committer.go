package gitops

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"time"

	"internal-developer-platform/src/shared/errors"
)

type GitManifestCommitter struct {
	signingSecret []byte
}

func NewGitManifestCommitter(signingSecret []byte) *GitManifestCommitter {
	if len(signingSecret) == 0 {
		signingSecret = []byte(DefaultGitopsSigningSecret)
	}
	return &GitManifestCommitter{
		signingSecret: signingSecret,
	}
}

func (c *GitManifestCommitter) Commit(ctx context.Context, req CommitRequest) (*CommitResult, error) {
	if err := validateCommitRequest(req); err != nil {
		return nil, err
	}

	treeSHA, err := computeTreeSHA(req.Files)
	if err != nil {
		return nil, err
	}

	committedAt := time.Now().UTC()
	commitSHA := computeCommitSHA(treeSHA, req, committedAt)
	signature := c.signCommit(commitSHA, req.SignKeyID)

	return &CommitResult{
		CommitSHA:   commitSHA,
		TreeSHA:     treeSHA,
		Branch:      req.Branch,
		Signature:   signature,
		CommittedAt: committedAt,
	}, nil
}

func validateCommitRequest(req CommitRequest) error {
	if req.Author == "" || req.Email == "" {
		return errors.NewValidationError("author and email are required for git commit")
	}
	if req.Branch == "" {
		return errors.NewValidationError("branch is required for git commit")
	}
	if req.Message == "" {
		return errors.NewValidationError("commit message is required")
	}
	if len(req.Files) == 0 {
		return errors.NewValidationError("at least one manifest file is required to commit")
	}
	return nil
}

func computeTreeSHA(files []ManifestFile) (string, error) {
	sortedFiles := make([]ManifestFile, len(files))
	copy(sortedFiles, files)
	sort.Slice(sortedFiles, func(i, j int) bool {
		return sortedFiles[i].Path < sortedFiles[j].Path
	})

	treeHasher := sha256.New()
	for _, file := range sortedFiles {
		if file.Path == "" || file.Content == "" {
			return "", errors.NewValidationError("manifest file path and content cannot be empty")
		}
		treeHasher.Write([]byte(fmt.Sprintf("%s:%d:%s\n", file.Path, len(file.Content), file.Content)))
	}
	return hex.EncodeToString(treeHasher.Sum(nil)), nil
}

func computeCommitSHA(treeSHA string, req CommitRequest, committedAt time.Time) string {
	commitData := fmt.Sprintf("tree %s\nauthor %s <%s> %d\ncommitter %s <%s> %d\n\n%s\n",
		treeSHA,
		req.Author, req.Email, committedAt.Unix(),
		req.Author, req.Email, committedAt.Unix(),
		req.Message,
	)
	commitHasher := sha256.New()
	commitHasher.Write([]byte(commitData))
	return hex.EncodeToString(commitHasher.Sum(nil))
}

func (c *GitManifestCommitter) signCommit(commitSHA string, signKeyID string) string {
	sigHasher := hmac.New(sha256.New, c.signingSecret)
	sigHasher.Write([]byte(commitSHA + ":" + signKeyID))
	return hex.EncodeToString(sigHasher.Sum(nil))
}

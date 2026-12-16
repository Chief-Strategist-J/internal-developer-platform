/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL LOCAL GIT & WEBHOOK DISPATCH RULES (5.G, I-53, SEC-PATH)

 1. Role:
    - Pure path containment validation, protected-branch enforcement for local writes, deterministic job parameter digests, and webhook event classification.
 2. Invariants:
    - Rejects .., .git, absolute paths, and unsafe segments before any filesystem adapter is invoked; zero external imports. Zero inline comments below this header.
*/
package rules

import (
	"slices"
	"strings"

	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
)

const maxErrSummaryBytes = 512

var knownWebhookEvents = []string{
	"push",
	"create",
	"delete",
	"workflow_run",
	"workflow_job",
	"pull_request",
	"check_suite",
	"installation",
	"installation_repositories",
}

func IsKnownWebhookEvent(eventType string) bool {
	return slices.Contains(knownWebhookEvents, strings.ToLower(strings.TrimSpace(eventType)))
}

func SanitizeSegment(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" || s == "." || s == ".." || s == ".git" || strings.ContainsAny(s, "/\\:\x00") {
		return "", contracts.ErrPathUnsafe
	}
	return s, nil
}

func WorkspaceRelPath(tenantID, userID, repoID string) (string, error) {
	t, err := SanitizeSegment(tenantID)
	if err != nil {
		return "", err
	}
	u, err := SanitizeSegment(userID)
	if err != nil {
		return "", err
	}
	r, err := SanitizeSegment(repoID)
	if err != nil {
		return "", err
	}
	return t + "/" + u + "/" + r, nil
}

func ValidateLocalFilePath(raw string) error {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || len(trimmed) > 512 || strings.HasPrefix(trimmed, "/") || strings.ContainsAny(trimmed, "\\\x00") {
		return contracts.ErrPathUnsafe
	}
	for _, seg := range strings.Split(trimmed, "/") {
		if seg == "" || seg == "." || seg == ".." || seg == ".git" {
			return contracts.ErrPathUnsafe
		}
	}
	return nil
}

func CanWriteLocalBranch(repo contracts.Repository, defaults []string, branch string) error {
	if strings.TrimSpace(branch) == "" || IsProtected(repo, defaults, branch) {
		return contracts.ErrProtectedBranch
	}
	return nil
}

func LocalJobDigest(cmd contracts.LocalGitCommand) string {
	parts := []string{cmd.Operation, cmd.Branch, cmd.BaseBranch, cmd.HeadBranch, cmd.Message}
	if cmd.CreateBranch {
		parts = append(parts, "create:true")
	}
	for _, f := range cmd.Files {
		parts = append(parts, f.Path, f.Content)
	}
	return digest(parts...)
}

func SanitizeErrorSummary(err error) string {
	if err == nil {
		return ""
	}
	clean := RedactLogSecrets(err.Error())
	if len(clean) > maxErrSummaryBytes {
		return clean[:maxErrSummaryBytes]
	}
	return clean
}

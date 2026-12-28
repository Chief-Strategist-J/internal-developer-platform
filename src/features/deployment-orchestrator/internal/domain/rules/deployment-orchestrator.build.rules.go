/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR BUILD RULES (V.3 role 05, SV-58)

 1. Role:
    - Pure admission and source-shape rules for the server and ci build modes.
 2. Invariants:
    - Zero IO, zero state. Admission flags are injected by the caller from config (build.server.enabled, entitlement).
    - Zero inline comments below this header.
*/
package rules

import (
	"regexp"
	"strings"
	"unicode"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

var (
	commitSHAPattern  = regexp.MustCompile(`^[0-9a-f]{40}$`)
	buildNamePattern  = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._/-]*$`)
	buildDigestOutput = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
)

type BuildPolicy struct {
	ServerEnabled bool
	CIAllowed     bool
	TagAllowed    bool

	ProtectedNamespaces []string
}

func IsPlatformBuilt(mode string) bool {
	return mode == contracts.BuildModeServer || mode == contracts.BuildModeCI
}

func admitServer(policy BuildPolicy) error {
	if !policy.ServerEnabled {
		return sharedErrors.NewRuleViolationError(contracts.RuleBuildServerOff, contracts.MsgBuildServerOff)
	}
	return nil
}

func admitCI(policy BuildPolicy) error {
	if !policy.CIAllowed {
		return sharedErrors.NewRuleViolationError(contracts.RuleBuildModePremium, contracts.MsgBuildModePremium)
	}
	return nil
}

func validateBuiltSource(req contracts.DeployRequest) error {
	if err := validateBuildNames(req); err != nil {
		return err
	}
	if !IsPlatformBuilt(req.BuildMode) {
		return nil
	}
	if err := rejectForgedProvenance(req); err != nil {
		return err
	}
	if req.RepositoryID == "" {
		return fieldError(contracts.PointerRepositoryID, contracts.MsgBuildSource, contracts.RuleBuildSource)
	}
	if !commitSHAPattern.MatchString(req.CommitSHA) {
		return fieldError(contracts.PointerBuildSource, contracts.MsgBuildSource, contracts.RuleBuildSource)
	}
	if req.BuildMode == contracts.BuildModeCI && req.Ref == "" {
		return fieldError(contracts.PointerRef, contracts.MsgBuildSource, contracts.RuleBuildSource)
	}
	if req.DockerfilePath == "" {
		return fieldError(contracts.PointerDockerfile, contracts.MsgBuildSource, contracts.RuleBuildSource)
	}
	if req.ContextDir == "" {
		return fieldError(contracts.PointerContextDir, contracts.MsgBuildSource, contracts.RuleBuildSource)
	}
	return nil
}

func rejectForgedProvenance(req contracts.DeployRequest) error {
	asserted := []struct {
		pointer string
		set     bool
	}{
		{contracts.PointerRepoOwner, req.RepositoryOwner != ""},
		{contracts.PointerRepoName, req.RepositoryName != ""},
		{contracts.PointerRepoURL, req.RepositoryURL != ""},
		{contracts.PointerCommitMessage, req.CommitMessage != ""},
		{contracts.PointerCommitAuthor, req.CommitAuthor != ""},
		{contracts.PointerBuildDuration, req.BuildDurationMs != 0},
	}
	for _, field := range asserted {
		if field.set {
			return fieldError(field.pointer, contracts.MsgBuildProvenance, contracts.RuleBuildProvenance)
		}
	}
	return nil
}

func validateBuildNames(req contracts.DeployRequest) error {
	if !validBuildName(req.BuildTarget) {
		return fieldError(contracts.PointerBuildTarget, contracts.MsgBuildName, contracts.RuleBuildName)
	}
	if !validBuildName(req.ComposeService) {
		return fieldError(contracts.PointerComposeSvc, contracts.MsgBuildName, contracts.RuleBuildName)
	}
	if req.ComposeFile != "" && !validRelativePath(req.ComposeFile) {
		return fieldError(contracts.PointerComposeFile, contracts.MsgBuildName, contracts.RuleBuildName)
	}
	return nil
}

func validBuildName(name string) bool {
	if name == "" {
		return true
	}
	if len(name) > contracts.MaxBuildNameLen || strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return false
	}
	return buildNamePattern.MatchString(name)
}

func ValidBuiltDigest(digest string) bool {
	return buildDigestOutput.MatchString(digest)
}

func ValidImagePrefix(prefix string) bool {
	if prefix == "" || len(prefix) > contracts.SettingMaxPrefixLength || strings.HasPrefix(prefix, contracts.PathSeparator) || strings.HasSuffix(prefix, contracts.PathSeparator) || strings.Contains(prefix, contracts.ParentPathSegment) {
		return false
	}
	return strings.IndexFunc(prefix, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '.' || r == '_' || r == '-' || r == '/' || r == ':')
	}) < 0
}

func ValidImageRepository(repository string) bool {
	if repository == "" || strings.Contains(repository, "@") || strings.Contains(repository, contracts.ParentPathSegment) {
		return false
	}
	if strings.IndexFunc(repository, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) >= 0 {
		return false
	}
	last := repository[strings.LastIndex(repository, contracts.PathSeparator)+1:]
	return last != "" && !strings.Contains(last, ":")
}

func RepositoryWithin(repository, prefix string) bool {
	root := strings.TrimSuffix(prefix, contracts.PathSeparator)
	return root != "" && strings.HasPrefix(repository, root+contracts.PathSeparator)
}

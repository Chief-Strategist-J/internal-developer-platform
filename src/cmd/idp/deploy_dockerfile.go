/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IDP CLI DEPLOY DOCKERFILE SELECTION

 1. Role:
    - Validates --build-mode and picks the Dockerfile to build: the explicit --dockerfile, the root Dockerfile, or the only Dockerfile found in the directory.
 2. Invariants:
    - A root Dockerfile keeps today's behaviour; several candidates without --dockerfile fail with the list. Zero inline comments below this header.
*/
package main

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"internal-developer-platform/src/shared/dockerfiles"
)

const (
	buildModeLocal       = "local"
	buildModeCI          = "ci"
	dockerfileBaseName   = dockerfiles.BaseName
	dockerfileFlagName   = "-f"
	summaryBuiltFrom     = "  Built from:   %s  branch %s  commit %.8s %q\n                Dockerfile: %s  context: %s  mode: %s  build time: %dms\n"
	summaryImage         = "  Image:        %s %s\n"
	summaryDeployedTo    = "  Deployed to:  environment %s  namespace %s  url %s\n"
	summaryTriggeredBy   = "  Triggered by: %s\n"
	infoRootDockerfile   = "[INFO] Using root %s; other Dockerfiles found: %s (use --dockerfile to pick one)\n"
	errBuildModeUnknown  = "unknown --build-mode %q (use local or ci)"
	errBuildModePremium  = "--build-mode ci is a premium feature and is not available yet; use --build-mode local"
	errDockerfileMulti   = "found %d Dockerfiles in %s, pass --dockerfile <path> to choose one:\n  %s"
	errDockerfileMissed  = "dockerfile %s does not exist in %s"
	errDockerfileInvalid = "dockerfile path %q must be a relative path inside the directory"
)

const (
	maxDockerfileScanDepth = 20
	maxDockerfileScanFound = 200
	maxDockerfilePathLen   = 512
)

func validateBuildMode(mode string) error {
	switch mode {
	case buildModeLocal:
		return nil
	case buildModeCI:
		return fmt.Errorf(errBuildModePremium)
	}
	return fmt.Errorf(errBuildModeUnknown, mode)
}

func findDockerfiles(root string) ([]string, error) {
	var found []string
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, relErr := filepath.Rel(root, path)
		if relErr != nil {
			return relErr
		}
		if entry.IsDir() && path != root && (dockerfiles.IgnoredDir(entry.Name()) || strings.Count(filepath.ToSlash(rel), "/") >= maxDockerfileScanDepth) {
			return filepath.SkipDir
		}
		if !entry.IsDir() && dockerfiles.IsDockerfileName(entry.Name()) {
			found = append(found, filepath.ToSlash(rel))
		}
		if len(found) >= maxDockerfileScanFound {
			return filepath.SkipAll
		}
		return nil
	})
	return found, err
}

func resolveDockerfile(dir, explicit string) (string, error) {
	if explicit != "" {
		if !dockerfiles.ValidRelativePath(filepath.ToSlash(filepath.Clean(explicit)), maxDockerfilePathLen) {
			return "", fmt.Errorf(errDockerfileInvalid, explicit)
		}
		if _, err := os.Stat(filepath.Join(dir, explicit)); err != nil {
			return "", fmt.Errorf(errDockerfileMissed, explicit, dir)
		}
		return filepath.ToSlash(filepath.Clean(explicit)), nil
	}
	if _, err := os.Stat(filepath.Join(dir, dockerfileBaseName)); err == nil {
		noteOtherDockerfiles(dir)
		return dockerfileBaseName, nil
	}
	found, err := findDockerfiles(dir)
	if err != nil || len(found) == 0 {
		return "", err
	}
	if len(found) > 1 {
		return "", fmt.Errorf(errDockerfileMulti, len(found), dir, strings.Join(found, "\n  "))
	}
	return found[0], nil
}

func noteOtherDockerfiles(dir string) {
	found, err := findDockerfiles(dir)
	others := make([]string, 0, len(found))
	for _, f := range found {
		if f != dockerfileBaseName {
			others = append(others, f)
		}
	}
	if err == nil && len(others) > 0 {
		fmt.Printf(infoRootDockerfile, dockerfileBaseName, strings.Join(others, ", "))
	}
}

func repoRootRelative(prefix, dockerfile string) string {
	if dockerfile == "" {
		return ""
	}
	return path.Join(prefix, dockerfile)
}

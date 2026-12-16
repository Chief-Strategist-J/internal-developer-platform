/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SHARED DOCKERFILE NAME, IGNORE LIST AND RELATIVE PATH RULES

 1. Role:
    - Single pure source for Dockerfile file name matching, the directories skipped while scanning a source tree, and the strict repository-relative path check used by the source-control feature and the idp CLI.
 2. Invariants:
    - Pure functions only, no IO, no feature imports. A relative path is non-empty, bounded, never absolute, never contains a backslash, control character, empty segment or parent segment.
*/
package dockerfiles

import (
	"slices"
	"strings"
	"unicode"
)

const (
	BaseName      = "Dockerfile"
	Prefix        = BaseName + "."
	Suffix        = "." + BaseName
	PathSeparator = "/"
	ParentSegment = ".."
)

var ignoredDirs = []string{".git", "node_modules", "vendor", "dist", "build", "target", ".venv", "__pycache__", ".next", ".gradle", ".terraform"}

func IsDockerfileName(base string) bool {
	return base == BaseName || strings.HasPrefix(base, Prefix) || strings.HasSuffix(base, Suffix)
}

func IgnoredDir(name string) bool {
	return slices.Contains(ignoredDirs, name)
}

func PathHasIgnoredDir(p string) bool {
	segments := strings.Split(p, PathSeparator)
	return slices.ContainsFunc(segments[:len(segments)-1], IgnoredDir)
}

func ValidRelativePath(p string, maxLen int) bool {
	if p == "" || len(p) > maxLen || strings.HasPrefix(p, PathSeparator) || strings.ContainsAny(p, "\\") {
		return false
	}
	if strings.IndexFunc(p, unicode.IsControl) >= 0 {
		return false
	}
	for _, seg := range strings.Split(p, PathSeparator) {
		if seg == ParentSegment || seg == "" {
			return false
		}
	}
	return true
}

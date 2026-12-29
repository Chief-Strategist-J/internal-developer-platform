/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IMAGE BUILD CLIENT TYPES (SV-40, SV-58, I-147)

 1. Role:
    - Typed limits, specs and errors for safe tar extraction and argv-only docker build, inspect and cluster import.
 2. Invariants:
    - Every limit is injected from config; no default literals here. Zero inline comments below this header.
*/
package imagebuild

import (
	"errors"
	"time"
)

type ExtractLimits struct {
	MaxTotalBytes int64
	MaxFiles      int
	MaxDepth      int
	MaxPathLen    int
	StripLeading  int
	DirMode       uint32
	MaxSkipNames  int
}

type ExtractResult struct {
	Dir          string
	SkippedLinks int
	SkippedNames []string
}

type BuildLimits struct {
	Timeout     time.Duration
	MaxLogBytes int
}

type BuildSpec struct {
	WorkDir    string
	ContextDir string
	Dockerfile string
	Target     string
	Tag        string
}

type BuildResult struct {
	Digest  string
	LogTail string
}

var (
	ErrUnsafeEntry  = errors.New("archive entry is not allowed")
	ErrLimitReached = errors.New("archive limit reached")
	ErrBadSpec      = errors.New("build spec is invalid")
	ErrBadDigest    = errors.New("image digest is invalid")
)

const (
	dockerBinary   = "docker"
	argBuild       = "build"
	argTag         = "-t"
	argFile        = "-f"
	argTarget      = "--target"
	argNoPull      = "--pull=false"
	argInspect     = "image"
	argInspectSub  = "inspect"
	argFormat      = "--format"
	formatID       = "{{.Id}}"
	argArchiveFlag = "-"
	argList        = "ls"
	argImageTag    = "tag"
	argForce       = "--force"

	defaultRegistry   = "docker.io"
	officialNamespace = "library"
	localRegistryHost = "localhost"
	digestPrefix      = "sha256:"
	digestHexLen      = 64
	pathSeparator     = "/"
	parentSegment     = ".."
	optionPrefix      = "-"
	redactedMarker    = "[redacted]"
	ctrBinary         = "ctr"
	ctrNamespaceArg   = "--namespace=k8s.io"
)

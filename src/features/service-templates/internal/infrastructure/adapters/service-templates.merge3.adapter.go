/*
ALGORITHM & ARCHITECTURE BLUEPRINT: NATIVE GIT MERGE-FILE 3-WAY MERGE ADAPTER (ADR-005, T-6, V-51)

 1. Role:
    - Implements ports.MergeEnginePort using native `git merge-file -p` inside an isolated
      temporary directory per merge invocation, cleaned up unconditionally.
 2. Invariants:
    - Exit code 0: clean 3-way merge preserving service-owner customizations.
    - Exit codes 1..127: conflict markers emitted verbatim (`HasConflicts: true`), never force-overwritten.
    - Exit code > 127 or exec failure: mapped to PortErrorUnavailable/PortErrorInternal.
    - Zero comments below package declaration; <= 30 lines and <= 5 params per function.
*/
package adapters

import (
	"bytes"
	"context"
	stderrors "errors"
	"os"
	"os/exec"
	"path/filepath"
	"sort"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/service-templates/internal/contracts"
	"internal-developer-platform/src/features/service-templates/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/kernel"
)

type GitMerge3Adapter struct{}

var _ ports.MergeEnginePort = (*GitMerge3Adapter)(nil)

func NewGitMerge3Adapter() *GitMerge3Adapter {
	return &GitMerge3Adapter{}
}

func (a *GitMerge3Adapter) ThreeWayMerge(ctx context.Context, in ports.Merge3Input) (ports.Merge3Result, error) {
	return instrument.ClientSpanResult(ctx, "merge3.service_templates.three_way_merge", func(c context.Context) (ports.Merge3Result, error) {
		tmpDir, err := os.MkdirTemp("", "st-merge3-*")
		if err != nil {
			return ports.Merge3Result{}, instrument.NewError("PortErrorInternal", "create temp merge dir failed", err)
		}
		defer os.RemoveAll(tmpDir)
		return executeGitMergeFiles(c, tmpDir, in)
	}, attribute.Int("merge.file_count", len(in.Theirs)))
}

func executeGitMergeFiles(ctx context.Context, tmpDir string, in ports.Merge3Input) (ports.Merge3Result, error) {
	ancMap := indexFilesByPath(in.Ancestor)
	ourMap := indexFilesByPath(in.Ours)
	theirMap := indexFilesByPath(in.Theirs)
	paths := collectSortedPaths(ancMap, ourMap, theirMap)
	merged := make([]contracts.RenderedFile, 0, len(paths))
	conflicts := make([]string, 0)
	for _, p := range paths {
		content, conflicted, err := mergeFileViaGit(ctx, tmpDir, [3]string{ancMap[p], ourMap[p], theirMap[p]})
		if err != nil {
			return ports.Merge3Result{}, err
		}
		if content != "" || conflicted {
			merged = append(merged, contracts.RenderedFile{Path: p, Content: content})
		}
		if conflicted {
			conflicts = append(conflicts, p)
		}
	}
	return ports.Merge3Result{MergedFiles: merged, HasConflicts: len(conflicts) > 0, ConflictFiles: conflicts}, nil
}

func mergeFileViaGit(ctx context.Context, tmpDir string, trio [3]string) (string, bool, error) {
	ancPath, ourPath, theirPath := filepath.Join(tmpDir, "base"), filepath.Join(tmpDir, "ours"), filepath.Join(tmpDir, "theirs")
	if err := writeMergeInputs(ancPath, ourPath, theirPath, trio); err != nil {
		return "", false, err
	}
	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, "git", "merge-file", "-p", "-L", "HEAD", "-L", "base", "-L", "template", ourPath, ancPath, theirPath)
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	if err == nil {
		return stdout.String(), false, nil
	}
	return classifyGitMergeErr(ctx, err, stdout.String(), stderr.String())
}

func writeMergeInputs(ancPath string, ourPath string, theirPath string, trio [3]string) error {
	if err := os.WriteFile(ancPath, []byte(trio[0]), 0o600); err != nil {
		return instrument.NewError("PortErrorInternal", "write base merge file failed", err)
	}
	if err := os.WriteFile(ourPath, []byte(trio[1]), 0o600); err != nil {
		return instrument.NewError("PortErrorInternal", "write ours merge file failed", err)
	}
	if err := os.WriteFile(theirPath, []byte(trio[2]), 0o600); err != nil {
		return instrument.NewError("PortErrorInternal", "write theirs merge file failed", err)
	}
	return nil
}

func classifyGitMergeErr(ctx context.Context, err error, out string, errMsg string) (string, bool, error) {
	var exitErr *exec.ExitError
	if stderrors.As(err, &exitErr) && exitErr.ExitCode() >= 1 && exitErr.ExitCode() <= 127 {
		instrument.Log(ctx, observability.LogLevelWarn, "git merge-file reported conflicts", observability.Int("conflicts", exitErr.ExitCode()))
		return out, true, nil
	}
	instrument.Log(ctx, observability.LogLevelError, "git merge-file execution failed", observability.String("stderr", errMsg))
	return "", false, instrument.FromExternal(&kernel.PortError{Kind: kernel.PortErrorUnavailable, Message: "git merge-file failed: " + errMsg, Cause: err})
}

func indexFilesByPath(files []contracts.RenderedFile) map[string]string {
	out := make(map[string]string, len(files))
	for _, f := range files {
		out[f.Path] = f.Content
	}
	return out
}

func collectSortedPaths(a map[string]string, b map[string]string, c map[string]string) []string {
	seen := make(map[string]bool, len(a)+len(b)+len(c))
	for k := range a {
		seen[k] = true
	}
	for k := range b {
		seen[k] = true
	}
	for k := range c {
		seen[k] = true
	}
	paths := make([]string, 0, len(seen))
	for k := range seen {
		paths = append(paths, k)
	}
	sort.Strings(paths)
	return paths
}

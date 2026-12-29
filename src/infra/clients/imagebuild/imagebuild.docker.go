/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DOCKER BUILD, INSPECT AND CLUSTER IMPORT (SV-40, TS-31, OB-80)

 1. Role:
    - Builds an extracted source tree with the docker CLI using an argument list only, reads the image id and imports it into the local cluster node.
 2. Invariants:
    - No shell, no build args, no secrets and no environment from the request; every path is re-resolved inside the extracted root.
    - Process runs with a hard timeout and bounded redacted output. Zero inline comments below this header.
*/
package imagebuild

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	tagPattern        = regexp.MustCompile(`^[a-z0-9][a-z0-9._/-]{0,127}:[A-Za-z0-9_][A-Za-z0-9._-]{0,127}$`)
	targetPattern     = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]{0,63}$`)
	digestPattern     = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
	nodeDigestPattern = regexp.MustCompile(`sha256:[0-9a-f]{64}`)
	secretPattern     = regexp.MustCompile(`(?i)(token|password|secret|authorization)[=: ]+\S+`)
)

type boundedBuffer struct {
	buf bytes.Buffer
	max int
}

func (b *boundedBuffer) Write(p []byte) (int, error) {
	b.buf.Write(p)
	if over := b.buf.Len() - b.max; over > 0 {
		b.buf.Next(over)
	}
	return len(p), nil
}

func resolveInside(workDir, rel string) (string, error) {
	if strings.HasPrefix(rel, optionPrefix) || strings.HasPrefix(rel, pathSeparator) || strings.Contains(rel, parentSegment) {
		return "", ErrBadSpec
	}
	joined := filepath.Join(workDir, rel)
	real, err := filepath.EvalSymlinks(joined)
	if err != nil {
		return "", err
	}
	base, err := filepath.EvalSymlinks(workDir)
	if err != nil {
		return "", err
	}
	if real != base && !strings.HasPrefix(real, base+string(os.PathSeparator)) {
		return "", ErrBadSpec
	}
	return real, nil
}

func BuildArgs(spec BuildSpec) ([]string, error) {
	if !tagPattern.MatchString(spec.Tag) || (spec.Target != "" && !targetPattern.MatchString(spec.Target)) {
		return nil, ErrBadSpec
	}
	ctxDir, err := resolveInside(spec.WorkDir, spec.ContextDir)
	if err != nil {
		return nil, err
	}
	dockerfile, err := resolveInside(spec.WorkDir, spec.Dockerfile)
	if err != nil {
		return nil, err
	}
	args := []string{argBuild, argNoPull, argTag, spec.Tag, argFile, dockerfile}
	if spec.Target != "" {
		args = append(args, argTarget, spec.Target)
	}
	return append(args, ctxDir), nil
}

func Build(ctx context.Context, spec BuildSpec, limits BuildLimits) (BuildResult, error) {
	args, err := BuildArgs(spec)
	if err != nil {
		return BuildResult{}, err
	}
	bctx, cancel := context.WithTimeout(ctx, limits.Timeout)
	defer cancel()
	out := &boundedBuffer{max: limits.MaxLogBytes}
	cmd := exec.CommandContext(bctx, dockerBinary, args...)
	cmd.Env = []string{}
	cmd.Stdout, cmd.Stderr = out, out
	runErr := cmd.Run()
	tail := redact(out.buf.String())
	if runErr != nil {
		return BuildResult{LogTail: tail}, runErr
	}
	digest, err := ImageID(ctx, spec.Tag)
	return BuildResult{Digest: digest, LogTail: tail}, err
}

func redact(s string) string {
	return secretPattern.ReplaceAllString(s, redactedMarker)
}

func ParseDigest(raw string) (string, error) {
	d := strings.TrimSpace(raw)
	if !digestPattern.MatchString(d) {
		return "", ErrBadDigest
	}
	return d, nil
}

func ImageID(ctx context.Context, tag string) (string, error) {
	if !tagPattern.MatchString(tag) {
		return "", ErrBadSpec
	}
	out, err := exec.CommandContext(ctx, dockerBinary, argInspect, argInspectSub, tag, argFormat, formatID).Output()
	if err != nil {
		return "", err
	}
	return ParseDigest(string(out))
}

func ImportArgs(container string) []string {
	return []string{"exec", "-i", container, ctrBinary, ctrNamespaceArg, "images", "import", argArchiveFlag}
}

// Import loads the image into the cluster node and returns the repository and the node's own manifest
// digest, tagged in the node as repository@digest so that a pod can reference the image immutably.
func Import(ctx context.Context, tag, container string) (string, string, error) {
	if !tagPattern.MatchString(tag) {
		return "", "", ErrBadSpec
	}
	if err := load(ctx, tag, container); err != nil {
		return "", "", err
	}
	ref := nodeRef(tag)
	out, err := exec.CommandContext(ctx, dockerBinary, nodeImageArgs(container, argList, "name=="+ref)...).Output()
	if err != nil {
		return "", "", err
	}
	digest, err := ParseDigest(nodeDigestPattern.FindString(string(out)))
	if err != nil {
		return "", "", err
	}
	named := ref[:strings.LastIndex(ref, ":")] + "@" + digest
	if err := exec.CommandContext(ctx, dockerBinary, nodeImageArgs(container, argImageTag, argForce, ref, named)...).Run(); err != nil {
		return "", "", err
	}
	return tag[:strings.LastIndex(tag, ":")], digest, nil
}

// nodeRef is the name containerd gives a saved image: a name without a registry host is on docker.io.
func nodeRef(tag string) string {
	host, _, found := strings.Cut(tag, "/")
	if found && (strings.ContainsAny(host, ".:") || host == localRegistryHost) {
		return tag
	}
	if !found {
		return defaultRegistry + "/" + officialNamespace + "/" + tag
	}
	return defaultRegistry + "/" + tag
}

func nodeImageArgs(container string, args ...string) []string {
	return append([]string{"exec", container, ctrBinary, ctrNamespaceArg, "images"}, args...)
}

func load(ctx context.Context, tag, container string) error {
	save := exec.CommandContext(ctx, dockerBinary, "save", tag)
	load := exec.CommandContext(ctx, dockerBinary, ImportArgs(container)...)
	pipe, err := save.StdoutPipe()
	if err != nil {
		return err
	}
	load.Stdin = pipe
	if err := save.Start(); err != nil {
		return err
	}
	if err := load.Run(); err != nil {
		_ = save.Process.Kill()
		_ = save.Wait()
		return err
	}
	return save.Wait()
}

func Remove(ctx context.Context, tag string) error {
	if !tagPattern.MatchString(tag) {
		return ErrBadSpec
	}
	return exec.CommandContext(ctx, dockerBinary, "rmi", "-f", tag).Run()
}

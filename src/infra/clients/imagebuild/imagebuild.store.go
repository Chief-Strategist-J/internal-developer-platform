package imagebuild

import (
	"context"
	"encoding/json"
	"os/exec"
	"strings"
)

const (
	argRemove      = "rm"
	argRemoveImage = "rmi"
	formatRepoTags = "{{json .RepoTags}}"
	digestMark     = "@"
	nodeDigestCol  = 2
)

func nodeImages(ctx context.Context, container string) ([][]string, error) {
	out, err := exec.CommandContext(ctx, dockerBinary, nodeImageArgs(container, argList)...).Output()
	if err != nil {
		return nil, err
	}
	var rows [][]string
	for _, line := range strings.Split(string(out), "\n") {
		if fields := strings.Fields(line); len(fields) > nodeDigestCol {
			rows = append(rows, fields)
		}
	}
	return rows, nil
}

// NodeRefs is every image name the cluster node holds.
func NodeRefs(ctx context.Context, container string) (map[string]bool, error) {
	rows, err := nodeImages(ctx, container)
	if err != nil {
		return nil, err
	}
	refs := make(map[string]bool, len(rows))
	for _, row := range rows {
		refs[row[0]] = true
	}
	return refs, nil
}

// PinnedRef is the node's name for repository@digest, as Import tags it.
func PinnedRef(repository, digest string) string {
	return nodeRef(repository + digestMark + digest)
}

// RemoveImage drops every node name of repository pointing at digest, then the host tags of the same image.
func RemoveImage(ctx context.Context, container, repository, digest, tag string) error {
	ref := repository + ":" + tag
	if !tagPattern.MatchString(ref) || !digestPattern.MatchString(digest) {
		return ErrBadSpec
	}
	rows, err := nodeImages(ctx, container)
	if err != nil {
		return err
	}
	name := nodeRef(repository)
	var doomed []string
	for _, row := range rows {
		if row[nodeDigestCol] == digest && (strings.HasPrefix(row[0], name+":") || strings.HasPrefix(row[0], name+digestMark)) {
			doomed = append(doomed, row[0])
		}
	}
	if len(doomed) > 0 {
		if err := exec.CommandContext(ctx, dockerBinary, nodeImageArgs(container, append([]string{argRemove}, doomed...)...)...).Run(); err != nil {
			return err
		}
	}
	removeHostTags(ctx, repository, ref)
	return nil
}

// removeHostTags is best effort: the host copy is often already gone after the import.
func removeHostTags(ctx context.Context, repository, ref string) {
	out, err := exec.CommandContext(ctx, dockerBinary, argInspect, argInspectSub, ref, argFormat, formatRepoTags).Output()
	if err != nil {
		return
	}
	var tags []string
	if json.Unmarshal(out, &tags) != nil {
		return
	}
	for _, t := range tags {
		if strings.HasPrefix(t, repository+":") && tagPattern.MatchString(t) {
			_ = exec.CommandContext(ctx, dockerBinary, argRemoveImage, t).Run()
		}
	}
}

/*
ALGORITHM & ARCHITECTURE BLUEPRINT: GITHUB REPOSITORY TREE LISTING ADAPTER (I-06, SCI-DOCKERFILES)

 1. Role:
    - One shared repository file lister: a single recursive tree call, falling back to a bounded breadth-first walk of non-recursive tree calls when GitHub reports the recursive tree truncated.
 2. Invariants:
    - The first call failing keeps the provider error mapping; later failures or any bound return what was found with Partial=true and bounded skipped-path warnings. Ignored directory names, depth, request, entry and time bounds are declared contract parameters. Zero inline comments below this header.
*/
package adapters

import (
	"context"
	"strings"

	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
	"internal-developer-platform/src/infra/clients/github"
	"internal-developer-platform/src/shared/dockerfiles"
)

type treeNode struct {
	sha    string
	prefix string
	depth  int
}

type treeWalk struct {
	gh       *github.Client
	opts     github.RequestOptions
	repo     github.RepoRef
	paths    []string
	requests int
	skipped  []string
	partial  bool
}

func (g *GitHubAdapter) ListTreePaths(ctx context.Context, t contracts.ProviderTarget, repo contracts.Repository, ref string) (contracts.TreeListing, error) {
	opts, err := g.opts(ctx, t)
	if err != nil {
		return contracts.TreeListing{}, err
	}
	wctx, cancel := context.WithTimeout(ctx, contracts.Seconds(contracts.TreeWalkTimeoutSeconds))
	defer cancel()
	var tree github.TreeResponse
	err = ghSpan(wctx, "list_tree", func(ctx context.Context) (e error) {
		tree, e = g.gh.ListTree(ctx, opts, ghRepoRef(repo), ref)
		return e
	})
	if err != nil {
		return contracts.TreeListing{}, mapGitHubError(err)
	}
	if !tree.Truncated {
		return contracts.TreeListing{Paths: filterTreeBlobs(tree.Tree)}, nil
	}
	walk := &treeWalk{gh: g.gh, opts: opts, repo: ghRepoRef(repo)}
	return walk.run(wctx, tree.SHA), nil
}

func filterTreeBlobs(entries []github.TreeEntry) []string {
	paths := make([]string, 0, len(entries))
	for _, e := range entries {
		if e.Type == contracts.TreeEntryTypeBlob && !dockerfiles.PathHasIgnoredDir(e.Path) {
			paths = append(paths, e.Path)
		}
	}
	return paths
}

func (w *treeWalk) run(ctx context.Context, rootSHA string) contracts.TreeListing {
	queue := []treeNode{{sha: rootSHA}}
	reason := ""
	for len(queue) > 0 && reason == "" {
		if reason = w.limitReached(ctx); reason != "" {
			break
		}
		node := queue[0]
		children, err := w.visit(ctx, node)
		if err != nil {
			reason = contracts.TreeStopUpstream
			break
		}
		queue = append(queue[1:], children...)
	}
	w.noteSkipped(queue, reason)
	return contracts.TreeListing{Paths: w.paths, DiscoveryMeta: contracts.DiscoveryMeta{Partial: w.partial, Warnings: w.warnings(reason)}}
}

func (w *treeWalk) limitReached(ctx context.Context) string {
	switch {
	case ctx.Err() != nil:
		return contracts.TreeStopDeadline
	case w.requests >= contracts.TreeMaxRequests:
		return contracts.TreeStopRequests
	case len(w.paths) >= contracts.TreeMaxEntries:
		return contracts.TreeStopEntries
	}
	return ""
}

func (w *treeWalk) visit(ctx context.Context, node treeNode) ([]treeNode, error) {
	w.requests++
	var level github.TreeResponse
	var err error
	err = ghSpan(ctx, "list_tree_shallow", func(ctx context.Context) (e error) {
		level, e = w.gh.ListTreeShallow(ctx, w.opts, w.repo, node.sha)
		return e
	})
	if err != nil {
		return nil, err
	}
	if level.Truncated {
		w.skipped = append(w.skipped, contracts.WarnTreeDirTruncated+node.prefix)
		w.partial = true
	}
	var children []treeNode
	for _, e := range level.Tree {
		full := joinTreePath(node.prefix, e.Path)
		switch {
		case e.Type == contracts.TreeEntryTypeBlob:
			w.paths = append(w.paths, full)
		case e.Type == contracts.TreeEntryTypeTree && !dockerfiles.IgnoredDir(e.Path):
			children = w.enqueue(children, treeNode{sha: e.SHA, prefix: full, depth: node.depth + 1})
		}
	}
	return children, nil
}

func (w *treeWalk) enqueue(children []treeNode, child treeNode) []treeNode {
	if child.depth > contracts.TreeMaxDepth {
		w.skipped = append(w.skipped, contracts.WarnTreeSkipped+topSegment(child.prefix))
		w.partial = true
		return children
	}
	return append(children, child)
}

func (w *treeWalk) noteSkipped(queue []treeNode, reason string) {
	if reason != "" {
		w.partial = true
	}
	for _, n := range queue {
		w.skipped = append(w.skipped, contracts.WarnTreeSkipped+topSegment(n.prefix))
	}
}

func (w *treeWalk) warnings(reason string) []string {
	out := []string{}
	if reason != "" {
		out = append(out, contracts.WarnTreeStopped+reason)
	}
	seen := map[string]bool{}
	for _, s := range w.skipped {
		if !seen[s] && len(out) < contracts.TreeMaxWarnings {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

func joinTreePath(prefix, name string) string {
	if prefix == "" {
		return name
	}
	return prefix + contracts.PathSeparatorSlash + name
}

func topSegment(p string) string {
	return strings.SplitN(p, contracts.PathSeparatorSlash, 2)[0]
}

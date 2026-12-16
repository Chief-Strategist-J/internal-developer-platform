/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL COMPOSE PARSER RULES (V.3 role 05, SCI-SERVICES)

 1. Role:
    - Pure, bounded Docker Compose summary: compose file name detection, services, build paths resolved to repository-root relative paths, ports, dependencies, profiles, environment variable names and healthcheck presence.
 2. Invariants:
    - Environment values, commands, volume paths and the file body are never returned; invalid YAML yields a fixed per-file parse error without file content. extends and include are reported as warnings, never followed. Zero IO, zero inline comments below this header.
*/
package rules

import (
	"path"
	"sort"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
)

type composeBuildSpec struct {
	Context    string `yaml:"context"`
	Dockerfile string `yaml:"dockerfile"`
	Target     string `yaml:"target"`
}

func (b *composeBuildSpec) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		b.Context = n.Value
		return nil
	}
	type plain composeBuildSpec
	return n.Decode((*plain)(b))
}

type composePortSpec struct {
	Target    int
	Published int
}

func (p *composePortSpec) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		p.Target, p.Published = parsePortString(n.Value)
		return nil
	}
	var long struct {
		Target    int    `yaml:"target"`
		Published string `yaml:"published"`
	}
	if err := n.Decode(&long); err != nil {
		return err
	}
	p.Target = long.Target
	p.Published = atoiOrZero(long.Published)
	return nil
}

func atoiOrZero(s string) int {
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0
	}
	return n
}

func parsePortString(raw string) (int, int) {
	spec := strings.SplitN(raw, protoSeparator, 2)[0]
	parts := strings.Split(spec, ":")
	target := atoiOrZero(parts[len(parts)-1])
	published := 0
	if len(parts) >= 2 {
		published = atoiOrZero(parts[len(parts)-2])
	}
	return target, published
}

type composeNames []string

func (c *composeNames) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.MappingNode {
		for i := 0; i+1 < len(n.Content); i += 2 {
			*c = append(*c, n.Content[i].Value)
		}
		return nil
	}
	var list []string
	if err := n.Decode(&list); err != nil {
		return err
	}
	for _, item := range list {
		*c = append(*c, strings.SplitN(item, "=", 2)[0])
	}
	return nil
}

type composeServiceSpec struct {
	Image       string            `yaml:"image"`
	Build       composeBuildSpec  `yaml:"build"`
	Ports       []composePortSpec `yaml:"ports"`
	DependsOn   composeNames      `yaml:"depends_on"`
	Profiles    []string          `yaml:"profiles"`
	Environment composeNames      `yaml:"environment"`
	Healthcheck yaml.Node         `yaml:"healthcheck"`
	Extends     yaml.Node         `yaml:"extends"`
}

type composeDoc struct {
	Include  yaml.Node            `yaml:"include"`
	Services map[string]yaml.Node `yaml:"services"`
}

func ComposeFileKind(base string) (bool, bool) {
	ext := path.Ext(base)
	if ext != contracts.ComposeExtYML && ext != contracts.ComposeExtYAML {
		return false, false
	}
	stem := strings.TrimSuffix(base, ext)
	for _, root := range []string{contracts.ComposeStemPlain, contracts.ComposeStemDocker} {
		if stem == root {
			return true, false
		}
		if strings.HasPrefix(stem, root+".") && len(stem) > len(root)+1 {
			return true, true
		}
	}
	return false, false
}

func FilterComposeFiles(paths []string, limit int) ([]string, int) {
	var found []string
	for _, p := range paths {
		if ok, override := ComposeFileKind(path.Base(p)); ok || override {
			found = append(found, p)
		}
	}
	sort.Slice(found, func(i, j int) bool { return composeLess(found[i], found[j]) })
	dropped := max(0, len(found)-limit)
	return found[:len(found)-dropped], dropped
}

func composeLess(a, b string) bool {
	_, ao := ComposeFileKind(path.Base(a))
	_, bo := ComposeFileKind(path.Base(b))
	if ao != bo {
		return !ao
	}
	return a < b
}

func ParseComposeFile(filePath string, raw []byte, truncated bool) contracts.ComposeFile {
	_, override := ComposeFileKind(path.Base(filePath))
	file := contracts.ComposeFile{Path: filePath, IsOverride: override, Services: []contracts.ComposeService{}, Warnings: []string{}}
	if truncated {
		file.Warnings = append(file.Warnings, contracts.WarnFileTruncated)
	}
	doc, ok := decodeComposeDoc(raw)
	if !ok {
		file.ParseError = contracts.ComposeParseErrorMsg
		return file
	}
	if doc.Include.Kind != 0 {
		file.Warnings = append(file.Warnings, contracts.WarnIncludeNotResolved)
	}
	file.Services, file.Warnings = composeServices(path.Dir(filePath), doc.Services, file.Warnings)
	return file
}

func decodeComposeDoc(raw []byte) (composeDoc, bool) {
	var root yaml.Node
	var doc composeDoc
	if err := yaml.Unmarshal(raw, &root); err != nil || !composeNodeWithinBounds(&root) {
		return doc, false
	}
	if root.Kind == 0 {
		return doc, true
	}
	return doc, root.Decode(&doc) == nil
}

type nodeBudget struct {
	nodes   int
	aliases int
}

func composeNodeWithinBounds(root *yaml.Node) bool {
	budget := &nodeBudget{}
	return walkComposeNode(root, 0, budget)
}

func walkComposeNode(n *yaml.Node, depth int, budget *nodeBudget) bool {
	budget.nodes++
	if depth > contracts.ComposeMaxDepth || budget.nodes > contracts.ComposeMaxNodes {
		return false
	}
	if n.Kind == yaml.AliasNode {
		budget.aliases++
		return budget.aliases <= contracts.ComposeMaxAliases
	}
	if strings.HasPrefix(n.Tag, contracts.CustomTagPrefix) && !strings.HasPrefix(n.Tag, contracts.StandardTagPrefix) {
		return false
	}
	for _, child := range n.Content {
		if !walkComposeNode(child, depth+1, budget) {
			return false
		}
	}
	return true
}

func composeServices(dir string, nodes map[string]yaml.Node, warnings []string) ([]contracts.ComposeService, []string) {
	names := make([]string, 0, len(nodes))
	for name := range nodes {
		names = append(names, name)
	}
	sort.Strings(names)
	if len(names) > contracts.MaxComposeServices {
		names, warnings = names[:contracts.MaxComposeServices], append(warnings, contracts.WarnTooManyServices)
	}
	out := make([]contracts.ComposeService, 0, len(names))
	unparsed := 0
	for _, name := range names {
		node := nodes[name]
		var spec composeServiceSpec
		if node.Decode(&spec) == nil {
			out = append(out, toComposeService(dir, name, spec))
			continue
		}
		if unparsed++; unparsed <= contracts.ComposeMaxServiceWarnings {
			warnings = append(warnings, contracts.WarnServiceUnparsed+truncateText(name, contracts.DockerfileFieldMaxLen))
		}
	}
	return out, warnings
}

func toComposeService(dir, name string, spec composeServiceSpec) contracts.ComposeService {
	svc := contracts.ComposeService{
		Name: truncateText(name, contracts.DockerfileFieldMaxLen), Image: truncateText(spec.Image, contracts.DockerfileFieldMaxLen),
		Target: truncateText(spec.Build.Target, contracts.DockerfileFieldMaxLen), Ports: composePorts(spec.Ports),
		DependsOn: sortedUnique(spec.DependsOn), Profiles: sortedUnique(spec.Profiles), EnvNames: sortedUnique(spec.Environment),
		HasHealthcheck: spec.Healthcheck.Kind != 0, Warnings: []string{},
	}
	if spec.Extends.Kind != 0 {
		svc.Warnings = append(svc.Warnings, contracts.WarnExtendsNotResolved)
	}
	resolveBuild(&svc, dir, spec.Build)
	return svc
}

func composePorts(specs []composePortSpec) []contracts.ComposePort {
	out := make([]contracts.ComposePort, 0, len(specs))
	for _, p := range specs {
		if p.Target >= contracts.MinPortNumber && p.Target <= contracts.MaxPortNumber {
			out = append(out, contracts.ComposePort{Target: p.Target, Published: p.Published})
		}
	}
	return out
}

func sortedUnique(items []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(items))
	for _, item := range items {
		item = truncateText(strings.TrimSpace(item), contracts.DockerfileFieldMaxLen)
		if item != "" && !seen[item] {
			seen[item] = true
			out = append(out, item)
		}
	}
	sort.Strings(out)
	return out
}

func resolveBuild(svc *contracts.ComposeService, composeDir string, b composeBuildSpec) {
	if b == (composeBuildSpec{}) {
		return
	}
	ctx := b.Context
	if ctx == "" {
		ctx = contracts.DockerfileRootDir
	}
	if strings.Contains(ctx, contracts.RemoteContextMarker) || strings.HasPrefix(ctx, contracts.RemoteContextGitPrefix) {
		svc.Warnings = append(svc.Warnings, contracts.WarnBuildRemoteContext)
		return
	}
	contextDir, ok := joinInsideRepo(composeDir, ctx)
	dockerfile := b.Dockerfile
	if dockerfile == "" {
		dockerfile = contracts.DockerfileDefaultName
	}
	dockerfilePath, ok2 := joinInsideRepo(contextDir, dockerfile)
	if !ok || !ok2 {
		svc.Warnings = append(svc.Warnings, contracts.WarnBuildEscapesRepo)
		return
	}
	svc.ContextDir, svc.DockerfilePath, svc.HasBuild = contextDir, dockerfilePath, true
}

func joinInsideRepo(base, rel string) (string, bool) {
	if strings.HasPrefix(rel, contracts.PathSeparatorSlash) {
		return "", false
	}
	joined := path.Clean(path.Join(base, rel))
	if !contracts.ValidRepoRelativePath(joined) {
		return "", false
	}
	return joined, true
}

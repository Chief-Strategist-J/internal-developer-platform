/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL UNIFIED SERVICES RULES (V.3 role 05, SCI-SERVICES)

 1. Role:
    - Merges parsed compose services with discovered Dockerfiles into one deduplicated, sorted deployable-service list and filters it by a search term.
 2. Invariants:
    - Base compose files win over override files; a Dockerfile referenced by a compose service is not listed again; a compose file that failed to parse or read appears as one warning entry. Zero IO, zero inline comments below this header.
*/
package rules

import (
	"sort"
	"strings"

	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
)

func MergeServices(files []contracts.ComposeFile, dockerfiles []contracts.DockerfileEntry) []contracts.ServiceEntry {
	entries := []contracts.ServiceEntry{}
	index := map[string]int{}
	referenced := map[string]bool{}
	for _, file := range files {
		if file.ParseError != "" {
			entries = append(entries, failedFileEntry(file))
			continue
		}
		for _, svc := range file.Services {
			entries = mergeComposeService(entries, index, file, svc)
		}
	}
	for _, e := range entries {
		referenced[e.DockerfilePath] = true
	}
	for _, d := range dockerfiles {
		if !referenced[d.Path] {
			entries = append(entries, standaloneEntry(d))
		}
	}
	sort.Slice(entries, func(i, j int) bool { return serviceLess(entries[i], entries[j]) })
	return entries
}

func serviceLess(a, b contracts.ServiceEntry) bool {
	if a.Name != b.Name {
		return a.Name < b.Name
	}
	return a.DockerfilePath+a.ComposeFile < b.DockerfilePath+b.ComposeFile
}

func failedFileEntry(file contracts.ComposeFile) contracts.ServiceEntry {
	return contracts.ServiceEntry{
		Name: file.Path, Kind: contracts.ServiceKindCompose, ComposeFile: file.Path, IsOverride: file.IsOverride,
		Ports: []int{}, DependsOn: []string{}, Profiles: []string{}, Warnings: []string{file.ParseError},
	}
}

func standaloneEntry(d contracts.DockerfileEntry) contracts.ServiceEntry {
	return contracts.ServiceEntry{
		Name: d.SuggestedServiceName, Kind: contracts.ServiceKindDockerfile, DockerfilePath: d.Path, ContextDir: d.ContextDir,
		Ports: []int{}, DependsOn: []string{}, Profiles: []string{}, Buildable: true, Warnings: []string{},
	}
}

func mergeComposeService(entries []contracts.ServiceEntry, index map[string]int, file contracts.ComposeFile, svc contracts.ComposeService) []contracts.ServiceEntry {
	if at, seen := index[svc.Name]; seen {
		mergeInto(&entries[at], file, svc)
		return entries
	}
	index[svc.Name] = len(entries)
	return append(entries, composeEntry(file, svc))
}

func composeEntry(file contracts.ComposeFile, svc contracts.ComposeService) contracts.ServiceEntry {
	kind := contracts.ServiceKindImage
	if svc.HasBuild {
		kind = contracts.ServiceKindCompose
	}
	warnings := append(append([]string{}, file.Warnings...), svc.Warnings...)
	return contracts.ServiceEntry{
		Name: svc.Name, Kind: kind, ComposeFile: file.Path, DockerfilePath: svc.DockerfilePath, ContextDir: svc.ContextDir,
		BuildTarget: svc.Target, Image: svc.Image, Ports: targetPorts(svc.Ports), DependsOn: svc.DependsOn, Profiles: svc.Profiles,
		IsOverride: file.IsOverride, Buildable: svc.HasBuild, Warnings: warnings,
	}
}

func mergeInto(dst *contracts.ServiceEntry, file contracts.ComposeFile, svc contracts.ComposeService) {
	if dst.Image == "" {
		dst.Image = svc.Image
	}
	if !dst.Buildable && svc.HasBuild {
		dst.Kind, dst.Buildable, dst.DockerfilePath, dst.ContextDir, dst.BuildTarget = contracts.ServiceKindCompose, true, svc.DockerfilePath, svc.ContextDir, svc.Target
	}
	dst.Ports = unionInts(dst.Ports, targetPorts(svc.Ports))
	dst.DependsOn = sortedUnique(append(append([]string{}, dst.DependsOn...), svc.DependsOn...))
	dst.Profiles = sortedUnique(append(append([]string{}, dst.Profiles...), svc.Profiles...))
	dst.IsOverride = dst.IsOverride && file.IsOverride
	dst.Warnings = append(dst.Warnings, svc.Warnings...)
	dst.Warnings = append(dst.Warnings, contracts.WarnAlsoDefinedIn+file.Path)
}

func targetPorts(ports []contracts.ComposePort) []int {
	out := make([]int, 0, len(ports))
	for _, p := range ports {
		out = append(out, p.Target)
	}
	return unionInts(nil, out)
}

func unionInts(a, b []int) []int {
	seen := map[int]bool{}
	out := make([]int, 0, len(a)+len(b))
	for _, v := range append(append([]int{}, a...), b...) {
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	sort.Ints(out)
	return out
}

func FilterServices(entries []contracts.ServiceEntry, q string) []contracts.ServiceEntry {
	q = strings.ToLower(strings.TrimSpace(q))
	if q == "" {
		return entries
	}
	out := make([]contracts.ServiceEntry, 0, len(entries))
	for _, e := range entries {
		hay := strings.ToLower(e.Name + " " + e.DockerfilePath + " " + e.ComposeFile + " " + e.Image + " " + e.ContextDir)
		if strings.Contains(hay, q) {
			out = append(out, e)
		}
	}
	return out
}

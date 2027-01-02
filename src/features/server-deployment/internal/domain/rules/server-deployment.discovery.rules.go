/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SERVER DISCOVERY RULES (V.3 role 05)

 1. Role:
    - The fixed, read-only probes and how their output becomes a section.
 2. Invariants:
    - Probes never use sudo, never change the server and never ask for process arguments, environment or container commands, which can carry secrets.
*/
package rules

import (
	"encoding/json"
	"strings"

	"internal-developer-platform/src/features/server-deployment/internal/contracts"
)

type Probe struct {
	Section string
	Argv    []string
}

func dockerList(section string, format string, argv ...string) Probe {
	return Probe{section, append(append([]string{"docker"}, argv...), "--format", format)}
}

func kube(section string, argv ...string) Probe {
	return Probe{section, append([]string{"kubectl", "get"}, argv...)}
}

func Probes() []Probe {
	return []Probe{
		{"os", []string{"cat", "/etc/os-release"}},
		{"kernel", []string{"uname", "-srm"}},
		{"cpu", []string{"lscpu", "-J"}},
		{"memory", []string{"cat", "/proc/meminfo"}},
		{"disks", []string{"lsblk", "-J", "-b"}},
		{"filesystems", []string{"df", "-P", "-B1"}},
		{"interfaces", []string{"ip", "-j", "address"}},
		{"routes", []string{"ip", "-j", "route"}},
		{"ports", []string{"ss", "-H", "-tuln"}},
		{"connections", []string{"ss", "-H", "-tun"}},
		{"processes", []string{"ps", "-eo", "pid,ppid,user,pcpu,pmem,comm", "--no-headers"}},
		{"services", []string{"systemctl", "list-units", "--type=service", "--all", "--plain", "--no-legend", "--no-pager"}},
		{"packages", []string{"dpkg-query", "-W", "-f", "${Package} ${Version}\\n"}},
		dockerList("containers", `{"id":{{json .ID}},"name":{{json .Names}},"image":{{json .Image}},"status":{{json .Status}},"ports":{{json .Ports}}}`, "ps", "-a"),
		dockerList("images", "{{json .}}", "images"),
		dockerList("docker-networks", "{{json .}}", "network", "ls"),
		dockerList("volumes", `{"name":{{json .Name}},"driver":{{json .Driver}}}`, "volume", "ls"),
		{"containerd", []string{"ctr", "version"}},
		{"podman", []string{"podman", "ps", "-a", "--format", `{{.ID}} {{.Names}} {{.Image}} {{.Status}}`}},
		kube("kubernetes-nodes", "nodes", "-o", "wide", "--no-headers"),
		kube("kubernetes-namespaces", "namespaces", "--no-headers"),
		kube("kubernetes-pods", "pods", "-A", "-o", "wide", "--no-headers"),
		kube("kubernetes-deployments", "deployments", "-A", "--no-headers"),
		kube("kubernetes-services", "services", "-A", "--no-headers"),
		kube("kubernetes-ingresses", "ingresses", "-A", "--no-headers"),
		kube("kubernetes-events", "events", "-A", "--no-headers"),
		kube("kubernetes-storage", "persistentvolumes", "--no-headers"),
		kube("kubernetes-network-policies", "networkpolicies", "-A", "--no-headers"),
		kube("kubernetes-cluster", "namespace", "kube-system", "-o", "jsonpath={.metadata.uid}"),
		{"log-sources", []string{"find", "/var/log", "-maxdepth", "2", "-type", "f", "-name", "*.log"}},
	}
}

func KnownSection(name string) bool {
	for _, p := range Probes() {
		if p.Section == name {
			return true
		}
	}
	return false
}

// SectionState reads why a probe failed; a failed probe with an unknown cause stays FAILED.
func SectionState(output string, err error) string {
	if err == nil {
		return contracts.SectionRead
	}
	text := strings.ToLower(output + " " + err.Error())
	switch {
	case strings.Contains(text, "permission denied"), strings.Contains(text, "access denied"), strings.Contains(text, "forbidden"):
		return contracts.SectionDenied
	case strings.Contains(text, "command not found"), strings.Contains(text, ": not found"), strings.Contains(text, "status 127"):
		return contracts.SectionAbsent
	case strings.Contains(text, "cannot connect"), strings.Contains(text, "connection refused"), strings.Contains(text, "was refused"):
		return contracts.SectionStopped
	}
	return contracts.SectionFailed
}

// SectionItems keeps JSON output as JSON and everything else as one item per line.
func SectionItems(output string) []any {
	text := strings.TrimSpace(output)
	if text == "" {
		return []any{}
	}
	var whole any
	if json.Unmarshal([]byte(text), &whole) == nil {
		if list, ok := whole.([]any); ok {
			return list
		}
		return []any{whole}
	}
	items := []any{}
	for _, line := range strings.Split(text, "\n") {
		var value any
		if json.Unmarshal([]byte(line), &value) != nil {
			value = line
		}
		items = append(items, value)
	}
	return items
}

func Summary(s contracts.DiscoverySection) contracts.SectionSummary {
	return contracts.SectionSummary{Name: s.Name, State: s.State, Count: len(s.Items), Truncated: s.Truncated}
}

func Capability(contracts.DiscoverySection) bool { return true }

func Permission(s contracts.DiscoverySection) bool {
	return s.State == contracts.SectionRead || s.State == contracts.SectionDenied
}

func Warning(s contracts.DiscoverySection) bool {
	return s.State != contracts.SectionRead || s.Truncated
}

// Runtimes names each container runtime after the probe that proves it.
func Runtimes(sections []contracts.DiscoverySection) []contracts.SectionSummary {
	names := map[string]string{"containers": "docker", "containerd": "containerd", "podman": "podman", "kubernetes-nodes": "kubernetes"}
	out := []contracts.SectionSummary{}
	for _, s := range sections {
		if name, ok := names[s.Name]; ok {
			summary := Summary(s)
			summary.Name = name
			out = append(out, summary)
		}
	}
	return out
}

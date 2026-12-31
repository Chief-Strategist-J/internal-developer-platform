/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SERVER APPLICATION RULES (V.3 role 05)

 1. Role:
    - Derives applications and their connections from discovered sections; only what a probe returned is reported.
*/
package rules

import (
	"regexp"
	"slices"
	"strings"

	"internal-developer-platform/src/features/server-deployment/internal/contracts"
)

const (
	serviceSuffix = ".service"
	commLength    = 15
)

var publishedPort = regexp.MustCompile(`:(\d+)->`)

func sectionItems(sections []contracts.DiscoverySection, name string) []any {
	for _, s := range sections {
		if s.Name == name {
			return s.Items
		}
	}
	return nil
}

// Dependencies lists the active connections on the published ports of an application.
func Dependencies(app contracts.Application, sections []contracts.DiscoverySection) []string {
	out := []string{}
	for _, m := range publishedPort.FindAllStringSubmatch(app.Ports, -1) {
		for _, item := range sectionItems(sections, "connections") {
			line, _ := item.(string)
			if f := strings.Fields(line); len(f) > 5 && strings.HasSuffix(f[4], ":"+m[1]) && !slices.Contains(out, line) {
				out = append(out, line)
			}
		}
	}
	return out
}

func Applications(sections []contracts.DiscoverySection) []contracts.Application {
	apps := []contracts.Application{}
	for _, item := range sectionItems(sections, "containers") {
		c, ok := item.(map[string]any)
		if !ok {
			continue
		}
		text := func(key string) string { v, _ := c[key].(string); return v }
		apps = append(apps, contracts.Application{ID: "ctr-" + text("name"), Name: text("name"), Source: "container", Technology: text("image"),
			Status: text("status"), Ports: text("ports"), LogSources: []string{"docker logs " + text("name")}, Processes: []string{}})
	}
	for _, item := range sectionItems(sections, "services") {
		line, _ := item.(string)
		f := strings.Fields(line)
		if len(f) < 4 || !strings.HasSuffix(f[0], serviceSuffix) || f[3] != "running" {
			continue
		}
		name := strings.TrimSuffix(f[0], serviceSuffix)
		app := contracts.Application{ID: "svc-" + name, Name: name, Source: "service", Technology: strings.Join(f[4:], " "),
			Status: f[3], LogSources: []string{"journalctl -u " + f[0]}, Processes: []string{}}
		for _, l := range sectionItems(sections, "log-sources") {
			if path, _ := l.(string); strings.HasPrefix(path, "/var/log/"+name) {
				app.LogSources = append(app.LogSources, path)
			}
		}
		for _, p := range sectionItems(sections, "processes") {
			process, _ := p.(string)
			if pf := strings.Fields(process); len(pf) > 5 && pf[5] == name[:min(len(name), commLength)] {
				app.Processes = append(app.Processes, process)
			}
		}
		apps = append(apps, app)
	}
	slices.SortFunc(apps, func(a, b contracts.Application) int { return strings.Compare(a.ID, b.ID) })
	return apps
}

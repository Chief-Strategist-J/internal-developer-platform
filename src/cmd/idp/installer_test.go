package main

import (
	"strings"
	"testing"

	idpassets "internal-developer-platform"
)

func TestEmbeddedDashboardsAreAllListedInGrafanaKustomization(t *testing.T) {
	files, err := embeddedDashboardFiles()
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatal("no embedded dashboards found")
	}
	kustomization, err := idpassets.Assets.ReadFile(grafanaKustomizationPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if !strings.Contains(string(kustomization), f) {
			t.Errorf("dashboard %s is embedded but not listed in %s, so Grafana would never load it", f, grafanaKustomizationPath)
		}
	}
}

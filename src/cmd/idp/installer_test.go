package main

import (
	"bufio"
	"internal-developer-platform/src/infra/config"
	"os"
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

func TestKindManifestFollowsTheAnswers(t *testing.T) {
	standard := kindManifest(clusterChoice{network: networkStandard, httpPort: "18080", httpsPort: "18443"})
	if strings.Contains(standard, "disableDefaultCNI") || !strings.Contains(standard, "hostPort: 18080") {
		t.Fatalf("unexpected standard manifest:\n%s", standard)
	}
	if !strings.Contains(kindManifest(clusterChoice{network: networkCilium}), "disableDefaultCNI: true") {
		t.Fatal("cilium manifest must turn the default network off")
	}
	if !strings.Contains(standard, "listenAddress: 127.0.0.1") {
		t.Fatal("ports must stay on this computer")
	}
}

func TestDropObjectsLeavesOutSkippedParts(t *testing.T) {
	manifest := []byte("kind: Deployment\nmetadata:\n  name: grafana\n---\nkind: ConfigMap\nmetadata:\n  name: otel-agent-config-ftm8bd7kdm\n---\nkind: Deployment\nmetadata:\n  name: platform-api\n")
	objects, err := decodeObjects(manifest)
	if err != nil {
		t.Fatal(err)
	}
	prepared, err := prepareObjects(objects, map[string]bool{"Deployment/grafana": true, "ConfigMap/otel-agent-config": true}, secretExists)
	if err != nil {
		t.Fatal(err)
	}
	kept, err := encodeObjects(prepared)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(kept), "grafana") || strings.Contains(string(kept), "otel-agent") || !strings.Contains(string(kept), "platform-api") {
		t.Fatalf("unexpected manifest:\n%s", kept)
	}
}

func TestAskPartsSkipsWhatWasRefused(t *testing.T) {
	t.Setenv(skippedPartsKey, "")
	t.Setenv("IDP_PF_EXCLUDED_TARGETS", "redis")
	askParts(asker{in: bufio.NewReader(strings.NewReader("n\nno\n\ny\n\n\n")), interactive: true})
	if !skipped(partPortal) || !skipped(partMonitoring) || skipped(partArgoCD) || skipped(partScanner) {
		t.Fatalf("unexpected skipped parts: %q", os.Getenv(skippedPartsKey))
	}
	closed := closedForwards(config.LoadCLISettings())
	if !closed["redis"] || !closed["tempo"] || closed[partArgoCD] {
		t.Fatalf("unexpected closed forwards: %v", closed)
	}
}

func TestWithoutAutomatedSyncKeepsTheRestOfTheApplication(t *testing.T) {
	out, err := withoutAutomatedSync([]byte("spec:\n  project: p\n  syncPolicy:\n    automated:\n      prune: true\n    syncOptions:\n      - CreateNamespace=true\n"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(out), "automated") || !strings.Contains(string(out), "CreateNamespace=true") {
		t.Fatalf("unexpected application:\n%s", out)
	}
}

func TestNewSecretsAreRandomAndExistingOnesAreKept(t *testing.T) {
	objects, err := decodeObjects([]byte("kind: Secret\nmetadata:\n  name: fresh\nstringData:\n  POSTGRES_USER: postgres\n  POSTGRES_PASSWORD: public\n  INCIDENT_WEBHOOK_TOKENS: tenant-a:public\n---\nkind: Secret\nmetadata:\n  name: kept\nstringData:\n  JWT_SECRET: public\n"))
	if err != nil {
		t.Fatal(err)
	}
	prepared, err := prepareObjects(objects, nil, func(name string) (bool, error) { return name == "kept", nil })
	if err != nil {
		t.Fatal(err)
	}
	out, err := encodeObjects(prepared)
	if err != nil {
		t.Fatal(err)
	}
	text := string(out)
	if strings.Contains(text, "public") || strings.Contains(text, "name: kept") || !strings.Contains(text, "POSTGRES_USER: postgres") || !strings.Contains(text, "tenant-a:") {
		t.Fatalf("unexpected secrets:\n%s", text)
	}
}

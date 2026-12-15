/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ORCHESTRATOR SOURCE BUILD BRIDGE TESTS (SV-12, SV-76)

 1. Role:
    - Verifies the untrusted idp-image.json descriptor parser: closed schema, single document, size bound.
 2. Invariants:
    - Written but not run in the authoring session; zero inline comments below this header.
*/
package bridges

import (
	"errors"
	"strings"
	"testing"

	deploymentorchestrator "internal-developer-platform/src/features/deployment-orchestrator"
	"internal-developer-platform/src/infra/config"
)

func TestHostImageDisposableOnlyAfterImportAndWithoutKeepSV_17(t *testing.T) {
	cases := []struct {
		cfg  config.BuildConfig
		want bool
	}{
		{config.BuildConfig{ClusterNodeContainer: "node"}, true},
		{config.BuildConfig{ClusterNodeContainer: "node", KeepImages: true}, false},
		{config.BuildConfig{}, false},
	}
	for i, c := range cases {
		if got := (&OrchestratorImageBuilder{Cfg: c.cfg}).importedAndDisposable(); got != c.want {
			t.Fatalf("case %d: got %v", i, got)
		}
	}
}

func TestParseCIImageDocumentSV_12(t *testing.T) {
	ok := `{"repository":"registry.example/app","digest":"sha256:` + strings.Repeat("a", 64) + `"}`
	img, err := ParseCIImageDocument(ok, "registry.example/app")
	if err != nil || img.Repository != "registry.example/app" {
		t.Fatalf("img = %+v err = %v", img, err)
	}
	bad := []string{`{"repository":"r","digest":"d","extra":1}`, `{"repository":"r"} {"x":1}`, `not json`, strings.Repeat("x", maxImageDocBytes+1)}
	for _, doc := range bad {
		if _, err := ParseCIImageDocument(doc, "registry.example/app"); err == nil {
			t.Fatalf("accepted %q", doc)
		}
	}
}

func TestParseCIImageDocumentRepositoryBindingDO_BUILD_ARTIFACT(t *testing.T) {
	digest := `"digest":"sha256:` + strings.Repeat("a", 64) + `"`
	const expected = "registry.example/idp/demo-app"
	for _, repo := range []string{"registry.example/idp/other-app", "registry.example/idp/demo-app:latest", "registry.example/idp/demo-app@sha256:x", "registry.example/idp/../demo-app", "registry.example/idp/demo-app ", "registry.example/idpevil/demo-app"} {
		doc := `{"repository":"` + repo + `",` + digest + `}`
		if _, err := ParseCIImageDocument(doc, expected); err == nil {
			t.Fatalf("accepted repository %q", repo)
		}
	}
	if _, err := ParseCIImageDocument(`{"repository":"`+expected+`",`+digest+`}`, expected); err != nil {
		t.Fatalf("rejected exact repository: %v", err)
	}
}

func TestMarkDaemonTransientDO_BUILD_TRANSIENT(t *testing.T) {
	daemon := markDaemonTransient(errors.New("exit 1"), "Cannot connect to the Docker daemon at unix:///var/run/docker.sock")
	if !errors.Is(daemon, deploymentorchestrator.ErrBuildTransient) {
		t.Fatalf("daemon outage not transient: %v", daemon)
	}
	if plain := markDaemonTransient(errors.New("exit 1"), "failed to solve: dockerfile parse error"); errors.Is(plain, deploymentorchestrator.ErrBuildTransient) {
		t.Fatalf("build failure marked transient")
	}
}

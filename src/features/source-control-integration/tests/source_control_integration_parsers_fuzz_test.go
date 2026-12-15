/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL UNTRUSTED INPUT FUZZ HARNESS (V.3, SV-58, SV-87)

 1. Role:
    - Native Go fuzz targets for the compose parser, the Dockerfile inspector and the repository path validator; seed corpus doubles as a regression table under plain go test.
 2. Invariants:
    - Parsers never panic, never return file content or env values, and resolved paths always stay repository-root relative. Zero inline comments below this header.
*/
package tests

import (
	"slices"
	"strings"
	"testing"

	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
	"internal-developer-platform/src/features/source-control-integration/internal/domain/rules"
)

const (
	fuzzEnvSecret    = "fuzz-secret-env-value"
	fuzzComposeSeed  = "services:\n  web:\n    build: ./web\n    environment:\n      TOKEN: " + fuzzEnvSecret + "\n    ports: [\"8080:80\"]\n"
	fuzzAliasBomb    = "a: &a [x, x, x, x]\nb: &b [*a, *a, *a, *a]\nc: &c [*b, *b, *b, *b]\nservices:\n  s: {image: x}\n"
	fuzzCustomTag    = "services:\n  s: !!python/object:os.system {image: x}\n  t: !custom {image: y}\n"
	fuzzEscapingPath = "services:\n  s:\n    build:\n      context: ../../outside\n      dockerfile: ..\\x\n"
)

func FuzzParseComposeFile(f *testing.F) {
	for _, seed := range []string{fuzzComposeSeed, fuzzAliasBomb, fuzzCustomTag, fuzzEscapingPath, "", "services: [", "{{{"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, raw string) {
		file := rules.ParseComposeFile("deploy/docker-compose.yml", []byte(raw), false)
		for _, svc := range file.Services {
			if svc.HasBuild && !contracts.ValidRepoRelativePath(svc.DockerfilePath) {
				t.Fatalf("unsafe dockerfile path %q", svc.DockerfilePath)
			}
			if strings.Contains(strings.Join(svc.EnvNames, ""), fuzzEnvSecret) {
				t.Fatal("env value leaked into names")
			}
		}
	})
}

func FuzzParseDockerfile(f *testing.F) {
	for _, seed := range []string{fixtureMultiStage, fixtureContinued, "", "FROM", "EXPOSE \\\n"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, raw string) {
		detail := rules.ParseDockerfile([]byte(raw))
		if detail.BaseImages == nil || detail.ExposedPorts == nil {
			t.Fatal("slices must never be nil")
		}
		if len([]rune(detail.Cmd)) > contracts.DockerfileFieldMaxLen {
			t.Fatal("cmd exceeds the declared bound")
		}
	})
}

func FuzzValidRepoRelativePath(f *testing.F) {
	for _, seed := range []string{"svc/Dockerfile", "../x", "/abs", "a//b", "a\\b", "a\x00b", "."} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, p string) {
		if contracts.ValidRepoRelativePath(p) && (strings.HasPrefix(p, "/") || strings.ContainsAny(p, "\\\x00") || slices.Contains(strings.Split(p, "/"), "..")) {
			t.Fatalf("accepted unsafe path %q", p)
		}
	})
}

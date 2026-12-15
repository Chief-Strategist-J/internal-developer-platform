/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL DOCKERFILE PARSER TESTS (V.3, SCI-DOCKERFILES)

 1. Role:
    - Table tests for the pure Dockerfile summary parser and service-name suggestion.
 2. Invariants:
    - Pure assertions, no network. Zero inline comments below this header.
*/
package tests

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
	"internal-developer-platform/src/features/source-control-integration/internal/domain/rules"
)

const (
	secretMarker       = "s3cr3t-value"
	fixtureMultiStage  = "# build\nFROM --platform=linux/amd64 golang:1.22 AS build\nENV TOKEN=" + secretMarker + "\nRUN go build\n\nfrom alpine:3.19\nuser app\nWORKDIR /srv\nexpose 8080/tcp 9090/udp\nEXPOSE 8080\nENTRYPOINT [\"/srv/app\"]\nCMD --port 8080\n"
	fixtureContinued   = "FROM node:20\nARG NPM_TOKEN=" + secretMarker + "\nEXPOSE 3000 \\\n  # comment inside\n  3001/tcp\nCMD [\"node\", \\\n \"server.js\"]\nLABEL key=" + secretMarker + "\n"
	fixtureLongField   = "FROM alpine\nCMD "
	fixtureBadPortLine = "FROM alpine\nEXPOSE 0 70000 abc $PORT 80\n"
)

func TestSCIDockerfileParserSummarisesFinalStageSCIDockerfiles(t *testing.T) {
	got := rules.ParseDockerfile([]byte(fixtureMultiStage))
	if got.Stages != 2 || !reflect.DeepEqual(got.BaseImages, []string{"golang:1.22", "alpine:3.19"}) {
		t.Fatalf("stages/base images = %d %v", got.Stages, got.BaseImages)
	}
	if !reflect.DeepEqual(got.ExposedPorts, []int{8080, 9090}) || got.User != "app" || got.Workdir != "/srv" {
		t.Fatalf("final stage fields = %+v", got)
	}
	if got.Entrypoint != `["/srv/app"]` || got.Cmd != "--port 8080" || got.Truncated {
		t.Fatalf("entrypoint/cmd = %q %q truncated=%v", got.Entrypoint, got.Cmd, got.Truncated)
	}
}

func TestSCIDockerfileParserHandlesContinuationsAndNeverReturnsSecretsSCIDockerfiles(t *testing.T) {
	got := rules.ParseDockerfile([]byte(fixtureContinued))
	if !reflect.DeepEqual(got.ExposedPorts, []int{3000, 3001}) || got.Cmd != `["node", "server.js"]` {
		t.Fatalf("continuation parse = %+v", got)
	}
	raw, _ := json.Marshal(got)
	if strings.Contains(string(raw), secretMarker) {
		t.Fatalf("secret leaked in %s", raw)
	}
}

func TestSCIDockerfileParserBoundsSCIDockerfiles(t *testing.T) {
	long := rules.ParseDockerfile([]byte(fixtureLongField + strings.Repeat("a", contracts.DockerfileFieldMaxLen*2)))
	if len([]rune(long.Cmd)) != contracts.DockerfileFieldMaxLen {
		t.Errorf("cmd length = %d", len([]rune(long.Cmd)))
	}
	big := rules.ParseDockerfile([]byte("FROM alpine\n" + strings.Repeat("#", contracts.DockerfileMaxBytes)))
	if !big.Truncated || big.Stages != 1 {
		t.Errorf("oversized file: truncated=%v stages=%d", big.Truncated, big.Stages)
	}
	ports := rules.ParseDockerfile([]byte(fixtureBadPortLine))
	if !reflect.DeepEqual(ports.ExposedPorts, []int{80}) {
		t.Errorf("ports = %v", ports.ExposedPorts)
	}
}

func TestSCIServiceNameSuggestionSCIDockerfiles(t *testing.T) {
	cases := []struct{ dir, repo, want string }{
		{"services/Order_API", "repo", "order-api"},
		{".", "Orders.Repo", "orders-repo"},
		{"a/--x--", "repo", "x"},
		{"svc/" + strings.Repeat("a", contracts.ServiceNameMaxLen+10), "repo", strings.Repeat("a", contracts.ServiceNameMaxLen)},
	}
	for _, c := range cases {
		if got := rules.SuggestServiceName(c.dir, c.repo); got != c.want {
			t.Errorf("SuggestServiceName(%q, %q) = %q, want %q", c.dir, c.repo, got, c.want)
		}
	}
}

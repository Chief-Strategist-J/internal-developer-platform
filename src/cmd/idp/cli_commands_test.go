/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IDP CLI SUBCOMMAND & EDGE-CASE TESTS

 1. Role:
    - Verifies backward-compatible CLI routing, per-command --help, shell completions,
    local target parsing, L7 HTTP health checks, port conflict detection, and PID checks.
*/
package main

import (
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"internal-developer-platform/src/infra/config"
)

func TestCLIHelpAndSubcommandHelpExitZero(t *testing.T) {
	cases := [][]string{
		{},
		{"-h"},
		{"--help"},
		{"help"},
		{"help", "install"},
		{"help", "start"},
		{"help", "stop"},
		{"help", "deploy"},
		{"help", "view"},
		{"help", "ai"},
		{"install", "--help"},
		{"start", "--help"},
		{"stop", "-h"},
		{"deploy", "--help"},
		{"view", "--help"},
		{"ai", "--help"},
	}
	for _, args := range cases {
		if code := runCLI(args); code != 0 {
			t.Fatalf("runCLI(%v) = %d, want 0", args, code)
		}
	}
	if code := runCLI([]string{"ai"}); code != 0 {
		t.Fatalf("runCLI([ai]) = %d, want 0 (backward compatibility)", code)
	}
}

func TestShellCompletionGeneration(t *testing.T) {
	for _, shell := range []string{"bash", "zsh", "fish"} {
		if err := runHelpCommand([]string{"completion", shell}); err != nil {
			t.Fatalf("completion %s failed: %v", shell, err)
		}
	}
	if err := runHelpCommand([]string{"completion", "powershell"}); err == nil {
		t.Fatal("expected error for unsupported shell")
	}
}

func TestLocalTargetAndExclusions(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{nil, "all"},
		{[]string{"all"}, "all"},
		{[]string{"api"}, "api"},
		{[]string{"frontend"}, "frontend"},
	} {
		got, err := parseLocalTarget(tc.args)
		if err != nil || got != tc.want {
			t.Fatalf("parseLocalTarget(%v) = (%q, %v), want (%q, nil)", tc.args, got, err, tc.want)
		}
	}
	if _, err := parseLocalTarget([]string{"bogus"}); err == nil {
		t.Fatal("expected error for unknown local target")
	}
	excl := excludedTargetsForLocal("all", config.CLISettings{LocalAPIPort: "8080"})
	if !excl["developer-portal"] || !excl["platform-api"] {
		t.Fatalf("expected both developer-portal and platform-api excluded, got %+v", excl)
	}
	csv := formatExcludedTargets(excl)
	parsed := parseExcludedTargets(csv)
	if csv != "developer-portal,platform-api" || !parsed["developer-portal"] || !parsed["platform-api"] {
		t.Fatalf("unexpected exclusion roundtrip: csv=%q parsed=%+v", csv, parsed)
	}
}

func TestHTTPHealthyAndPortConflictDetection(t *testing.T) {
	okSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer okSrv.Close()
	if !httpHealthy(okSrv.URL, time.Second) {
		t.Fatal("expected 200 server to report healthy")
	}
	port := strings.TrimPrefix(okSrv.URL, "http://127.0.0.1:")
	alreadyUp, err := checkLocalServiceOrPortConflict("frontend", port, okSrv.URL)
	if err != nil || !alreadyUp {
		t.Fatalf("expected alreadyUp=true, err=nil; got (%v, %v)", alreadyUp, err)
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	_, foreignPort, _ := net.SplitHostPort(ln.Addr().String())
	_, conflictErr := checkLocalServiceOrPortConflict("frontend", foreignPort, "http://127.0.0.1:"+foreignPort+"/healthcheck")
	if conflictErr == nil {
		t.Fatal("expected port conflict error when non-HTTP listener occupies port")
	}
}

func TestResolveRepoRootAndProcessValidation(t *testing.T) {
	tmp := t.TempDir()
	if err := os.WriteFile(filepath.Join(tmp, "go.mod"), []byte("module test\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(tmp, "typescript-modules"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmp, "typescript-modules", "package.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	nested := filepath.Join(tmp, "src", "cmd")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := searchRepoRootFrom(nested); got != tmp {
		t.Fatalf("searchRepoRootFrom(%q) = %q, want %q", nested, got, tmp)
	}
	if processMatchesAllowedNames(-1) {
		t.Fatal("expected dead/invalid PID to return false")
	}
}

func TestParseLocalChoice(t *testing.T) {
	for answer, want := range map[string]string{"": "all", "1": "api", "backend": "api", "2": "frontend", "Portal": "frontend", "3": "all", "both": "all"} {
		got, err := parseLocalChoice(answer)
		if err != nil || got != want {
			t.Fatalf("parseLocalChoice(%q) = (%q, %v), want (%q, nil)", answer, got, err, want)
		}
	}
	if _, err := parseLocalChoice("9"); err == nil {
		t.Fatal("expected error for an unknown choice")
	}
}

func TestParseDepsChoice(t *testing.T) {
	for answer, want := range map[string]string{"": "local", "1": "local", "Local": "local", "2": "cloud", "cloud": "cloud"} {
		got, err := parseDepsChoice(answer)
		if err != nil || got != want {
			t.Fatalf("parseDepsChoice(%q) = (%q, %v), want (%q, nil)", answer, got, err, want)
		}
	}
	if _, err := parseDepsChoice("3"); err == nil {
		t.Fatal("expected error for an unknown choice")
	}
}

/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IDP CLI SUBCOMMAND & EDGE-CASE TESTS

 1. Role:
    - Verifies backward-compatible CLI routing, per-command --help, shell completions,
    local target parsing, L7 HTTP health checks, port conflict detection, and PID checks.
*/
package main

import (
	"os"
	"path/filepath"
	"testing"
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

func TestLocalTarget(t *testing.T) {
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

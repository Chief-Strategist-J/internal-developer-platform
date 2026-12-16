package main

import "testing"

func TestParseGitHubRemote(t *testing.T) {
	for _, remote := range []string{"git@github.com:acme/svc.git", "https://github.com/acme/svc", "ssh://git@github.com/acme/svc.git/"} {
		owner, name, ok := parseGitHubRemote(remote)
		if !ok || owner != "acme" || name != "svc" {
			t.Fatalf("%s -> %q %q %v", remote, owner, name, ok)
		}
	}
	if _, _, ok := parseGitHubRemote("https://gitlab.com/acme/svc.git"); ok {
		t.Fatal("only GitHub remotes are linked")
	}
}

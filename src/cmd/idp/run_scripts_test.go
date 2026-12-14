package main

import "testing"

func TestDiscoverScripts(t *testing.T) {
	root, err := resolveRepoRoot("")
	if err != nil {
		t.Fatal(err)
	}
	scripts, err := discoverScripts(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"check/check-all-contracts", "deploy/kind-redeploy", "generate/portal-create-forms"} {
		if scripts[name] == "" {
			t.Errorf("missing %s", name)
		}
	}
	for _, name := range []string{"lib/common", "git-hooks/lib", "git-hooks/pre-push"} {
		if scripts[name] != "" {
			t.Errorf("%s must not be runnable", name)
		}
	}
}

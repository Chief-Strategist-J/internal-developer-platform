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
	for _, name := range []string{"migrate/migrate", "run/dev", "test/test.curl-api"} {
		if scripts[name] == "" {
			t.Errorf("missing %s", name)
		}
	}
	for _, name := range []string{"test/lib/curl_helpers", "test/lib/contract_curl"} {
		if scripts[name] != "" {
			t.Errorf("%s must not be runnable", name)
		}
	}
}

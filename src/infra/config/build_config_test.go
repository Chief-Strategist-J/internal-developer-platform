/*
ALGORITHM & ARCHITECTURE BLUEPRINT: BUILD CONFIG VALIDATION TESTS (CV-18, CFG-01)

 1. Role:
    - Verifies the isolated executor refuses to boot until every hardening value is declared.
 2. Invariants:
    - Written but not run in the authoring session; zero inline comments below this header.
*/
package config

import (
	"errors"
	"testing"
)

func isolatedBuildConfig() BuildConfig {
	return BuildConfig{
		ServerEnabled: true, ServerExecutor: BuildExecutorIsolated, IsolatedNamespace: "ns", IsolatedBuilderImage: "b", IsolatedFetchImage: "f",
		IsolatedDeadlineSeconds: 1, IsolatedTTLSeconds: 1, IsolatedPollSeconds: 1, IsolatedCPURequest: "1", IsolatedCPULimit: "1",
		IsolatedMemoryRequest: "1", IsolatedMemoryLimit: "1", IsolatedEphemeralReq: "1", IsolatedEphemeralLimit: "1",
		IsolatedWorkspaceLimit: "1", IsolatedNetworkPolicy: "np", MaxArchiveBytes: 1, MaxExtractBytes: 1, MaxExtractFiles: 1,
	}
}

func TestIsolatedBuildConfigRequiresHardeningValuesCV_18(t *testing.T) {
	if err := isolatedBuildConfig().Validate("prod"); err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func(*BuildConfig){
		"ephemeral":      func(c *BuildConfig) { c.IsolatedEphemeralLimit = "" },
		"workspace":      func(c *BuildConfig) { c.IsolatedWorkspaceLimit = "" },
		"network policy": func(c *BuildConfig) { c.IsolatedNetworkPolicy = "" },
		"extract files":  func(c *BuildConfig) { c.MaxExtractFiles = 0 },
	} {
		cfg := isolatedBuildConfig()
		mutate(&cfg)
		if err := cfg.Validate("prod"); !errors.Is(err, ErrBuildIsolatedIncomplete) {
			t.Fatalf("%s: err = %v", name, err)
		}
	}
}

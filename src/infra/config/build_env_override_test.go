package config

import (
	"slices"
	"testing"
)

func TestBuildEnvOverridesTurnOnLocalHostBuild(t *testing.T) {
	t.Setenv("BUILD_SERVER_ENABLED", "true")
	t.Setenv("BUILD_SERVER_EXECUTOR", BuildExecutorHost)
	t.Setenv("BUILD_HOST_ALLOWED_ENVIRONMENTS", "development,local")
	t.Setenv("BUILD_IMAGE_REPOSITORY_PREFIX", "idp-local")
	t.Setenv("BUILD_CLUSTER_NODE_CONTAINER", "kind-control-plane")
	cfg := &AppConfig{Environment: "development"}
	applyBuildEnvOverrides(cfg)
	applyBoolEnvOverrides(cfg)
	b := cfg.Build
	if !b.ServerEnabled || b.ServerExecutor != BuildExecutorHost || b.ImageRepositoryPrefix != "idp-local" || b.ClusterNodeContainer != "kind-control-plane" ||
		!slices.Equal(b.HostAllowedEnvironments, []string{"development", "local"}) {
		t.Fatalf("build config = %+v", b)
	}
	if err := b.Validate("development"); err != nil {
		t.Fatalf("host build must validate in development: %v", err)
	}
	if err := b.Validate("production"); err == nil {
		t.Fatal("host build must be refused outside the allowed environments")
	}
}

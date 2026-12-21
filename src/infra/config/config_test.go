/*
Package config tests verify loading, environment variable overrides, and declarative validation
for the internal-developer-platform service configuration.
*/
package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadConfigDefault(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("failed to get current working directory: %v", err)
	}

	configPath := filepath.Join(wd, "../../../config/default.yaml")
	cfg, err := LoadConfig(configPath)
	if err != nil {
		t.Fatalf("unexpected error loading default config: %v", err)
	}

	if cfg.Server.Port != 8080 {
		t.Errorf("expected default server port 8080, got %d", cfg.Server.Port)
	}
	if cfg.Server.AdminPort != 8081 {
		t.Errorf("expected default admin port 8081, got %d", cfg.Server.AdminPort)
	}
	if cfg.Kubernetes.Endpoint != "https://k8s-api.internal:6443" {
		t.Errorf("expected default k8s endpoint, got %s", cfg.Kubernetes.Endpoint)
	}
	if cfg.ArgoCD.Endpoint != "https://argocd.internal:443" {
		t.Errorf("expected default argocd endpoint, got %s", cfg.ArgoCD.Endpoint)
	}
	if len(cfg.Endpoints.External["environment_management"]) < 25 {
		t.Errorf("expected environment_management external endpoints loaded from endpoints.yaml, got %d", len(cfg.Endpoints.External["environment_management"]))
	}
	if cfg.Endpoints.RoutePaths["environment_management"]["download_config_suffix"] != ":download-config" {
		t.Errorf("expected download_config_suffix in route paths, got %q", cfg.Endpoints.RoutePaths["environment_management"]["download_config_suffix"])
	}
}

func TestLoadConfigEnvironmentOverrides(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("failed to get current working directory: %v", err)
	}

	t.Setenv("PORT", "9999")
	t.Setenv("ADMIN_PORT", "9998")
	t.Setenv("KUBERNETES_API_URL", "https://k8s-prod.gke:443")
	t.Setenv("ARGOCD_SERVER_URL", "https://argo-prod.internal:443")
	t.Setenv("ARGOCD_TOKEN", "secret-token-12345")
	t.Setenv("GOOGLE_CLOUD_PROJECT", "custom-gcp-project")
	t.Setenv("CLOUD_SQL_ADMIN_BASE_URL", "https://custom-sqladmin.internal")
	t.Setenv("CLOUD_DNS_BASE_URL", "https://custom-dns.internal")

	configPath := filepath.Join(wd, "../../../config/default.yaml")
	cfg, err := LoadConfig(configPath)
	if err != nil {
		t.Fatalf("unexpected error loading config with overrides: %v", err)
	}

	if cfg.Server.Port != 9999 {
		t.Errorf("expected overridden port 9999, got %d", cfg.Server.Port)
	}
	if cfg.Server.AdminPort != 9998 {
		t.Errorf("expected overridden admin port 9998, got %d", cfg.Server.AdminPort)
	}
	if cfg.Kubernetes.Endpoint != "https://k8s-prod.gke:443" {
		t.Errorf("expected overridden k8s endpoint, got %s", cfg.Kubernetes.Endpoint)
	}
	if cfg.ArgoCD.Endpoint != "https://argo-prod.internal:443" {
		t.Errorf("expected overridden argocd endpoint, got %s", cfg.ArgoCD.Endpoint)
	}
	if cfg.ArgoCD.Token != "secret-token-12345" {
		t.Errorf("expected overridden argocd token, got %s", cfg.ArgoCD.Token)
	}

	if cfg.GCP.ProjectID != "custom-gcp-project" {
		t.Errorf("expected overridden gcp project_id, got %s", cfg.GCP.ProjectID)
	}
	if cfg.GCP.CloudSQLAdminURL != "https://custom-sqladmin.internal" {
		t.Errorf("expected overridden cloud sql url, got %s", cfg.GCP.CloudSQLAdminURL)
	}
	if cfg.GCP.CloudDNSURL != "https://custom-dns.internal" {
		t.Errorf("expected overridden cloud dns url, got %s", cfg.GCP.CloudDNSURL)
	}
}

func TestValidateConfigPortCollision(t *testing.T) {
	cfg := &AppConfig{
		Server: ServerConfig{
			Port:      8080,
			AdminPort: 8080,
		},
		Database: DatabaseConfig{
			URL: "postgres://localhost:5432/db",
		},
		Redis: RedisConfig{
			Address: "localhost:6379",
		},
		Auth: AuthConfig{
			JWTSecret: "super-secure-secret-key-12345",
			Issuer:    "test-issuer",
		},
		Kubernetes: KubernetesConfig{
			Endpoint: "https://k8s.internal:6443",
		},
		ArgoCD: ArgoCDConfig{
			Endpoint: "https://argo.internal:443",
		},
	}

	err := validateConfig(cfg)
	if err == nil {
		t.Errorf("expected error on port collision")
	}
}

func TestValidateConfigShortSecret(t *testing.T) {
	cfg := &AppConfig{
		Server: ServerConfig{
			Port:      8080,
			AdminPort: 8081,
		},
		Database: DatabaseConfig{
			URL: "postgres://localhost:5432/db",
		},
		Redis: RedisConfig{
			Address: "localhost:6379",
		},
		Auth: AuthConfig{
			JWTSecret: "short",
			Issuer:    "test-issuer",
		},
		Kubernetes: KubernetesConfig{
			Endpoint: "https://k8s.internal:6443",
		},
		ArgoCD: ArgoCDConfig{
			Endpoint: "https://argo.internal:443",
		},
	}

	err := validateConfig(cfg)
	if err == nil {
		t.Errorf("expected error on short JWT secret")
	}
}

func TestLoadConfigGitRevertEnvOverrides(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("failed to get current working directory: %v", err)
	}
	t.Setenv("GIT_REVERT_API_URL", "https://git.example.test")
	t.Setenv("GIT_REVERT_TOKEN", "revert-token")
	t.Setenv("GIT_REVERT_REPOSITORY", "org/repo")
	t.Setenv("GIT_REVERT_BASE_BRANCH", "release")

	cfg, err := LoadConfig(filepath.Join(wd, "../../../config/default.yaml"))
	if err != nil {
		t.Fatalf("unexpected error loading config: %v", err)
	}
	got := cfg.GitRevert
	if got.Endpoint != "https://git.example.test" || got.Token != "revert-token" || got.Repository != "org/repo" || got.BaseBranch != "release" {
		t.Fatalf("git revert env overrides not applied: %+v", got)
	}
}

func TestLoadConfigSLOManagementDefaultsAndOverrides(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("failed to get working dir: %v", err)
	}
	t.Setenv("SLO_PROMETHEUS_URL", "http://prom-slo.internal:9090")
	t.Setenv("SLO_PAGERDUTY_ROUTING_KEY", "pd-test-key")
	t.Setenv("SLO_JIRA_PROJECT_KEY", "PLAT")

	cfg, err := LoadConfig(filepath.Join(wd, "../../../config/default.yaml"))
	if err != nil {
		t.Fatalf("load default config failed: %v", err)
	}
	slo := cfg.SLOManagement
	if slo.EvalIntervalSeconds != 60 || slo.Critical.BurnRateMilli != 14400 || slo.Severe.BurnRateMilli != 6000 || slo.Slow.BurnRateMilli != 1000 {
		t.Fatalf("unexpected SLO burn defaults: %+v", slo)
	}
	if slo.MinTrafficFloor != 1000 || slo.MinAbsoluteErrorCount != 5 || slo.DefaultFreezeMode != "ENFORCE" || slo.AutoRecoveryHysteresisPpm != 50000 {
		t.Fatalf("unexpected SLO freeze defaults: %+v", slo)
	}
	if cfg.Observability.PrometheusURL != "http://prom-slo.internal:9090" || slo.Notifier.PagerDutyRoutingKey != "pd-test-key" || slo.Notifier.JiraProjectKey != "PLAT" {
		t.Fatalf("SLO env overrides not applied: prom=%q notifier=%+v", cfg.Observability.PrometheusURL, slo.Notifier)
	}
}

func TestLoadConfigTemporalDefaultsAndOverrides(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("failed to get working dir: %v", err)
	}
	t.Setenv("TEMPORAL_HOST_PORT", "temporal.idp-system.svc:7233")
	t.Setenv("TEMPORAL_NAMESPACE", "idp-prod")
	t.Setenv("TEMPORAL_ENABLED", "true")

	cfg, err := LoadConfig(filepath.Join(wd, "../../../config/default.yaml"))
	if err != nil {
		t.Fatalf("load default config failed: %v", err)
	}
	if !cfg.Temporal.Enabled || cfg.Temporal.HostPort != "temporal.idp-system.svc:7233" || cfg.Temporal.Namespace != "idp-prod" {
		t.Fatalf("unexpected temporal config: %+v", cfg.Temporal)
	}
	if cfg.Temporal.DefaultTaskQueue != "idp-orchestration-normal" || cfg.Temporal.CriticalTaskQueue != "idp-orchestration-critical" || cfg.Temporal.LeaseTTLSeconds != 30 {
		t.Fatalf("unexpected temporal defaults: %+v", cfg.Temporal)
	}
}

func TestValidateConfigProductionRequiresSecretsAndTLS(t *testing.T) {
	base := func() *AppConfig {
		return &AppConfig{
			Environment: "production",
			Server:      ServerConfig{Port: 8080, AdminPort: 8081},
			Database:    DatabaseConfig{URL: "postgres://user:pass@db:5432/idp_db?sslmode=verify-full"},
			Redis:       RedisConfig{Address: "redis:6379"},
			Auth:        AuthConfig{JWTSecret: "prod-jwt-signing-secret-0123456789"},
			Kubernetes:  KubernetesConfig{Endpoint: "https://k8s.internal:6443"},
			ArgoCD:      ArgoCDConfig{Endpoint: "https://argo.internal:443", WebhookSecret: "prod-gitops-webhook-secret"},
			API: APIConfig{
				Page:        APIPageConfig{CursorSecret: "cursor-secret-0123456789"},
				Idempotency: APIIdempotencyConfig{FingerprintKey: "idem-key-0123456789", Store: "postgres"},
			},
		}
	}
	if err := validateConfig(base()); err != nil {
		t.Fatalf("expected valid production config, got %v", err)
	}
	verifyCA := base()
	verifyCA.Database.URL = "postgres://user:pass@db:5432/idp_db?sslmode=verify-ca"
	if err := validateConfig(verifyCA); err != nil {
		t.Fatalf("expected sslmode=verify-ca to be valid, got %v", err)
	}
	loopbackReq := base()
	loopbackReq.Database.URL = "postgres://user:pass@127.0.0.1:5432/idp_db?sslmode=require"
	if err := validateConfig(loopbackReq); err != nil {
		t.Fatalf("expected loopback sslmode=require to be valid, got %v", err)
	}
	requireNonLoopback := base()
	requireNonLoopback.Database.URL = "postgres://user:pass@db:5432/idp_db?sslmode=require"
	if err := validateConfig(requireNonLoopback); err == nil {
		t.Fatal("expected error when production non-loopback database.url uses sslmode=require instead of verify-full/verify-ca")
	}
	noDB := base()
	noDB.Database.URL = ""
	if err := validateConfig(noDB); err == nil {
		t.Fatal("expected error when production database.url is empty")
	}
	insecureDB := base()
	insecureDB.Database.URL = "postgres://user:pass@db:5432/idp_db?sslmode=disable"
	if err := validateConfig(insecureDB); err == nil {
		t.Fatal("expected error when production database.url disables TLS")
	}
	noJWT := base()
	noJWT.Auth.JWTSecret = ""
	if err := validateConfig(noJWT); err == nil {
		t.Fatal("expected error when production auth.jwt_secret is empty")
	}
}

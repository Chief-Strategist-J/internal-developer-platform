/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IDP GO CLUSTER INSTALLER

 1. Role:
    - Replaces scripts/run/k8s-local.sh entirely in Go: provisions Kind cluster, CoreDNS,
      ExternalSecrets CRDs, metrics-server, ingress-nginx, ArgoCD, platform-api and
      developer-portal images, Kustomize dev overlay, and per-feature Postgres migrations.
 2. Invariants:
    - Zero shell wrapper dependencies; zero inline comments below this header.
*/
package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const kindClusterManifest = `kind: Cluster
apiVersion: kind.x-k8s.io/v1alpha4
nodes:
- role: control-plane
  extraPortMappings:
  - containerPort: 30080
    hostPort: 30080
    protocol: TCP
  - containerPort: 30443
    hostPort: 30443
    protocol: TCP
`

func installClusterStack(root string) error {
	if err := ensureKindCluster(); err != nil {
		return err
	}
	if err := installClusterAddons(); err != nil {
		return err
	}
	if err := buildAndLoadPlatformImages(root); err != nil {
		return err
	}
	if err := applyPlatformManifests(root); err != nil {
		return err
	}
	if err := waitForPlatformServices(); err != nil {
		return err
	}
	if err := startPortForwards(); err != nil {
		return err
	}
	if err := applyDatabaseMigrations(root); err != nil {
		return err
	}
	printInstallSummary()
	return nil
}

func ensureKindCluster() error {
	name := clusterName()
	out, _ := exec.Command("kind", "get", "clusters").Output()
	exists := false
	for _, line := range strings.Split(string(out), "\n") {
		if strings.TrimSpace(line) == name {
			exists = true
			break
		}
	}

	if exists {
		fmt.Printf("[INFO] Kind cluster '%s' exists; ensuring control-plane is running...\n", name)
		_ = exec.Command("docker", "start", name+"-control-plane").Run()
		for i := 0; i < 30; i++ {
			if exec.Command("kubectl", "cluster-info", "--context", "kind-"+name).Run() == nil {
				break
			}
			time.Sleep(2 * time.Second)
		}
	} else {
		fmt.Printf("[INFO] Creating Kind cluster '%s'...\n", name)
		cmd := exec.Command("kind", "create", "cluster", "--name", name, "--config=-")
		cmd.Stdin = strings.NewReader(kindClusterManifest)
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			return err
		}
	}

	_ = runStreamed("kubectl", "cluster-info", "--context", "kind-"+name)
	cmOut, err := exec.Command("kubectl", "get", "configmap", "coredns", "-n", "kube-system", "-o", "yaml").Output()
	if err == nil && strings.Contains(string(cmOut), "forward . /etc/resolv.conf") {
		patched := strings.ReplaceAll(string(cmOut), "forward . /etc/resolv.conf", "forward . 1.1.1.1 8.8.8.8")
		applyCmd := exec.Command("kubectl", "apply", "-f", "-")
		applyCmd.Stdin = strings.NewReader(patched)
		_ = applyCmd.Run()
		_ = exec.Command("kubectl", "rollout", "restart", "-n", "kube-system", "deployment/coredns").Run()
	}
	return nil
}

func installClusterAddons() error {
	fmt.Println("[INFO] Installing External Secrets CRDs...")
	_ = runStreamed("kubectl", "apply", "-f", "https://raw.githubusercontent.com/external-secrets/external-secrets/v0.9.11/deploy/crds/bundle.yaml", "--server-side", "--force-conflicts")

	fmt.Println("[INFO] Installing metrics-server...")
	if err := runStreamed("kubectl", "apply", "-f", "https://github.com/kubernetes-sigs/metrics-server/releases/latest/download/components.yaml", "--server-side", "--force-conflicts"); err != nil {
		return err
	}
	argsOut, _ := exec.Command("kubectl", "-n", "kube-system", "get", "deployment", "metrics-server", "-o", "jsonpath={.spec.template.spec.containers[0].args}").Output()
	if !strings.Contains(string(argsOut), "--kubelet-insecure-tls") {
		_ = exec.Command("kubectl", "patch", "deployment", "metrics-server", "-n", "kube-system", "--type=json", "-p=[{\"op\":\"add\",\"path\":\"/spec/template/spec/containers/0/args/-\",\"value\":\"--kubelet-insecure-tls\"}]").Run()
	}
	_ = runStreamed("kubectl", "wait", "--for=condition=available", "deployment/metrics-server", "-n", "kube-system", "--timeout=120s")

	fmt.Println("[INFO] Installing ingress-nginx controller...")
	if err := runStreamed("kubectl", "apply", "-f", "https://raw.githubusercontent.com/kubernetes/ingress-nginx/main/deploy/static/provider/kind/deploy.yaml", "--server-side", "--force-conflicts"); err != nil {
		return err
	}
	_ = runStreamed("kubectl", "wait", "--namespace", "ingress-nginx", "--for=condition=ready", "pod", "-l", "app.kubernetes.io/component=controller", "--timeout=180s")

	fmt.Println("[INFO] Installing ArgoCD control plane...")
	if exec.Command("kubectl", "get", "ns", "argocd").Run() != nil {
		_ = exec.Command("kubectl", "create", "namespace", "argocd").Run()
	}
	if err := runStreamed("kubectl", "apply", "-n", "argocd", "-f", "https://raw.githubusercontent.com/argoproj/argo-cd/stable/manifests/install.yaml", "--server-side", "--force-conflicts"); err != nil {
		return err
	}
	return runStreamed("kubectl", "wait", "--for=condition=available", "deployment/argocd-server", "-n", "argocd", "--timeout=300s")
}

func buildAndLoadPlatformImages(root string) error {
	fmt.Println("[INFO] Building and loading ghcr.io/scaibu/platform-api:latest...")
	if err := runStreamedInDir(root, "docker", "build", "-f", "deploy/docker/service/Dockerfile", "-t", "ghcr.io/scaibu/platform-api:latest", "."); err != nil {
		return err
	}
	if err := importImageIntoCluster("ghcr.io/scaibu/platform-api:latest"); err != nil {
		return err
	}

	fmt.Println("[INFO] Building and loading ghcr.io/scaibu/developer-portal:latest...")
	if err := runStreamedInDir(root, "docker", "build", "-f", "deploy/docker/service/Dockerfile.typescript", "-t", "ghcr.io/scaibu/developer-portal:latest", "."); err != nil {
		return err
	}
	return importImageIntoCluster("ghcr.io/scaibu/developer-portal:latest")
}

func applyPlatformManifests(root string) error {
	fmt.Println("[INFO] Applying Kustomize dev overlay...")
	_ = exec.Command("kubectl", "apply", "-f", filepath.Join(root, "deploy", "argocd", "projects", "platform.project.yaml")).Run()
	_ = exec.Command("kubectl", "apply", "-f", filepath.Join(root, "deploy", "argocd", "applications", "app.dev.yaml")).Run()
	if exec.Command("kubectl", "get", "ns", "dev").Run() != nil {
		_ = exec.Command("kubectl", "create", "namespace", "dev").Run()
	}
	if err := runStreamed("kubectl", "apply", "-k", filepath.Join(root, "deploy", "k8s", "overlays", "dev"), "--server-side", "--force-conflicts"); err != nil {
		return err
	}
	_ = exec.Command("kubectl", "delete", "externalsecret", "platform-credentials", "-n", "dev", "--ignore-not-found=true").Run()
	_ = exec.Command("kubectl", "delete", "clustersecretstore", "gcp-secret-manager", "--ignore-not-found=true").Run()
	_ = exec.Command("kubectl", "rollout", "restart", "deployment/platform-api", "-n", "dev").Run()
	_ = exec.Command("kubectl", "rollout", "restart", "deployment/developer-portal", "-n", "dev").Run()
	return nil
}

func waitForPlatformServices() error {
	fmt.Println("[INFO] Waiting for cluster services in namespace 'dev'...")
	checks := [][]string{
		{"wait", "--for=condition=ready", "pod", "-l", "app.kubernetes.io/name=postgres", "-n", "dev", "--timeout=120s"},
		{"wait", "--for=condition=ready", "pod", "-l", "app.kubernetes.io/name=redis", "-n", "dev", "--timeout=120s"},
		{"wait", "--for=condition=available", "deployment/platform-api", "-n", "dev", "--timeout=120s"},
		{"wait", "--for=condition=available", "deployment/developer-portal", "-n", "dev", "--timeout=120s"},
	}
	for _, args := range checks {
		if err := runStreamed("kubectl", args...); err != nil {
			return err
		}
	}
	return nil
}

func applyDatabaseMigrations(root string) error {
	fmt.Println("[INFO] Applying PostgreSQL roles and per-feature migrations in dev/postgres-0...")
	rolesSQL, err := os.ReadFile(filepath.Join(root, "database", "roles.sql"))
	if err == nil {
		_ = execSQLInPod(string(rolesSQL))
	}
	_ = execSQLInPod("CREATE SCHEMA IF NOT EXISTS platform; CREATE TABLE IF NOT EXISTS platform.schema_migrations (filename TEXT PRIMARY KEY, applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW());")

	var migrations []string
	_ = filepath.Walk(filepath.Join(root, "src", "features"), func(path string, info os.FileInfo, walkErr error) error {
		if walkErr == nil && !info.IsDir() && strings.HasSuffix(info.Name(), ".up.sql") && strings.Contains(path, filepath.Join("database", "migrations")) {
			migrations = append(migrations, path)
		}
		return nil
	})
	sort.Slice(migrations, func(i, j int) bool {
		return filepath.Base(migrations[i]) < filepath.Base(migrations[j])
	})

	for _, file := range migrations {
		rel, _ := filepath.Rel(root, file)
		checkOut, _ := exec.Command("kubectl", "exec", "-n", "dev", "postgres-0", "--", "psql", "-tAc", fmt.Sprintf("SELECT 1 FROM platform.schema_migrations WHERE filename = '%s' LIMIT 1;", rel), "-U", "postgres", "-d", "idp_db").Output()
		if strings.TrimSpace(string(checkOut)) == "1" {
			continue
		}
		fmt.Printf("[MIGRATE] Applying %s...\n", rel)
		sqlBytes, readErr := os.ReadFile(file)
		if readErr != nil {
			return readErr
		}
		if err := execSQLInPod(string(sqlBytes)); err != nil {
			return err
		}
		_ = execSQLInPod(fmt.Sprintf("INSERT INTO platform.schema_migrations (filename) VALUES ('%s') ON CONFLICT (filename) DO NOTHING;", rel))
	}
	return nil
}

func execSQLInPod(sqlText string) error {
	cmd := exec.Command("kubectl", "exec", "-i", "-n", "dev", "postgres-0", "--", "psql", "-v", "ON_ERROR_STOP=1", "-U", "postgres", "-d", "idp_db")
	cmd.Stdin = strings.NewReader(sqlText)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("psql error: %v (%s)", err, stderr.String())
	}
	return nil
}

func runStreamed(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func runStreamedInDir(dir string, name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func printInstallSummary() {
	fmt.Println("[SUCCESS] Internal Developer Platform installed.")
	fmt.Printf("  Platform API     : %s\n", apiURL())
	fmt.Printf("  Developer Portal : %s\n", portalURL())
	fmt.Println("  Grafana          : http://127.0.0.1:3000")
	fmt.Println("  ArgoCD           : https://127.0.0.1:8085")
}

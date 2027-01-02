/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IDP ZERO-CLONE CLUSTER INSTALLER

 1. Role:
    - Provisions Kind cluster, addons, prebuilt platform images, embedded Kustomize dev
    overlay, and embedded per-feature PostgreSQL migrations from a standalone binary.
 2. Invariants:
    - Zero repository clone or local build fallback required; zero inline comments below header.
*/
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	idpassets "internal-developer-platform"
	"internal-developer-platform/src/infra/observability/instrument"
)

const (
	platformAPIImage     = "ghcr.io/scaibu/platform-api:latest"
	developerPortalImage = "ghcr.io/scaibu/developer-portal:latest"
)

const (
	platformNamespace           = "dev"
	argoCDNamespace             = "argocd"
	argoCDApplicationName       = "internal-developer-platform-dev"
	grafanaDashboardsConfigMap  = "grafana-dashboards"
	grafanaDatasourcesConfigMap = "grafana-datasources"
	grafanaDashboardsDir        = "deploy/k8s/base/observability/grafana/dashboards"
	grafanaKustomizationPath    = "deploy/k8s/base/observability/grafana/kustomization.yaml"
	dashboardFileSuffix         = ".json"
	argoCDProjectManifest       = "platform.project.yaml"
	argoCDApplicationManifest   = "app.dev.yaml"
)

type namedInstallStep struct {
	name string
	run  func() error
}

func installClusterStack(ctx context.Context, force bool) error {
	tmpRoot, err := extractEmbeddedDeployTree()
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(tmpRoot) }()
	for _, st := range buildInstallSteps(tmpRoot, force) {
		if stepErr := instrument.Span(ctx, "idp-cli.install."+st.name, func(_ context.Context) error { return st.run() }); stepErr != nil {
			return stepErr
		}
	}
	printInstallSummary()
	return nil
}

func buildInstallSteps(tmpRoot string, force bool) []namedInstallStep {
	return []namedInstallStep{
		{name: "ensure_kind", run: ensureKindCluster},
		{name: "addons", run: func() error { return installClusterAddons(force) }},
		{name: "load_images", run: pullAndLoadPlatformImages},
		{name: "manifests", run: func() error { return applyPlatformManifests(tmpRoot) }},
		{name: "postgres_health", run: func() error { return ensurePostgresHealthy(tmpRoot) }},
		{name: "migrations", run: applyDatabaseMigrations},
		{name: "restart_workloads", run: func() error { return restartPlatformWorkloads(force) }},
		{name: "wait_services", run: waitForPlatformServices},
		{name: "verify_integrations", run: verifyPlatformIntegrations},
		{name: "port_forwards", run: startPortForwards},
	}
}

func extractEmbeddedDeployTree() (string, error) {
	tmpRoot, err := os.MkdirTemp("", "idp-manifests-*")
	if err != nil {
		return "", err
	}
	err = fs.WalkDir(idpassets.Assets, "deploy", func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		target := filepath.Join(tmpRoot, path)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, readErr := idpassets.Assets.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		return os.WriteFile(target, data, 0o644)
	})
	if err != nil {
		_ = os.RemoveAll(tmpRoot)
		return "", err
	}
	return tmpRoot, nil
}

func ensureKindCluster() error {
	a := newAsker()
	choice := askClusterChoice(a)
	fmt.Printf("\nThis creates or starts the cluster '%s', downloads and installs the platform and the parts you chose,\nupdates its database and starts it. A platform already running there is restarted.\n", choice.name)
	if answer := a.ask("Continue? [y/n]", "y"); strings.HasPrefix(strings.ToLower(answer), "n") {
		return fmt.Errorf("install cancelled; nothing was installed")
	}
	if kindClusterExists(choice.name) {
		startExistingKindCluster(choice.name)
		choice.network, choice.ciliumVersion = savedNetwork(choice.name)
	} else if err := createKindCluster(choice); err != nil {
		return err
	}
	if err := rememberChoice(choice); err != nil {
		return err
	}
	if choice.network == networkCilium {
		if err := installCilium(choice); err != nil {
			return err
		}
	}
	_ = runKubectlStreamed("cluster-info")
	patchCoreDNSForwarder()
	return nil
}

func kindClusterExists(name string) bool {
	out, _ := exec.Command("kind", "get", "clusters").Output()
	for _, line := range strings.Split(string(out), "\n") {
		if strings.TrimSpace(line) == name {
			return true
		}
	}
	return false
}

func startExistingKindCluster(name string) {
	fmt.Printf("[INFO] Kind cluster '%s' exists; ensuring control-plane is running...\n", name)
	_ = exec.Command("docker", "start", name+"-control-plane").Run()
	_ = exec.Command("kind", "export", "kubeconfig", "--name", name).Run()
	_ = waitForClusterControlPlane("kind-" + name)
}

func patchCoreDNSForwarder() {
	cmOut, err := kubectlContextCmd("get", "configmap", "coredns", "-n", "kube-system", "-o", "yaml").Output()
	if err != nil || !strings.Contains(string(cmOut), "forward . /etc/resolv.conf") {
		return
	}
	patched := strings.ReplaceAll(string(cmOut), "forward . /etc/resolv.conf", "forward . 1.1.1.1 8.8.8.8")
	applyCmd := kubectlContextCmd("apply", "-f", "-")
	applyCmd.Stdin = strings.NewReader(patched)
	_ = applyCmd.Run()
	_ = kubectlContextCmd("rollout", "restart", "-n", "kube-system", "deployment/coredns").Run()
}

func installClusterAddons(force bool) error {
	if force || kubectlContextCmd("get", "crd", "externalsecrets.external-secrets.io").Run() != nil {
		fmt.Println("[INFO] Installing External Secrets CRDs...")
		_ = runKubectlStreamed("apply", "-f", "https://raw.githubusercontent.com/external-secrets/external-secrets/v0.9.11/deploy/crds/bundle.yaml", "--server-side", "--force-conflicts")
	}
	for _, addon := range []struct {
		part    string
		install func(bool) error
	}{{partMetrics, ensureMetricsServerAddon}, {partIngress, ensureIngressNginxAddon}, {partArgoCD, ensureArgoCDAddon}} {
		if skipped(addon.part) {
			continue
		}
		if err := addon.install(force); err != nil {
			return err
		}
	}
	return nil
}

func ensureMetricsServerAddon(force bool) error {
	if !force && clusterDeploymentReady("kube-system", "metrics-server") {
		return nil
	}
	fmt.Println("[INFO] Installing metrics-server...")
	if err := runKubectlStreamed("apply", "-f", "https://github.com/kubernetes-sigs/metrics-server/releases/download/v0.9.2/components.yaml", "--server-side", "--force-conflicts"); err != nil {
		return err
	}
	argsOut, _ := kubectlContextCmd("-n", "kube-system", "get", "deployment", "metrics-server", "-o", "jsonpath={.spec.template.spec.containers[0].args}").Output()
	if !strings.Contains(string(argsOut), "--kubelet-insecure-tls") {
		_ = kubectlContextCmd("patch", "deployment", "metrics-server", "-n", "kube-system", "--type=json", "-p=[{\"op\":\"add\",\"path\":\"/spec/template/spec/containers/0/args/-\",\"value\":\"--kubelet-insecure-tls\"}]").Run()
	}
	return runKubectlStreamed("wait", "--for=condition=available", "deployment/metrics-server", "-n", "kube-system", "--timeout=120s")
}

func ensureIngressNginxAddon(force bool) error {
	if !force && clusterDeploymentReady("ingress-nginx", "ingress-nginx-controller") {
		return nil
	}
	fmt.Println("[INFO] Installing ingress-nginx controller...")
	if err := runKubectlStreamed("apply", "-f", "https://raw.githubusercontent.com/kubernetes/ingress-nginx/controller-v1.15.1/deploy/static/provider/kind/deploy.yaml", "--server-side", "--force-conflicts"); err != nil {
		return err
	}
	return runKubectlStreamed("wait", "--namespace", "ingress-nginx", "--for=condition=ready", "pod", "-l", "app.kubernetes.io/component=controller", "--timeout=180s")
}

func ensureArgoCDAddon(force bool) error {
	if !force && clusterDeploymentReady("argocd", "argocd-server") {
		return nil
	}
	fmt.Println("[INFO] Installing ArgoCD control plane...")
	if kubectlContextCmd("get", "ns", "argocd").Run() != nil {
		_ = kubectlContextCmd("create", "namespace", "argocd").Run()
	}
	if err := runKubectlStreamed("apply", "-n", "argocd", "-f", "https://raw.githubusercontent.com/argoproj/argo-cd/v3.6.7/manifests/install.yaml", "--server-side", "--force-conflicts"); err != nil {
		return err
	}
	return runKubectlStreamed("wait", "--for=condition=available", "deployment/argocd-server", "-n", "argocd", "--timeout=300s")
}

func pullAndLoadPlatformImages() error {
	images := []string{platformAPIImage}
	if !skipped(partPortal) {
		images = append(images, developerPortalImage)
	}
	for _, img := range images {
		if exec.Command("docker", "image", "inspect", img).Run() != nil {
			fmt.Printf("[INFO] Pulling %s...\n", img)
			if err := runStreamed("docker", "pull", img); err != nil {
				return err
			}
		}
		if err := importImageIntoCluster(img); err != nil {
			return err
		}
	}
	return nil
}

func applyPlatformManifests(root string) error {
	fmt.Println("[INFO] Applying Kustomize dev overlay...")
	if err := applyArgoCDManifests(root); err != nil {
		return err
	}
	if kubectlContextCmd("get", "ns", "dev").Run() != nil {
		_ = kubectlContextCmd("create", "namespace", "dev").Run()
	}
	if err := applyOverlay(root); err != nil {
		return err
	}
	_ = kubectlContextCmd("delete", "externalsecret", "platform-credentials", "-n", "dev", "--ignore-not-found=true").Run()
	_ = kubectlContextCmd("delete", "clustersecretstore", "gcp-secret-manager", "--ignore-not-found=true").Run()
	return nil
}

func applyArgoCDManifests(root string) error {
	if skipped(partArgoCD) {
		return nil
	}
	if err := runKubectlStreamed("apply", "-f", filepath.Join(root, "deploy", "argocd", "projects", argoCDProjectManifest)); err != nil {
		return fmt.Errorf("apply Argo CD project: %w", err)
	}
	if err := applyArgoCDApplication(filepath.Join(root, "deploy", "argocd", "applications", argoCDApplicationManifest)); err != nil {
		return fmt.Errorf("apply Argo CD application: %w", err)
	}
	return nil
}

// Automatic sync installs everything in Git, so it is turned off when a part was skipped.
func applyArgoCDApplication(path string) error {
	if !skipped(partPortal) && !skipped(partMonitoring) && !skipped(partScanner) {
		return runKubectlStreamed("apply", "-f", path)
	}
	manifest, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	manual, err := withoutAutomatedSync(manifest)
	if err != nil {
		return err
	}
	fmt.Println("[INFO] Argo CD automatic sync is off, so the skipped parts stay out.")
	cmd := kubectlContextCmd("apply", "-f", "-")
	cmd.Stdin, cmd.Stdout, cmd.Stderr = bytes.NewReader(manual), os.Stdout, os.Stderr
	return cmd.Run()
}

func restartPlatformWorkloads(force bool) error {
	for _, dep := range []string{"platform-api", "developer-portal"} {
		if !skipped(dep) && (force || !clusterDeploymentReady("dev", dep)) {
			_ = kubectlContextCmd("rollout", "restart", "deployment/"+dep, "-n", "dev").Run()
		}
	}
	return nil
}

func ensurePostgresHealthy(tmpRoot string) error {
	phaseOut, err := kubectlContextCmd("get", "pod", "postgres-0", "-n", "dev", "-o", "jsonpath={.status.phase}").Output()
	phase := strings.TrimSpace(string(phaseOut))
	reasonOut, _ := kubectlContextCmd("get", "pod", "postgres-0", "-n", "dev", "-o", "jsonpath={.status.containerStatuses[0].state.waiting.reason}").Output()
	reason := strings.TrimSpace(string(reasonOut))

	corrupted := err != nil || phase == "Failed" || phase == "Unknown" || reason == "CrashLoopBackOff" || reason == "Error" || reason == "ImagePullBackOff"
	if corrupted {
		fmt.Printf("[WARN] PostgreSQL pod postgres-0 is missing or unhealthy (phase=%q reason=%q); repairing...\n", phase, reason)
		_ = kubectlContextCmd("delete", "pod", "postgres-0", "-n", "dev", "--ignore-not-found=true").Run()
		if applyErr := applyPlatformManifests(tmpRoot); applyErr != nil {
			return applyErr
		}
	}
	return kubectlContextCmd("wait", "--for=condition=ready", "pod", "-l", "app.kubernetes.io/name=postgres", "-n", "dev", "--timeout=300s").Run()
}

func ensureDatabaseExists() error {
	out, err := kubectlContextCmd("exec", "-n", "dev", "postgres-0", "--", "psql", "-U", "postgres", "-tAc", queryDatabaseExists).Output()
	if err != nil || strings.TrimSpace(string(out)) != "1" {
		fmt.Println("[WARN] Database 'idp_db' missing in postgres-0; creating...")
		if createErr := kubectlContextCmd("exec", "-n", "dev", "postgres-0", "--", "psql", "-U", "postgres", "-c", queryCreateDatabase).Run(); createErr != nil {
			return fmt.Errorf("failed to create idp_db: %w", createErr)
		}
	}
	return nil
}

func waitForPlatformServices() error {
	fmt.Println("[INFO] Waiting for cluster services in namespaces 'dev' and 'argocd'...")
	checks := []struct {
		part string
		args []string
	}{
		{"", []string{"wait", "--for=condition=ready", "pod", "-l", "app.kubernetes.io/name=postgres", "-n", "dev", "--timeout=300s"}},
		{"", []string{"wait", "--for=condition=ready", "pod", "-l", "app.kubernetes.io/name=redis", "-n", "dev", "--timeout=300s"}},
		{"", []string{"rollout", "status", "deployment/platform-api", "-n", "dev", "--timeout=300s"}},
		{partPortal, []string{"rollout", "status", "deployment/developer-portal", "-n", "dev", "--timeout=300s"}},
		{partMonitoring, []string{"rollout", "status", "deployment/grafana", "-n", "dev", "--timeout=180s"}},
		{partArgoCD, []string{"rollout", "status", "deployment/argocd-server", "-n", "argocd", "--timeout=180s"}},
	}
	for _, check := range checks {
		if skipped(check.part) {
			continue
		}
		if err := runKubectlStreamed(check.args...); err != nil {
			return err
		}
	}
	return nil
}

func embeddedDashboardFiles() ([]string, error) {
	entries, err := fs.ReadDir(idpassets.Assets, grafanaDashboardsDir)
	if err != nil {
		return nil, fmt.Errorf("read embedded dashboards: %w", err)
	}
	var files []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), dashboardFileSuffix) {
			files = append(files, e.Name())
		}
	}
	return files, nil
}

func liveConfigMapKeys(namespace, name string) (map[string]bool, error) {
	out, err := kubectlContextCmd("get", "configmap", name, "-n", namespace, "-o", "json").Output()
	if err != nil {
		return nil, fmt.Errorf("configmap %s/%s not found: %w", namespace, name, err)
	}
	var cm struct {
		Data map[string]string `json:"data"`
	}
	if err := json.Unmarshal(out, &cm); err != nil {
		return nil, fmt.Errorf("parse configmap %s/%s: %w", namespace, name, err)
	}
	keys := make(map[string]bool, len(cm.Data))
	for k := range cm.Data {
		keys[k] = true
	}
	return keys, nil
}

func verifyPlatformIntegrations() error {
	if !skipped(partMonitoring) {
		if err := verifyDashboards(); err != nil {
			return err
		}
	}
	if !skipped(partArgoCD) && kubectlContextCmd("get", "application", argoCDApplicationName, "-n", argoCDNamespace).Run() != nil {
		return fmt.Errorf("argo cd application %s/%s is missing", argoCDNamespace, argoCDApplicationName)
	}
	return nil
}

func verifyDashboards() error {
	expected, err := embeddedDashboardFiles()
	if err != nil {
		return err
	}
	live, err := liveConfigMapKeys(platformNamespace, grafanaDashboardsConfigMap)
	if err != nil {
		return err
	}
	var missing []string
	for _, f := range expected {
		if !live[f] {
			missing = append(missing, f)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("grafana dashboards not provisioned: %s (list them in %s)", strings.Join(missing, ", "), grafanaKustomizationPath)
	}
	if _, err := liveConfigMapKeys(platformNamespace, grafanaDatasourcesConfigMap); err != nil {
		return err
	}
	fmt.Printf("[INFO] Verified %d Grafana dashboards and datasources.\n", len(expected))
	return nil
}

func execSQLInPod(sqlText string) error {
	cmd := kubectlContextCmd("exec", "-i", "-n", "dev", "postgres-0", "--", "psql", "-v", "ON_ERROR_STOP=1", "-U", "postgres", "-d", "idp_db")
	cmd.Stdin = strings.NewReader(sqlText)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("psql error: %v (%s)", err, stderr.String())
	}
	return nil
}

func runKubectlStreamed(args ...string) error {
	return runStreamed("kubectl", kubectlWithContextArgs(args...)...)
}

func runStreamed(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func printInstallSummary() {
	fmt.Println("[SUCCESS] Internal Developer Platform installed.")
	fmt.Printf("  Platform API     : %s\n", apiURL())
	if !skipped(partPortal) {
		fmt.Printf("  Developer Portal : %s\n", portalURL())
	}
	if !skipped(partMonitoring) {
		fmt.Println("  Grafana          : http://127.0.0.1:3000")
	}
	if !skipped(partArgoCD) {
		fmt.Println("  ArgoCD           : https://127.0.0.1:8085")
	}
}

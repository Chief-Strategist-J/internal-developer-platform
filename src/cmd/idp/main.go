/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IDP GLOBAL CLI BINARY

 1. Role:
    - Single compiled Go CLI entrypoint exposing install, start, stop, deploy, view, and ai.
    - Communicates directly with the deployment-orchestrator REST API over net/http.
 2. Invariants:
    - Strictly typed request/response structs; zero inline comments below this header.
    - Zero extra commands beyond install, start, stop, deploy, view, and ai.
*/
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/config"
)

type authTokenRequest struct {
	SubjectID  string   `json:"subjectId"`
	TenantID   string   `json:"tenantId"`
	Roles      []string `json:"roles"`
	TTLSeconds int      `json:"ttlSeconds"`
}

type authTokenResponse struct {
	AccessToken string `json:"accessToken"`
	Data        struct {
		AccessToken string `json:"accessToken"`
	} `json:"data"`
}

type deployRequest struct {
	TenantID        string `json:"tenant_id"`
	ServiceName     string `json:"service_name"`
	Namespace       string `json:"namespace"`
	Environment     string `json:"environment"`
	ImageRepository string `json:"image_repository"`
	ImageDigest     string `json:"image_digest"`
	Port            int    `json:"port"`
	Replicas        int    `json:"replicas"`
	Strategy        string `json:"strategy"`
	Wait            bool   `json:"wait"`
}

type stageResult struct {
	Stage      string `json:"stage"`
	Status     string `json:"status"`
	Message    string `json:"message"`
	DurationMs int64  `json:"duration_ms"`
}

type deployRun struct {
	ID            string        `json:"id"`
	ServiceName   string        `json:"service_name"`
	Environment   string        `json:"environment"`
	Status        string        `json:"status"`
	EndpointURL   string        `json:"endpoint_url"`
	FailureReason string        `json:"failure_reason"`
	Stages        []stageResult `json:"stages"`
}

type deployResponse struct {
	Success    bool      `json:"success"`
	StatusCode int       `json:"statusCode"`
	Data       deployRun `json:"data"`
	Error      string    `json:"error"`
}

type forwardTarget struct {
	Name       string
	Resource   string
	Namespace  string
	LocalPort  string
	RemotePort string
}

var clusterForwardTargets = []forwardTarget{
	{Name: "platform-api", Resource: "svc/platform-api", Namespace: "dev", LocalPort: "8080", RemotePort: "8080"},
	{Name: "developer-portal", Resource: "svc/developer-portal", Namespace: "dev", LocalPort: "7007", RemotePort: "7007"},
	{Name: "grafana", Resource: "svc/grafana", Namespace: "dev", LocalPort: "3000", RemotePort: "3000"},
	{Name: "otel-collector", Resource: "svc/otel-collector", Namespace: "dev", LocalPort: "4318", RemotePort: "4318"},
	{Name: "tempo", Resource: "svc/tempo", Namespace: "dev", LocalPort: "3200", RemotePort: "3200"},
	{Name: "argocd", Resource: "svc/argocd-server", Namespace: "argocd", LocalPort: "8085", RemotePort: "443"},
	{Name: "postgres", Resource: "svc/postgres", Namespace: "dev", LocalPort: "5432", RemotePort: "5432"},
	{Name: "redis", Resource: "svc/redis", Namespace: "dev", LocalPort: "6379", RemotePort: "6379"},
}

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(0)
	}
	sub := os.Args[1]
	if sub == "-h" || sub == "--help" || sub == "help" {
		printUsage()
		os.Exit(0)
	}
	if err := dispatchCommand(sub, os.Args[2:]); err != nil {
		fmt.Fprintf(os.Stderr, "[ERROR] %v\n", err)
		os.Exit(1)
	}
}

func dispatchCommand(sub string, args []string) error {
	switch sub {
	case "install":
		return runInstallWithArgs(os.Args[2:])
	case "start":
		return runStart()
	case "stop":
		return runStop()
	case "deploy":
		return runDeploy(args)
	case "view":
		return runView()
	case "ai":
		fmt.Println("idp ai is reserved for future terminal chat integration.")
		return nil
	default:
		printUsage()
		return fmt.Errorf("unknown command: %s", sub)
	}
}

func printUsage() {
	fmt.Print(`Usage: idp <command> [args]

Commands:
  install                     Install dependencies, cluster, platform stack, and port-forwards
  start                       Start the Kubernetes cluster and port-forwards
  stop                        Stop port-forwards and the Kubernetes cluster
  deploy <dir-or-image>       Build/load Dockerfile or image and deploy via orchestrator
  view                        Open the Developer Portal frontend in your browser
  ai                          Reserved for future terminal chat integration
`)
}

func clusterName() string {
	return config.LoadCLISettings().ClusterName
}

func apiURL() string {
	return config.LoadCLISettings().APIURL
}

func portalURL() string {
	return config.LoadCLISettings().PortalURL
}

func bootstrapSecret() string {
	return config.LoadCLISettings().BootstrapSecret
}

func runDir() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "share", "idp-platform")
}

func ensureBinaryInstalled(bin string, downloadURL string) error {
	if _, err := exec.LookPath(bin); err == nil {
		return nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	localBin := filepath.Join(home, ".local", "bin")
	if err := os.MkdirAll(localBin, 0o755); err != nil {
		return err
	}
	target := filepath.Join(localBin, bin)
	fmt.Printf("[INFO] Downloading %s...\n", bin)
	cmd := exec.Command("curl", "-fsSL", "-o", target, downloadURL)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return err
	}
	return os.Chmod(target, 0o755)
}

func runInstall() error {
	if _, err := exec.LookPath("docker"); err != nil {
		return errors.New("docker is required but not installed")
	}
	arch := "amd64"
	if runtime.GOARCH == "arm64" {
		arch = "arm64"
	}
	if err := ensureBinaryInstalled("kubectl", fmt.Sprintf("https://dl.k8s.io/release/v1.30.0/bin/linux/%s/kubectl", arch)); err != nil {
		return err
	}
	if err := ensureBinaryInstalled("kind", fmt.Sprintf("https://kind.sigs.k8s.io/dl/v0.24.0/kind-linux-%s", arch)); err != nil {
		return err
	}
	return installClusterStack()
}

func waitForClusterControlPlane(ctxName string) bool {
	for i := 0; i < 30; i++ {
		if exec.Command("kubectl", "cluster-info", "--context", ctxName).Run() == nil {
			return true
		}
		time.Sleep(2 * time.Second)
	}
	return false
}

func runStart() error {
	container := clusterName() + "-control-plane"
	fmt.Printf("[INFO] Starting %s...\n", container)
	_ = exec.Command("docker", "start", container).Run()
	_ = exec.Command("kind", "export", "kubeconfig", "--name", clusterName()).Run()
	if !waitForClusterControlPlane("kind-" + clusterName()) {
		return errors.New("kubernetes cluster did not become ready")
	}
	if err := exec.Command("kubectl", "wait", "--for=condition=available", "deployment/platform-api", "-n", "dev", "--timeout=120s").Run(); err != nil {
		return fmt.Errorf("platform-api not ready: %w", err)
	}
	_ = exec.Command("kubectl", "wait", "--for=condition=available", "deployment/developer-portal", "-n", "dev", "--timeout=60s").Run()
	if err := startPortForwards(); err != nil {
		return err
	}
	fmt.Printf("[SUCCESS] IDP started. API: %s | Portal: %s\n", apiURL(), portalURL())
	return nil
}

func runStop() error {
	stopPortForwards()
	container := clusterName() + "-control-plane"
	fmt.Printf("[INFO] Stopping %s...\n", container)
	_ = exec.Command("docker", "stop", container).Run()
	fmt.Println("[SUCCESS] IDP stopped.")
	return nil
}

func portOpen(port string) bool {
	conn, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", port), 300*time.Millisecond)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

func waitForPortOpen(port string, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if portOpen(port) {
			return true
		}
		time.Sleep(150 * time.Millisecond)
	}
	return false
}

func startPortForwards() error {
	pidsDir := filepath.Join(runDir(), "pids")
	logsDir := filepath.Join(runDir(), "logs")
	if err := os.MkdirAll(pidsDir, 0o755); err != nil {
		return err
	}
	if err := os.MkdirAll(logsDir, 0o755); err != nil {
		return err
	}
	for _, t := range clusterForwardTargets {
		if err := startSinglePortForward(t, pidsDir, logsDir); err != nil {
			return err
		}
	}
	return nil
}

func startSinglePortForward(t forwardTarget, pidsDir string, logsDir string) error {
	if portOpen(t.LocalPort) {
		return nil
	}
	pid, err := launchPortForwardProcess(t, filepath.Join(logsDir, t.Name+".log"))
	if err != nil {
		return err
	}
	_ = os.WriteFile(filepath.Join(pidsDir, t.Name+".pid"), []byte(strconv.Itoa(pid)), 0o644)
	if waitForPortOpen(t.LocalPort, 3*time.Second) {
		return nil
	}
	if t.Name == "postgres" || t.Name == "platform-api" {
		return fmt.Errorf("port-forward for %s (%s:%s) failed to listen on 127.0.0.1:%s", t.Name, t.Resource, t.RemotePort, t.LocalPort)
	}
	fmt.Printf("[WARN] port-forward for %s did not bind 127.0.0.1:%s within 3s\n", t.Name, t.LocalPort)
	return nil
}

func launchPortForwardProcess(t forwardTarget, logPath string) (int, error) {
	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return 0, err
	}
	cmd := exec.Command("kubectl", "port-forward", t.Resource, "-n", t.Namespace, "--address", "0.0.0.0", t.LocalPort+":"+t.RemotePort)
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		_ = logFile.Close()
		return 0, err
	}
	_ = logFile.Close()
	return cmd.Process.Pid, nil
}

func stopPortForwards() {
	pidsDir := filepath.Join(runDir(), "pids")
	entries, err := os.ReadDir(pidsDir)
	if err == nil {
		for _, entry := range entries {
			if !strings.HasSuffix(entry.Name(), ".pid") {
				continue
			}
			pidBytes, readErr := os.ReadFile(filepath.Join(pidsDir, entry.Name()))
			if readErr == nil {
				if pid, convErr := strconv.Atoi(strings.TrimSpace(string(pidBytes))); convErr == nil && pid > 0 {
					_ = syscall.Kill(pid, syscall.SIGTERM)
				}
			}
			_ = os.Remove(filepath.Join(pidsDir, entry.Name()))
		}
	}
	_ = exec.Command("pkill", "-f", "kubectl port-forward").Run()
}

func ensureAPIReachable() error {
	client := resilience.NewHTTPClient(resilience.HTTPClientConfig{Timeout: 2 * time.Second})
	if resp, err := client.Get(apiURL() + "/healthz"); err == nil {
		_ = resp.Body.Close()
		if resp.StatusCode == http.StatusOK {
			return nil
		}
	}
	if err := startPortForwards(); err != nil {
		return err
	}
	for i := 0; i < 20; i++ {
		if resp, err := client.Get(apiURL() + "/healthz"); err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return nil
			}
		}
		time.Sleep(500 * time.Millisecond)
	}
	return fmt.Errorf("platform-api not reachable at %s; run 'idp start' or 'idp install'", apiURL())
}

func isDockerContainerRunning(container string) bool {
	out, err := exec.Command("docker", "ps", "--format", "{{.Names}}").Output()
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(out), "\n") {
		if strings.TrimSpace(line) == container {
			return true
		}
	}
	return false
}

func importImageIntoCluster(imageRef string) error {
	container := clusterName() + "-control-plane"
	if !isDockerContainerRunning(container) {
		return nil
	}
	fmt.Printf("[INFO] Loading image %s into %s...\n", imageRef, clusterName())
	saveCmd := exec.Command("docker", "save", imageRef)
	importCmd := exec.Command("docker", "exec", "-i", container, "ctr", "--namespace=k8s.io", "images", "import", "-")
	pipe, err := saveCmd.StdoutPipe()
	if err != nil {
		return err
	}
	importCmd.Stdin = pipe
	var stderr bytes.Buffer
	importCmd.Stderr = &stderr
	if err := saveCmd.Start(); err != nil {
		return err
	}
	if err := importCmd.Run(); err != nil {
		return fmt.Errorf("ctr import failed: %v (%s)", err, stderr.String())
	}
	return saveCmd.Wait()
}

func splitDeployTarget(args []string) (string, []string) {
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		return args[0], args[1:]
	}
	return ".", args
}

func parseDeployArgs(args []string) (string, deployRequest, error) {
	target, flagArgs := splitDeployTarget(args)
	fs := flag.NewFlagSet("deploy", flag.ContinueOnError)
	req := deployRequest{Wait: true}
	fs.StringVar(&req.ServiceName, "name", "", "Service name")
	fs.StringVar(&req.Environment, "env", "staging", "Target environment")
	fs.StringVar(&req.Namespace, "namespace", "", "Target namespace")
	fs.StringVar(&req.TenantID, "tenant", "default", "Tenant ID")
	fs.IntVar(&req.Port, "port", 8080, "Container port")
	fs.IntVar(&req.Replicas, "replicas", 1, "Replica count")
	fs.StringVar(&req.Strategy, "strategy", "rolling", "Deployment strategy")
	if err := fs.Parse(flagArgs); err != nil {
		return "", deployRequest{}, err
	}
	if req.Namespace == "" {
		req.Namespace = req.Environment
	}
	return target, req, nil
}

func printDeploySummary(run deployRun) {
	fmt.Printf("[SUCCESS] Run: %s | Status: %s | URL: %s\n", run.ID, run.Status, run.EndpointURL)
	for _, st := range run.Stages {
		fmt.Printf("  - %-32s %-8s (%dms) %s\n", st.Stage, st.Status, st.DurationMs, st.Message)
	}
}

func runDeploy(args []string) error {
	target, payload, err := parseDeployArgs(args)
	if err != nil {
		return err
	}
	imageRepo, imageDigest, resolvedName, err := prepareImage(target, payload.ServiceName)
	if err != nil {
		return err
	}
	payload.ServiceName = resolvedName
	payload.ImageRepository = imageRepo
	payload.ImageDigest = imageDigest
	if err := ensureAPIReachable(); err != nil {
		return err
	}
	token, err := fetchAuthToken(payload.TenantID)
	if err != nil {
		return err
	}
	run, err := submitDeployment(token, payload)
	if err != nil {
		return err
	}
	printDeploySummary(run)
	return nil
}

func sanitizeName(raw string) string {
	clean := strings.ToLower(strings.TrimSpace(raw))
	clean = strings.ReplaceAll(clean, "_", "-")
	return clean
}

func inspectAndImportImage(imageRef string) (string, error) {
	digestOut, err := exec.Command("docker", "image", "inspect", imageRef, "--format", "{{.Id}}").Output()
	if err != nil {
		return "", err
	}
	if err := importImageIntoCluster(imageRef); err != nil {
		return "", err
	}
	return strings.TrimSpace(string(digestOut)), nil
}

func prepareImageFromDir(target string, explicitName string) (string, string, string, error) {
	dockerfile := filepath.Join(target, "Dockerfile")
	if _, dfErr := os.Stat(dockerfile); dfErr != nil {
		return "", "", "", fmt.Errorf("directory %s does not contain a Dockerfile", target)
	}
	absDir, _ := filepath.Abs(target)
	name := sanitizeName(explicitName)
	if name == "" {
		name = sanitizeName(filepath.Base(absDir))
	}
	imageRepo := name + ":latest"
	fmt.Printf("[INFO] Building %s from %s...\n", imageRepo, absDir)
	if err := runStreamed("docker", "build", "-t", imageRepo, absDir); err != nil {
		return "", "", "", err
	}
	digest, err := inspectAndImportImage(imageRepo)
	if err != nil {
		return "", "", "", err
	}
	return imageRepo, digest, name, nil
}

func resolveImageServiceName(target string, explicitName string) string {
	name := sanitizeName(explicitName)
	if name != "" {
		return name
	}
	parts := strings.Split(target, "/")
	base := parts[len(parts)-1]
	base = strings.Split(base, "@")[0]
	base = strings.Split(base, ":")[0]
	return sanitizeName(base)
}

func preparePrebuiltImage(target string, explicitName string) (string, string, string, error) {
	name := resolveImageServiceName(target, explicitName)
	if strings.Contains(target, "@sha256:") {
		idx := strings.Index(target, "@sha256:")
		return target[:idx], target[idx+1:], name, nil
	}
	if err := exec.Command("docker", "image", "inspect", target).Run(); err != nil {
		fmt.Printf("[INFO] Pulling %s...\n", target)
		if pullErr := runStreamed("docker", "pull", target); pullErr != nil {
			return "", "", "", pullErr
		}
	}
	digest, err := inspectAndImportImage(target)
	if err != nil {
		return "", "", "", err
	}
	return target, digest, name, nil
}

func prepareImage(target string, explicitName string) (string, string, string, error) {
	info, statErr := os.Stat(target)
	if statErr == nil && info.IsDir() {
		return prepareImageFromDir(target, explicitName)
	}
	return preparePrebuiltImage(target, explicitName)
}

func buildAuthTokenRequest(tenantID string) (*http.Request, error) {
	bodyBytes, _ := json.Marshal(authTokenRequest{
		SubjectID:  "idp-cli",
		TenantID:   tenantID,
		Roles:      []string{"PlatformAdmin"},
		TTLSeconds: 300,
	})
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, apiURL()+"/api/v1/auth/token", bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Bootstrap-Secret", bootstrapSecret())
	return req, nil
}

func parseAuthTokenResponse(raw []byte) (string, error) {
	var parsed authTokenResponse
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return "", fmt.Errorf("invalid auth response: %s", string(raw))
	}
	token := parsed.Data.AccessToken
	if token == "" {
		token = parsed.AccessToken
	}
	if token == "" {
		return "", fmt.Errorf("missing accessToken in auth response: %s", string(raw))
	}
	return token, nil
}

func fetchAuthToken(tenantID string) (string, error) {
	req, err := buildAuthTokenRequest(tenantID)
	if err != nil {
		return "", err
	}
	client := resilience.NewHTTPClient(resilience.HTTPClientConfig{Timeout: 10 * time.Second})
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return "", fmt.Errorf("auth token error (%d): %s", resp.StatusCode, string(raw))
	}
	return parseAuthTokenResponse(raw)
}

func submitDeployment(token string, payload deployRequest) (deployRun, error) {
	bodyBytes, _ := json.Marshal(payload)
	client := resilience.NewHTTPClient(resilience.HTTPClientConfig{Timeout: 5 * time.Minute})
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, apiURL()+"/api/v1/deployments", bytes.NewReader(bodyBytes))
	if err != nil {
		return deployRun{}, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Tenant-Id", payload.TenantID)
	req.Header.Set("Idempotency-Key", fmt.Sprintf("idp-%s-%d", payload.ServiceName, time.Now().UnixNano()))

	fmt.Printf("[INFO] Deploying %s (%s) to %s...\n", payload.ServiceName, payload.ImageRepository, payload.Environment)
	resp, err := client.Do(req)
	if err != nil {
		return deployRun{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	raw, _ := io.ReadAll(resp.Body)
	var parsed deployResponse
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return deployRun{}, fmt.Errorf("decode deploy response (%d): %s", resp.StatusCode, string(raw))
	}
	if resp.StatusCode >= 300 || !parsed.Success {
		return parsed.Data, fmt.Errorf("deployment failed (%d): %s", resp.StatusCode, parsed.Error)
	}
	return parsed.Data, nil
}

func runView() error {
	if err := startPortForwards(); err != nil {
		return err
	}
	url := portalURL()
	fmt.Printf("[SUCCESS] Developer Portal: %s\n", url)
	if _, err := exec.LookPath("xdg-open"); err == nil {
		_ = exec.Command("xdg-open", url).Start()
	} else if _, err := exec.LookPath("open"); err == nil {
		_ = exec.Command("open", url).Start()
	}
	return nil
}

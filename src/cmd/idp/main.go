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

	var err error
	switch sub {
	case "install":
		err = runInstall()
	case "start":
		err = runStart()
	case "stop":
		err = runStop()
	case "deploy":
		err = runDeploy(os.Args[2:])
	case "view":
		err = runView()
	case "ai":
		fmt.Println("idp ai is reserved for future terminal chat integration.")
	default:
		printUsage()
		err = fmt.Errorf("unknown command: %s", sub)
	}

	if err != nil {
		fmt.Fprintf(os.Stderr, "[ERROR] %v\n", err)
		os.Exit(1)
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

func envOrDefault(key string, fallback string) string {
	val := strings.TrimSpace(os.Getenv(key))
	if val == "" {
		return fallback
	}
	return val
}

func clusterName() string {
	return envOrDefault("IDP_CLUSTER_NAME", "idp-cluster")
}

func apiURL() string {
	return envOrDefault("IDP_API_URL", "http://127.0.0.1:8080")
}

func portalURL() string {
	return envOrDefault("IDP_PORTAL_URL", "http://127.0.0.1:7007")
}

func bootstrapSecret() string {
	return envOrDefault("RBAC_BOOTSTRAP_SECRET", "platform-dev-bootstrap-secret-32bytes")
}

func runDir() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "share", "idp-platform")
}

func resolveIDPRoot() (string, error) {
	if envRoot := strings.TrimSpace(os.Getenv("IDP_HOME")); envRoot != "" {
		return envRoot, nil
	}
	cwd, err := os.Getwd()
	if err == nil {
		candidate := cwd
		for i := 0; i < 6; i++ {
			if _, statErr := os.Stat(filepath.Join(candidate, "deploy", "k8s", "overlays", "dev", "kustomization.yaml")); statErr == nil {
				return candidate, nil
			}
			parent := filepath.Dir(candidate)
			if parent == candidate {
				break
			}
			candidate = parent
		}
	}
	exe, err := os.Executable()
	if err == nil {
		if resolved, evalErr := filepath.EvalSymlinks(exe); evalErr == nil {
			exe = resolved
		}
		candidate := filepath.Dir(exe)
		for i := 0; i < 6; i++ {
			if _, statErr := os.Stat(filepath.Join(candidate, "deploy", "k8s", "overlays", "dev", "kustomization.yaml")); statErr == nil {
				return candidate, nil
			}
			candidate = filepath.Dir(candidate)
		}
	}
	return "", errors.New("IDP_HOME not set and repository root not found")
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
	root, err := resolveIDPRoot()
	if err != nil {
		return err
	}
	return installClusterStack(root)
}

func runStart() error {
	container := clusterName() + "-control-plane"
	fmt.Printf("[INFO] Starting %s...\n", container)
	_ = exec.Command("docker", "start", container).Run()

	ctxName := "kind-" + clusterName()
	ready := false
	for i := 0; i < 30; i++ {
		if err := exec.Command("kubectl", "cluster-info", "--context", ctxName).Run(); err == nil {
			ready = true
			break
		}
		time.Sleep(2 * time.Second)
	}
	if !ready {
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
		if portOpen(t.LocalPort) {
			continue
		}
		logFile, err := os.OpenFile(filepath.Join(logsDir, t.Name+".log"), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err != nil {
			return err
		}
		cmd := exec.Command("kubectl", "port-forward", t.Resource, "-n", t.Namespace, "--address", "0.0.0.0", t.LocalPort+":"+t.RemotePort)
		cmd.Stdout = logFile
		cmd.Stderr = logFile
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
		if err := cmd.Start(); err != nil {
			_ = logFile.Close()
			return err
		}
		_ = logFile.Close()
		_ = os.WriteFile(filepath.Join(pidsDir, t.Name+".pid"), []byte(strconv.Itoa(cmd.Process.Pid)), 0o644)
	}
	return nil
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
	client := &http.Client{Timeout: 2 * time.Second}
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

func importImageIntoCluster(imageRef string) error {
	container := clusterName() + "-control-plane"
	out, err := exec.Command("docker", "ps", "--format", "{{.Names}}").Output()
	if err != nil {
		return nil
	}
	running := false
	for _, line := range strings.Split(string(out), "\n") {
		if strings.TrimSpace(line) == container {
			running = true
			break
		}
	}
	if !running {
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

func runDeploy(args []string) error {
	target := "."
	flagArgs := args
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		target = args[0]
		flagArgs = args[1:]
	}

	fs := flag.NewFlagSet("deploy", flag.ContinueOnError)
	serviceName := fs.String("name", "", "Service name")
	environment := fs.String("env", "staging", "Target environment")
	namespace := fs.String("namespace", "", "Target namespace")
	tenantID := fs.String("tenant", "default", "Tenant ID")
	port := fs.Int("port", 8080, "Container port")
	replicas := fs.Int("replicas", 1, "Replica count")
	strategy := fs.String("strategy", "rolling", "Deployment strategy")
	if err := fs.Parse(flagArgs); err != nil {
		return err
	}

	imageRepo, imageDigest, resolvedName, err := prepareImage(target, *serviceName)
	if err != nil {
		return err
	}
	ns := *namespace
	if ns == "" {
		ns = *environment
	}

	if err := ensureAPIReachable(); err != nil {
		return err
	}

	token, err := fetchAuthToken(*tenantID)
	if err != nil {
		return err
	}

	payload := deployRequest{
		TenantID:        *tenantID,
		ServiceName:     resolvedName,
		Namespace:       ns,
		Environment:     *environment,
		ImageRepository: imageRepo,
		ImageDigest:     imageDigest,
		Port:            *port,
		Replicas:        *replicas,
		Strategy:        *strategy,
		Wait:            true,
	}

	run, err := submitDeployment(token, payload)
	if err != nil {
		return err
	}

	fmt.Printf("[SUCCESS] Run: %s | Status: %s | URL: %s\n", run.ID, run.Status, run.EndpointURL)
	for _, st := range run.Stages {
		fmt.Printf("  - %-32s %-8s (%dms) %s\n", st.Stage, st.Status, st.DurationMs, st.Message)
	}
	return nil
}

func sanitizeName(raw string) string {
	clean := strings.ToLower(strings.TrimSpace(raw))
	clean = strings.ReplaceAll(clean, "_", "-")
	return clean
}

func prepareImage(target string, explicitName string) (string, string, string, error) {
	info, statErr := os.Stat(target)
	if statErr == nil && info.IsDir() {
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
		buildCmd := exec.Command("docker", "build", "-t", imageRepo, absDir)
		buildCmd.Stdout = os.Stdout
		buildCmd.Stderr = os.Stderr
		if err := buildCmd.Run(); err != nil {
			return "", "", "", err
		}
		digestOut, err := exec.Command("docker", "image", "inspect", imageRepo, "--format", "{{.Id}}").Output()
		if err != nil {
			return "", "", "", err
		}
		if err := importImageIntoCluster(imageRepo); err != nil {
			return "", "", "", err
		}
		return imageRepo, strings.TrimSpace(string(digestOut)), name, nil
	}

	name := sanitizeName(explicitName)
	if name == "" {
		parts := strings.Split(target, "/")
		base := parts[len(parts)-1]
		base = strings.Split(base, "@")[0]
		base = strings.Split(base, ":")[0]
		name = sanitizeName(base)
	}
	if strings.Contains(target, "@sha256:") {
		idx := strings.Index(target, "@sha256:")
		return target[:idx], target[idx+1:], name, nil
	}
	if err := exec.Command("docker", "image", "inspect", target).Run(); err != nil {
		fmt.Printf("[INFO] Pulling %s...\n", target)
		pullCmd := exec.Command("docker", "pull", target)
		pullCmd.Stdout = os.Stdout
		pullCmd.Stderr = os.Stderr
		if pullErr := pullCmd.Run(); pullErr != nil {
			return "", "", "", pullErr
		}
	}
	digestOut, err := exec.Command("docker", "image", "inspect", target, "--format", "{{.Id}}").Output()
	if err != nil {
		return "", "", "", err
	}
	if err := importImageIntoCluster(target); err != nil {
		return "", "", "", err
	}
	return target, strings.TrimSpace(string(digestOut)), name, nil
}

func fetchAuthToken(tenantID string) (string, error) {
	bodyBytes, _ := json.Marshal(authTokenRequest{
		SubjectID:  "idp-cli",
		TenantID:   tenantID,
		Roles:      []string{"PlatformAdmin"},
		TTLSeconds: 300,
	})
	client := &http.Client{Timeout: 10 * time.Second}
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, apiURL()+"/api/v1/auth/token", bytes.NewReader(bodyBytes))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Bootstrap-Secret", bootstrapSecret())
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return "", fmt.Errorf("auth token error (%d): %s", resp.StatusCode, string(raw))
	}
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

func submitDeployment(token string, payload deployRequest) (deployRun, error) {
	bodyBytes, _ := json.Marshal(payload)
	client := &http.Client{Timeout: 5 * time.Minute}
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

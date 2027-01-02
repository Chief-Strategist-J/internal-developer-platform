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
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
)

const defaultDeployPort = 8080

type catalogService struct {
	ID        string `json:"id"`
	TenantID  string `json:"tenantId"`
	Name      string `json:"name"`
	Owner     string `json:"owner"`
	Lifecycle string `json:"lifecycle"`
}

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
	RepositoryID    string `json:"repository_id,omitempty"`
	Ref             string `json:"ref,omitempty"`
	CommitSHA       string `json:"commit_sha,omitempty"`
	DockerfilePath  string `json:"dockerfile_path,omitempty"`
	BuildMode       string `json:"build_mode,omitempty"`
	RepositoryOwner string `json:"repository_owner,omitempty"`
	RepositoryName  string `json:"repository_name,omitempty"`
	ContextDir      string `json:"context_dir,omitempty"`
	RepositoryURL   string `json:"repository_url,omitempty"`
	CommitMessage   string `json:"commit_message,omitempty"`
	CommitAuthor    string `json:"commit_author,omitempty"`
	BuildDurationMs int64  `json:"build_duration_ms,omitempty"`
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
	Namespace     string        `json:"namespace"`
	ImageRepo     string        `json:"image_repository"`
	ImageDigest   string        `json:"image_digest"`
	BuildMode     string        `json:"build_mode"`
	Dockerfile    string        `json:"dockerfile_path"`
	RepoOwner     string        `json:"repository_owner"`
	RepoName      string        `json:"repository_name"`
	Ref           string        `json:"ref"`
	CommitSHA     string        `json:"commit_sha"`
	ContextDir    string        `json:"context_dir"`
	RepoURL       string        `json:"repository_url"`
	CommitMessage string        `json:"commit_message"`
	BuildMs       int64         `json:"build_duration_ms"`
	TriggeredBy   string        `json:"triggered_by"`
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
	os.Exit(runCLI(os.Args[1:]))
}

func runCLI(args []string) int {
	useSavedAnswers()
	settings := config.LoadCLISettings()
	if settings.SupervisorMode {
		if err := runSupervisorDaemon(settings); err != nil {
			fmt.Fprintf(os.Stderr, "[ERROR] %v\n", err)
			return 1
		}
		return 0
	}
	if len(args) < 1 || args[0] == "-h" || args[0] == "--help" {
		printUsage()
		return 0
	}
	if args[0] == "help" {
		if err := runHelpCommand(args[1:]); err != nil {
			fmt.Fprintf(os.Stderr, "[ERROR] %v\n", err)
			return 1
		}
		return 0
	}
	return executeTracedCLI(args[0], args[1:], settings)
}

func executeTracedCLI(sub string, subArgs []string, settings config.CLISettings) int {
	_, tpStop, tpErr := observability.InitTracer("idp-cli", settings.OTLPEndpoint)
	ctx := context.Background()
	err := instrument.Span(ctx, "idp-cli.command."+sub, func(spanCtx context.Context) error {
		return dispatchCommand(spanCtx, sub, subArgs)
	})
	if tpErr == nil && tpStop != nil {
		drainCtx, cancel := context.WithTimeout(context.Background(), settings.StopGrace)
		_ = tpStop(drainCtx)
		cancel()
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "[ERROR] %v\n", err)
		return 1
	}
	return 0
}

func dispatchCommand(ctx context.Context, sub string, args []string) error {
	if sub != "run" && hasHelpFlag(args) {
		return printCommandHelp(sub)
	}
	switch sub {
	case "install":
		return runInstallWithArgs(ctx, args)
	case "start":
		return runStartWithArgs(ctx, args)
	case "stop":
		return runStopWithArgs(args)
	case "deploy":
		return runDeploy(ctx, args)
	case "view":
		return runViewWithArgs(args)
	case "run":
		return runScript(ctx, args)
	case "probe-runner":
		return runProbeRunner(ctx, args)
	case "ai":
		fmt.Println("idp ai is reserved for future terminal chat integration.")
		return nil
	case "help":
		return runHelpCommand(args)
	default:
		if isResourceCommand(sub) {
			return runResourceCommand(ctx, sub, args)
		}
		printUsage()
		return fmt.Errorf("unknown command: %s", sub)
	}
}

func printUsage() {
	fmt.Print(usageOverview)
}

func clusterName() string {
	return config.LoadCLISettings().ClusterName
}

// Answers given at install time apply to every later command, unless the environment overrides them.
func useSavedAnswers() {
	for key, file := range map[string]string{"IDP_CLUSTER_NAME": clusterNameFile, skippedPartsKey: skippedPartsFile} {
		if config.HasSetting(key) {
			continue
		}
		if saved, err := os.ReadFile(filepath.Join(runDir(), file)); err == nil {
			_ = os.Setenv(key, strings.TrimSpace(string(saved)))
		}
	}
}

func rememberCluster(name string) error {
	if err := os.MkdirAll(runDir(), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(runDir(), clusterNameFile), []byte(name), 0o600); err != nil {
		return err
	}
	return os.Setenv("IDP_CLUSTER_NAME", name)
}

func apiURL() string {
	return config.LoadCLISettings().APIURL
}

func portalURL() string {
	return config.LoadCLISettings().PortalURL
}

func bootstrapSecret() string {
	if !config.HasSetting("RBAC_BOOTSTRAP_SECRET") {
		if secret, err := readClusterSecretKey(platformNamespace, platformSecretName, "RBAC_BOOTSTRAP_SECRET"); err == nil {
			return secret
		}
	}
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

func runInstall(ctx context.Context) error {
	return runInstallWithForce(ctx, false)
}

func runInstallWithForce(ctx context.Context, force bool) error {
	if _, err := exec.LookPath("docker"); err != nil {
		return instrument.NewError("dependency_missing", "docker is required but not installed")
	}
	if err := exec.Command("docker", "info").Run(); err != nil {
		return instrument.NewError("unavailable", "docker daemon is not running; start Docker and retry")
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
	return installClusterStack(ctx, force)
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

func runStartWithArgs(ctx context.Context, args []string) error {
	if len(args) > 0 && (args[0] == "stack" || args[0] == "local") {
		args = args[1:]
	}
	// An installed binary without the source can only start the installed cluster.
	if _, err := resolveRepoRoot(config.LoadCLISettings().RepoRoot); err != nil {
		return runStart(ctx)
	}
	return runScript(ctx, append([]string{"run/dev"}, args...))
}

func runStart(ctx context.Context) error {
	if err := ensureDockerAndClusterContainer(clusterName()); err != nil {
		return err
	}
	if kubectlContextCmd("cluster-info").Run() != nil {
		container := clusterName() + "-control-plane"
		fmt.Printf("[INFO] Starting %s...\n", container)
		if err := exec.Command("docker", "start", container).Run(); err != nil {
			return err
		}
		_ = exec.Command("kind", "export", "kubeconfig", "--name", clusterName()).Run()
		if !waitForClusterControlPlane("kind-" + clusterName()) {
			return instrument.NewError("unavailable", "kubernetes cluster did not become ready")
		}
	}
	if err := instrument.Span(ctx, "idp-cli.start.wait_services", func(_ context.Context) error { return waitForPlatformServicesIfNeeded() }); err != nil {
		return err
	}
	if err := instrument.Span(ctx, "idp-cli.start.port_forwards", func(_ context.Context) error { return startPortForwards() }); err != nil {
		return err
	}
	printInstallSummary()
	return nil
}

func waitForPlatformServicesIfNeeded() error {
	if httpHealthy(apiURL()+"/healthz", 700*time.Millisecond) && portOpen("5432") && portOpen("6379") {
		fmt.Println("[OK] Platform cluster services and tunnels already running and healthy.")
		return nil
	}
	return waitForPlatformServices()
}

func runStopWithArgs(args []string) error {
	if len(args) == 0 || args[0] == "stack" {
		return runStop()
	}
	if args[0] == "local" {
		return runStopLocal(args[1:])
	}
	return fmt.Errorf("unknown stop subcommand %q (expected: stack, local)", args[0])
}

func runStop() error {
	_ = runStopLocal(nil)
	stopPortForwards()
	container := clusterName() + "-control-plane"
	if isDockerContainerRunning(container) {
		fmt.Printf("[INFO] Stopping %s...\n", container)
		_ = exec.Command("docker", "stop", container).Run()
	}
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
	fs.StringVar(&req.TenantID, "tenant", config.LoadCLISettings().TenantID, "Tenant ID (default: IDP_TENANT_ID or DEV_TENANT_ID)")
	fs.IntVar(&req.Port, "port", 0, "Container port (default: EXPOSE in the Dockerfile)")
	fs.IntVar(&req.Replicas, "replicas", 1, "Replica count")
	fs.StringVar(&req.Strategy, "strategy", "rolling", "Deployment strategy")
	fs.StringVar(&req.DockerfilePath, "dockerfile", "", "Dockerfile path relative to the directory (default: auto-detected)")
	fs.StringVar(&req.BuildMode, "build-mode", buildModeLocal, "Build mode: local (docker build here) or ci (premium, not available yet)")
	if err := fs.Parse(flagArgs); err != nil {
		return "", deployRequest{}, err
	}
	if err := validateBuildMode(req.BuildMode); err != nil {
		return "", deployRequest{}, err
	}
	if info, statErr := os.Stat(target); statErr == nil && info.IsDir() {
		picked, pickErr := resolveDockerfile(target, req.DockerfilePath)
		if pickErr != nil {
			return "", deployRequest{}, pickErr
		}
		req.DockerfilePath = picked
	}
	if req.Namespace == "" {
		req.Namespace = req.Environment
	}
	if req.Port == 0 {
		req.Port = dockerfilePort(target, req.DockerfilePath)
	}
	return target, req, nil
}

func dockerfileOrDefault(dockerfile string) string {
	if dockerfile == "" {
		return dockerfileBaseName
	}
	return dockerfile
}

func dockerfilePort(dir, dockerfile string) int {
	port := defaultDeployPort
	if dockerfile == "" {
		dockerfile = dockerfileBaseName
	}
	raw, err := os.ReadFile(filepath.Join(dir, dockerfile))
	if err != nil {
		return port
	}
	for _, line := range strings.Split(string(raw), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 || !strings.EqualFold(fields[0], "EXPOSE") {
			continue
		}
		number, _, _ := strings.Cut(fields[1], "/")
		if exposed, err := strconv.Atoi(number); err == nil && exposed > 0 {
			port = exposed
		}
	}
	return port
}

func printDeployPlan(req deployRequest) {
	fmt.Printf("[INFO] Deploying with these details:\n  Application: %s\n  Image:       %s\n  Environment: %s\n  Namespace:   %s\n  Port:        %d\n  Copies:      %d\n  Strategy:    %s\n  Tenant:      %s\n",
		req.ServiceName, req.ImageRepository, req.Environment, req.Namespace, req.Port, req.Replicas, req.Strategy, req.TenantID)
}

func printDeploySummary(run deployRun) {
	fmt.Printf("[SUCCESS] Run: %s | Status: %s | URL: %s\n", run.ID, run.Status, run.EndpointURL)
	fmt.Printf(summaryBuiltFrom, run.RepoURL, run.Ref, run.CommitSHA, run.CommitMessage, run.Dockerfile, run.ContextDir, run.BuildMode, run.BuildMs)
	fmt.Printf(summaryImage, run.ImageRepo, run.ImageDigest)
	fmt.Printf(summaryDeployedTo, run.Environment, run.Namespace, run.EndpointURL)
	fmt.Printf(summaryTriggeredBy, run.TriggeredBy)
	for _, st := range run.Stages {
		fmt.Printf("  - %-32s %-8s (%dms) %s\n", st.Stage, st.Status, st.DurationMs, st.Message)
	}
}

func runDeploy(ctx context.Context, args []string) error {
	target, payload, err := parseDeployArgs(args)
	if err != nil {
		return err
	}
	err = instrument.Span(ctx, "idp-cli.deploy.prepare_image", func(_ context.Context) error {
		started := time.Now()
		r, d, n, prepErr := prepareImage(target, payload.ServiceName, payload.DockerfilePath)
		payload.ImageRepository, payload.ImageDigest, payload.ServiceName = r, d, n
		payload.BuildDurationMs = time.Since(started).Milliseconds()
		return prepErr
	})
	if err != nil {
		return err
	}
	if err := ensureAPIReachable(); err != nil {
		return err
	}
	token, err := fetchAuthToken(ctx, payload.TenantID)
	if err != nil {
		return err
	}
	source := detectSource(ctx, target)
	applySource(ctx, token, &payload, source)
	printDeployPlan(payload)
	run, err := submitDeployment(ctx, token, payload)
	if err != nil {
		return err
	}
	printDeploySummary(run)
	if err := registerInCatalog(ctx, token, payload); err != nil {
		fmt.Printf("[WARN] Deployed, but could not add it to the service catalog: %v\n", err)
	}
	return nil
}

func registerInCatalog(ctx context.Context, token string, deploy deployRequest) error {
	return instrument.Span(ctx, "idp-cli.http.catalog_register", func(spanCtx context.Context) error {
		raw, err := callCatalog(spanCtx, http.MethodGet, token, deploy.TenantID, nil)
		if err != nil {
			return err
		}
		var listed struct {
			Data []catalogService `json:"data"`
		}
		if err := json.Unmarshal(raw, &listed); err != nil {
			return err
		}
		for _, known := range listed.Data {
			if known.ID == deploy.ServiceName || known.Name == deploy.ServiceName {
				return nil
			}
		}
		entry := catalogService{ID: deploy.ServiceName, TenantID: deploy.TenantID, Name: deploy.ServiceName, Owner: deployOwner(), Lifecycle: lifecycleFor(deploy.Environment)}
		body, err := json.Marshal(entry)
		if err != nil {
			return err
		}
		if _, err := callCatalog(spanCtx, http.MethodPost, token, deploy.TenantID, body); err != nil {
			return err
		}
		fmt.Printf("[INFO] Added %s to the service catalog (owner: %s, stage: %s)\n", entry.Name, entry.Owner, entry.Lifecycle)
		return nil
	})
}

func callCatalog(ctx context.Context, method string, token string, tenantID string, body []byte) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, method, apiURL()+"/api/v1/services", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Tenant-Id", tenantID)
	if method == http.MethodPost {
		req.Header.Set("Idempotency-Key", fmt.Sprintf("idp-catalog-%d", time.Now().UnixNano()))
	}
	instrument.InjectHTTPHeaders(ctx, req.Header)
	resp, err := resilience.NewHTTPClient(resilience.HTTPClientConfig{Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("service catalog error (%d): %s", resp.StatusCode, string(raw))
	}
	return raw, nil
}

func deployOwner() string {
	if current, err := user.Current(); err == nil && current.Username != "" {
		return current.Username
	}
	return "idp-cli"
}

func lifecycleFor(environment string) string {
	switch strings.ToLower(environment) {
	case "prod", "production":
		return "production"
	case "staging":
		return "staging"
	default:
		return "experimental"
	}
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

func dockerBuildArgs(imageRepo, dockerfile, absDir string) []string {
	args := []string{"build", "-t", imageRepo}
	if dockerfile != "" {
		args = append(args, dockerfileFlagName, filepath.Join(absDir, dockerfile))
	}
	return append(args, absDir)
}

func prepareImageFromDir(target string, explicitName string, dockerfile string) (string, string, string, error) {
	dockerfilePath := filepath.Join(target, dockerfileOrDefault(dockerfile))
	if _, dfErr := os.Stat(dockerfilePath); dfErr != nil {
		return "", "", "", fmt.Errorf("directory %s does not contain a Dockerfile", target)
	}
	absDir, _ := filepath.Abs(target)
	name := sanitizeName(explicitName)
	if name == "" {
		name = sanitizeName(filepath.Base(absDir))
	}
	imageRepo := name + ":latest"
	fmt.Printf("[INFO] Building %s from %s...\n", imageRepo, absDir)
	if err := runStreamed("docker", dockerBuildArgs(imageRepo, dockerfile, absDir)...); err != nil {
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

func prepareImage(target string, explicitName string, dockerfile string) (string, string, string, error) {
	info, statErr := os.Stat(target)
	if statErr == nil && info.IsDir() {
		return prepareImageFromDir(target, explicitName, dockerfile)
	}
	return preparePrebuiltImage(target, explicitName)
}

func buildAuthTokenRequest(ctx context.Context, tenantID string) (*http.Request, error) {
	bodyBytes, _ := json.Marshal(authTokenRequest{
		SubjectID:  "idp-cli",
		TenantID:   tenantID,
		Roles:      []string{"PlatformAdmin"},
		TTLSeconds: 300,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, apiURL()+"/api/v1/auth/token", bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Bootstrap-Secret", bootstrapSecret())
	instrument.InjectHTTPHeaders(ctx, req.Header)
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

func fetchAuthToken(ctx context.Context, tenantID string) (string, error) {
	return instrument.ClientSpanResult(ctx, "idp-cli.http.auth_token", func(spanCtx context.Context) (string, error) {
		req, err := buildAuthTokenRequest(spanCtx, tenantID)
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
	})
}

func submitDeployment(ctx context.Context, token string, payload deployRequest) (deployRun, error) {
	return instrument.ClientSpanResult(ctx, "idp-cli.http.deploy", func(spanCtx context.Context) (deployRun, error) {
		bodyBytes, _ := json.Marshal(payload)
		client := resilience.NewHTTPClient(resilience.HTTPClientConfig{Timeout: 5 * time.Minute})
		req, err := http.NewRequestWithContext(spanCtx, http.MethodPost, apiURL()+"/api/v1/deployments", bytes.NewReader(bodyBytes))
		if err != nil {
			return deployRun{}, err
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Tenant-Id", payload.TenantID)
		req.Header.Set("Idempotency-Key", fmt.Sprintf("idp-%s-%d", payload.ServiceName, time.Now().UnixNano()))
		instrument.InjectHTTPHeaders(spanCtx, req.Header)
		fmt.Printf("[INFO] Deploying %s (%s) to %s...\n", payload.ServiceName, payload.ImageRepository, payload.Environment)
		return executeDeployHTTP(client, req)
	})
}

func executeDeployHTTP(client *http.Client, req *http.Request) (deployRun, error) {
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
		reason := parsed.Error
		if reason == "" {
			reason = string(raw)
		}
		return parsed.Data, fmt.Errorf("deployment failed (%d): %s", resp.StatusCode, reason)
	}
	return parsed.Data, nil
}

func runView() error {
	return runViewWithArgs(nil)
}

func runViewWithArgs(args []string) error {
	forceLocal := false
	if len(args) > 0 {
		if args[0] != "local" {
			return fmt.Errorf("unknown view target %q (expected: local)", args[0])
		}
		forceLocal = true
	}
	settings := config.LoadCLISettings()
	targetURL := portalURL()
	if !forceLocal && httpHealthy(targetURL+"/healthcheck", 700*time.Millisecond) {
		fmt.Printf("[OK] Developer Portal already healthy: %s\n", targetURL)
		return openBrowserOrPrint(targetURL)
	}
	if !forceLocal && tryClusterPortal(targetURL) {
		return openBrowserOrPrint(targetURL)
	}
	fmt.Println("[INFO] Cluster portal unavailable or local mode requested; ensuring local frontend...")
	if err := runStartLocalPortal(); err != nil {
		return err
	}
	localURL := localFrontendBaseURL(settings)
	fmt.Printf("[SUCCESS] Developer Portal: %s\n", localURL)
	return openBrowserOrPrint(localURL)
}

func tryClusterPortal(targetURL string) bool {
	if ensureDockerAndClusterContainer(clusterName()) != nil {
		return false
	}
	if !clusterDeploymentReady(config.LoadCLISettings().LocalNamespace, "developer-portal") {
		return false
	}
	if err := startPortForwards(); err != nil {
		return false
	}
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		if httpHealthy(targetURL+"/healthcheck", 700*time.Millisecond) {
			fmt.Printf("[SUCCESS] Developer Portal: %s\n", targetURL)
			return true
		}
		time.Sleep(300 * time.Millisecond)
	}
	return false
}

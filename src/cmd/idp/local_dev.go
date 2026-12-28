/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IDP LOCAL DEV & HEALTH LIFECYCLE

 1. Role:
    - Powers `idp start local`, `idp stop local`, and local frontend fallback for `idp view`.
    - Enforces idempotent L7 HTTP readiness, repo root discovery, secret hydration,
    and scoped process-group lifecycle management.
 2. Invariants:
    - Zero inline comments below this header; <= 30 lines and <= 5 params per function.
    - Zero raw `os.Getenv`/`os.LookupEnv` (CFG-01) and zero `&http.Client{` (I-146).
*/
package main

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/config"
)

const (
	localRoleAPI      = "api"
	localRoleFrontend = "frontend"
	localRoleAll      = "all"
)

func httpHealthy(rawURL string, timeout time.Duration) bool {
	client := resilience.NewHTTPClient(resilience.HTTPClientConfig{Timeout: timeout})
	resp, err := client.Get(rawURL)
	if err != nil {
		return false
	}
	_ = resp.Body.Close()
	return resp.StatusCode >= http.StatusOK && resp.StatusCode < http.StatusMultipleChoices
}

func kubectlWithContextArgs(args ...string) []string {
	ctxName := "kind-" + clusterName()
	out := make([]string, 0, len(args)+2)
	out = append(out, "--context", ctxName)
	return append(out, args...)
}

func kubectlContextCmd(args ...string) *exec.Cmd {
	return exec.Command("kubectl", kubectlWithContextArgs(args...)...)
}

func ensureDockerAndClusterContainer(name string) error {
	if err := exec.Command("docker", "info").Run(); err != nil {
		return fmt.Errorf("docker daemon is not running; start Docker and retry")
	}
	container := name + "-control-plane"
	if err := exec.Command("docker", "container", "inspect", container).Run(); err != nil {
		return fmt.Errorf("cluster container %s does not exist; run 'idp install' first", container)
	}
	return nil
}

func clusterDeploymentReady(namespace, name string) bool {
	out, err := kubectlContextCmd("get", "deployment", name, "-n", namespace, "-o", "jsonpath={.status.readyReplicas}").Output()
	if err != nil {
		return false
	}
	count, convErr := strconv.Atoi(strings.TrimSpace(string(out)))
	return convErr == nil && count > 0
}

func isPlatformRepoRoot(dir string) bool {
	if dir == "" {
		return false
	}
	if _, err := os.Stat(filepath.Join(dir, "go.mod")); err != nil {
		return false
	}
	_, err := os.Stat(filepath.Join(dir, "typescript-modules", "package.json"))
	return err == nil
}

func searchRepoRootFrom(startDir string) string {
	dir := filepath.Clean(startDir)
	for i := 0; i < 8; i++ {
		if isPlatformRepoRoot(dir) {
			return dir
		}
		nested := filepath.Join(dir, "internal-developer-platform")
		if isPlatformRepoRoot(nested) {
			return nested
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return ""
}

func resolveRepoRoot(configured string) (string, error) {
	if isPlatformRepoRoot(configured) {
		return configured, nil
	}
	if cwd, err := os.Getwd(); err == nil {
		if found := searchRepoRootFrom(cwd); found != "" {
			return found, nil
		}
	}
	if exe, err := os.Executable(); err == nil {
		if found := searchRepoRootFrom(filepath.Dir(exe)); found != "" {
			return found, nil
		}
	}
	return "", fmt.Errorf("cannot locate repository root (go.mod + typescript-modules); run inside repo or set IDP_REPO_ROOT")
}

func parseLocalTarget(args []string) (string, error) {
	if len(args) == 0 {
		return localRoleAll, nil
	}
	target := strings.ToLower(strings.TrimSpace(args[0]))
	switch target {
	case "", localRoleAll, localRoleAPI, localRoleFrontend:
		if target == "" {
			return localRoleAll, nil
		}
		return target, nil
	default:
		return "", fmt.Errorf("unknown local target %q (expected: all, api, frontend)", args[0])
	}
}

func localAPIBaseURL(settings config.CLISettings) string {
	return "http://127.0.0.1:" + settings.LocalAPIPort
}

func localFrontendBaseURL(settings config.CLISettings) string {
	return "http://127.0.0.1:" + settings.LocalPortalPort
}

func localRoleRunning(role, healthURL string) bool {
	raw, err := os.ReadFile(filepath.Join(runDir(), "pids", "local-"+role+".pid"))
	if err != nil {
		return false
	}
	pid, convErr := strconv.Atoi(strings.TrimSpace(string(raw)))
	if convErr != nil || !processAlive(pid) || !processMatchesAllowedNames(pid) {
		return false
	}
	return httpHealthy(healthURL, 700*time.Millisecond)
}

func readClusterSecretKey(namespace, secret, key string) (string, error) {
	pathArg := fmt.Sprintf("jsonpath={.data.%s}", key)
	out, err := kubectlContextCmd("-n", namespace, "get", "secret", secret, "-o", pathArg).Output()
	if err != nil {
		return "", fmt.Errorf("failed reading %s from %s/%s: %w", key, namespace, secret, err)
	}
	decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(out)))
	if err != nil {
		return "", fmt.Errorf("failed decoding %s secret: %w", key, err)
	}
	if len(decoded) == 0 {
		return "", fmt.Errorf("%s is missing or empty in %s/%s", key, namespace, secret)
	}
	return string(decoded), nil
}

func buildLocalFrontendEnv(settings config.CLISettings) []string {
	backendURL := settings.APIURL
	if httpHealthy(localAPIBaseURL(settings)+"/healthz", 400*time.Millisecond) {
		backendURL = localAPIBaseURL(settings)
	}
	secret := settings.BootstrapSecret
	if clusterSecret, err := readClusterSecretKey(settings.LocalNamespace, platformSecretName, "RBAC_BOOTSTRAP_SECRET"); err == nil && clusterSecret != "" {
		secret = clusterSecret
	}
	env := os.Environ()
	return append(env,
		"DEV_BOOTSTRAP_SECRET="+secret,
		"BACKEND_URL="+backendURL,
	)
}

func ensureFrontendDeps(tsDir string) error {
	if _, err := exec.LookPath("node"); err != nil {
		return fmt.Errorf("node is required for local frontend; install Node.js and retry")
	}
	if _, err := exec.LookPath("npm"); err != nil {
		return fmt.Errorf("npm is required for local frontend; install npm and retry")
	}
	if _, err := os.Stat(filepath.Join(tsDir, "node_modules")); err == nil {
		return nil
	}
	fmt.Println("[INFO] Installing frontend dependencies in typescript-modules...")
	subCmd := "install"
	if _, err := os.Stat(filepath.Join(tsDir, "package-lock.json")); err == nil {
		subCmd = "ci"
	}
	cmd := exec.Command("npm", subCmd)
	cmd.Dir = tsDir
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func startManagedProcess(role, dir, bin string, args, env []string) (int, error) {
	pidsDir, logsDir, err := ensureRunDirectories()
	if err != nil {
		return 0, err
	}
	logPath := filepath.Join(logsDir, "local-"+role+".log")
	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return 0, err
	}
	cmd := exec.Command(bin, args...)
	cmd.Dir = dir
	cmd.Env = env
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		_ = logFile.Close()
		return 0, err
	}
	_ = logFile.Close()
	pidPath := filepath.Join(pidsDir, "local-"+role+".pid")
	if err := os.WriteFile(pidPath, []byte(strconv.Itoa(cmd.Process.Pid)), 0o644); err != nil {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM)
		return 0, err
	}
	return cmd.Process.Pid, nil
}

func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	return syscall.Kill(pid, 0) == nil
}

func readLogTail(logPath string, maxBytes int) string {
	raw, err := os.ReadFile(logPath)
	if err != nil {
		return ""
	}
	if len(raw) > maxBytes {
		raw = raw[len(raw)-maxBytes:]
	}
	return strings.TrimSpace(string(raw))
}

func waitForLocalHTTP(pid int, healthURL, role string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	logPath := filepath.Join(runDir(), "logs", "local-"+role+".log")
	for time.Now().Before(deadline) {
		if httpHealthy(healthURL, 800*time.Millisecond) {
			return nil
		}
		if !processAlive(pid) {
			return fmt.Errorf("local %s exited early (see %s):\n%s", role, logPath, readLogTail(logPath, 1024))
		}
		time.Sleep(400 * time.Millisecond)
	}
	return fmt.Errorf("local %s failed healthcheck at %s within %s (see %s)", role, healthURL, timeout, logPath)
}

func startLocalFrontend(settings config.CLISettings, repoRoot string) error {
	healthURL := localFrontendBaseURL(settings) + "/healthcheck"
	if localRoleRunning(localRoleFrontend, healthURL) {
		fmt.Printf("[OK] Local frontend already running and healthy at %s\n", localFrontendBaseURL(settings))
		return nil
	}
	if portOpen(settings.LocalPortalPort) {
		return fmt.Errorf("port 127.0.0.1:%s is occupied (stop existing portal forward or process first)", settings.LocalPortalPort)
	}
	tsDir := filepath.Join(repoRoot, "typescript-modules")
	if err := ensureFrontendDeps(tsDir); err != nil {
		return err
	}
	env := buildLocalFrontendEnv(settings)
	fmt.Println("[INFO] Starting local Developer Portal (next dev)...")
	pid, err := startManagedProcess(localRoleFrontend, tsDir, "npm", []string{"run", "dev"}, env)
	if err != nil {
		return err
	}
	if waitErr := waitForLocalHTTP(pid, healthURL, localRoleFrontend, 45*time.Second); waitErr != nil {
		_ = stopLocalRole(localRoleFrontend, settings.StopGrace)
		return waitErr
	}
	fmt.Printf("[SUCCESS] Local Developer Portal ready: %s\n", localFrontendBaseURL(settings))
	return nil
}

func stopLocalRole(role string, grace time.Duration) error {
	pidPath := filepath.Join(runDir(), "pids", "local-"+role+".pid")
	terminatePIDFile(pidPath, grace)
	return nil
}

func runStopLocal(args []string) error {
	target, err := parseLocalTarget(args)
	if err != nil {
		return err
	}
	grace := config.LoadCLISettings().StopGrace
	if target == localRoleAPI || target == localRoleAll {
		_ = stopLocalRole(localRoleAPI, grace)
	}
	if target == localRoleFrontend || target == localRoleAll {
		_ = stopLocalRole(localRoleFrontend, grace)
	}
	fmt.Printf("[SUCCESS] Stopped local %s process(es).\n", target)
	return nil
}

func openBrowserOrPrint(url string) error {
	for _, opener := range []string{"xdg-open", "open", "wslview"} {
		if _, err := exec.LookPath(opener); err == nil {
			if startErr := exec.Command(opener, url).Start(); startErr == nil {
				return nil
			}
		}
	}
	fmt.Printf("[INFO] Browser opener unavailable; open manually: %s\n", url)
	return nil
}

func processMatchesAllowedNames(pid int) bool {
	raw, err := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", pid))
	if err != nil {
		return false
	}
	cmd := strings.ToLower(string(bytes.ReplaceAll(raw, []byte{0}, []byte{' '})))
	for _, token := range []string{"idp", "node", "next", "npm", "kubectl", ".test"} {
		if strings.Contains(cmd, token) {
			return true
		}
	}
	return false
}

// runStartLocalPortal is the `idp view` fallback when the cluster portal is down.
func runStartLocalPortal() error {
	settings := config.LoadCLISettings()
	repoRoot, err := resolveRepoRoot(settings.RepoRoot)
	if err != nil {
		return err
	}
	return startLocalFrontend(settings, repoRoot)
}

/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INTERACTIVE LOCAL DEPENDENCY PROMPTS

 1. Role:
    - Ensures PostgreSQL, Redis, ArgoCD, and OTel Collector are never started or port-forwarded
    without asking the user first, mirroring scripts/run/dev.sh identically.
 2. Invariants:
    - Zero inline comments below this header; <= 30 lines and <= 5 params per function.
    - Zero raw os.Getenv/os.LookupEnv (CFG-01).
*/
package main

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"internal-developer-platform/src/infra/config"
)

type localDepSpec struct {
	name       string
	namespace  string
	service    string
	localPort  string
	remotePort string
	required   bool
	installCmd string
}

type localDepOverrides struct {
	databaseURL   string
	redisAddr     string
	argoServerURL string
	argoToken     string
	otelEndpoint  string
}

func resolveLocalDependencies(target string, settings config.CLISettings, repoRoot string) (localDepOverrides, error) {
	var out localDepOverrides
	if target != localRoleAPI && target != localRoleAll {
		return out, nil
	}
	reader := bufio.NewReader(os.Stdin)
	if err := resolveDBAndRedis(reader, settings.LocalNamespace, repoRoot, &out); err != nil {
		return out, err
	}
	if err := resolveArgoCD(reader, &out); err != nil {
		return out, err
	}
	resolveOTel(reader, settings.LocalNamespace, repoRoot, &out)
	return out, nil
}

func resolveDBAndRedis(reader *bufio.Reader, ns string, repoRoot string, out *localDepOverrides) error {
	storageCmd := "kubectl apply -k " + filepath.Join(repoRoot, "deploy", "k8s", "base", "storage")
	pg := localDepSpec{name: "PostgreSQL", namespace: ns, service: "postgres", localPort: "5432", remotePort: "5432", required: true, installCmd: storageCmd}
	if err := ensureInteractiveDep(reader, pg); err != nil {
		return err
	}
	if !portOpen("5432") && isInteractiveStdin() {
		out.databaseURL = promptLine(reader, "Enter external DATABASE_URL (postgres://...): ")
	}
	rd := localDepSpec{name: "Redis", namespace: ns, service: "redis", localPort: "6379", remotePort: "6379", required: true, installCmd: storageCmd}
	if err := ensureInteractiveDep(reader, rd); err != nil {
		return err
	}
	if !portOpen("6379") && isInteractiveStdin() {
		out.redisAddr = promptLine(reader, "Enter external REDIS_ADDR (host:port): ")
	}
	return nil
}

func resolveArgoCD(reader *bufio.Reader, out *localDepOverrides) error {
	argoInstall := "kubectl create namespace argocd --dry-run=client -o yaml | kubectl apply -f - && kubectl apply -n argocd -f https://raw.githubusercontent.com/argoproj/argo-cd/stable/manifests/install.yaml"
	argo := localDepSpec{name: "ArgoCD", namespace: "argocd", service: "argocd-server", localPort: "8082", remotePort: "80", required: true, installCmd: argoInstall}
	if err := ensureInteractiveDep(reader, argo); err != nil {
		return err
	}
	if portOpen("8082") {
		out.argoServerURL = "http://127.0.0.1:8082"
	} else if isInteractiveStdin() {
		out.argoServerURL = promptLine(reader, "Enter external ARGOCD_SERVER_URL (https://...): ")
	}
	if out.argoServerURL != "" && isInteractiveStdin() {
		out.argoToken = promptLine(reader, "Enter ARGOCD_TOKEN (leave blank to run ArgoCD unconfigured): ")
	}
	return nil
}

func resolveOTel(reader *bufio.Reader, ns string, repoRoot string, out *localDepOverrides) {
	obsCmd := "kubectl apply -k " + filepath.Join(repoRoot, "deploy", "k8s", "base", "observability")
	otel := localDepSpec{name: "OTel Collector", namespace: ns, service: "otel-collector", localPort: "4318", remotePort: "4318", required: false, installCmd: obsCmd}
	_ = ensureInteractiveDep(reader, otel)
	if portOpen("4318") {
		out.otelEndpoint = "http://127.0.0.1:4318"
	}
}

func ensureInteractiveDep(reader *bufio.Reader, spec localDepSpec) error {
	if portOpen(spec.localPort) {
		return nil
	}
	if serviceExistsInNS(spec.namespace, spec.service) {
		msg := fmt.Sprintf("%s (%s/svc/%s) is in your cluster. Start/port-forward %s to 127.0.0.1:%s now? [y/N]: ", spec.name, spec.namespace, spec.service, spec.name, spec.localPort)
		if askTerminalYesNo(reader, msg) {
			return forwardServiceDetached(spec)
		}
	}
	return promptInstallOrExternal(reader, spec)
}

func promptInstallOrExternal(reader *bufio.Reader, spec localDepSpec) error {
	if !isInteractiveStdin() {
		if spec.required {
			return fmt.Errorf("%s is required and not available on 127.0.0.1:%s", spec.name, spec.localPort)
		}
		return nil
	}
	choice := strings.ToLower(promptLine(reader, fmt.Sprintf("%s is not running or installed in %s. Choose [install / external / skip]: ", spec.name, spec.namespace)))
	switch choice {
	case "install":
		fmt.Printf("[INFO] Install command for %s: %s\n", spec.name, spec.installCmd)
		if !askTerminalYesNo(reader, "Run install command now? [y/N]: ") {
			return fmt.Errorf("please install %s and re-run", spec.name)
		}
		return runShellCommand(spec.installCmd)
	case "external":
		return nil
	default:
		if spec.required {
			return fmt.Errorf("%s is required to run the platform", spec.name)
		}
		return nil
	}
}

func serviceExistsInNS(ns, svc string) bool {
	return exec.Command("kubectl", "-n", ns, "get", "svc", svc).Run() == nil
}

func forwardServiceDetached(spec localDepSpec) error {
	cmd := exec.Command("kubectl", "-n", spec.namespace, "port-forward", "svc/"+spec.service, spec.localPort+":"+spec.remotePort)
	if err := cmd.Start(); err != nil {
		return err
	}
	for i := 0; i < 20; i++ {
		if portOpen(spec.localPort) {
			return nil
		}
		time.Sleep(500 * time.Millisecond)
	}
	return fmt.Errorf("timed out waiting for %s port-forward on 127.0.0.1:%s", spec.name, spec.localPort)
}

func runShellCommand(raw string) error {
	cmd := exec.Command("bash", "-c", raw)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}

func isInteractiveStdin() bool {
	info, err := os.Stdin.Stat()
	return err == nil && (info.Mode()&os.ModeCharDevice) != 0
}

func askTerminalYesNo(reader *bufio.Reader, prompt string) bool {
	if !isInteractiveStdin() {
		return false
	}
	ans := strings.ToLower(promptLine(reader, prompt))
	return ans == "y" || ans == "yes"
}

func promptLine(reader *bufio.Reader, prompt string) string {
	fmt.Print(prompt)
	line, _ := reader.ReadString('\n')
	return strings.TrimSpace(line)
}

const localTargetPrompt = "What do you want to run? [1] backend  [2] portal  [3] both (default): "

func parseLocalChoice(answer string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(answer)) {
	case "1", localRoleAPI, "backend":
		return localRoleAPI, nil
	case "2", localRoleFrontend, "portal":
		return localRoleFrontend, nil
	case "", "3", localRoleAll, "both":
		return localRoleAll, nil
	}
	return "", fmt.Errorf("unknown choice %q (expected: 1, 2 or 3)", answer)
}

func chooseLocalTarget(args []string, reader *bufio.Reader) (string, error) {
	if len(args) > 0 || !isInteractiveStdin() {
		return parseLocalTarget(args)
	}
	return parseLocalChoice(promptLine(reader, localTargetPrompt))
}

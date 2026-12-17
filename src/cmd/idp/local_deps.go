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
	"net"
	"os"
	"os/exec"
	"strings"
	"time"

	"internal-developer-platform/src/infra/config"
)

const (
	depsLocal            = "local"
	depsCloud            = "cloud"
	localDepsPrompt      = "Use local or cloud dependencies? [1] local (default)  [2] cloud: "
	probePostgres        = "\x00\x00\x00\x08\x04\xd2\x16\x2f"
	probeRedis           = "PING\r\n"
	probeHTTP            = "GET / HTTP/1.0\r\n\r\n"
	probeDialTimeout     = time.Second
	probeResponseTimeout = 3 * time.Second
)

type localDepSpec struct {
	name       string
	namespace  string
	service    string
	localPort  string
	remotePort string
	probe      string
}

type localDepOverrides struct {
	databaseURL   string
	redisAddr     string
	argoServerURL string
	argoToken     string
	otelEndpoint  string
}

func parseDepsChoice(answer string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(answer)) {
	case "", "1", depsLocal:
		return depsLocal, nil
	case "2", depsCloud:
		return depsCloud, nil
	}
	return "", fmt.Errorf("unknown choice %q (expected: 1 or 2)", answer)
}

func resolveLocalDependencies(target string, settings config.CLISettings, repoRoot string) (localDepOverrides, error) {
	var out localDepOverrides
	if target != localRoleAPI && target != localRoleAll {
		return out, nil
	}
	reader := bufio.NewReader(os.Stdin)
	mode := depsLocal
	if isInteractiveStdin() {
		var err error
		if mode, err = parseDepsChoice(promptLine(reader, localDepsPrompt)); err != nil {
			return out, err
		}
	}
	if mode == depsCloud {
		return resolveCloudDependencies(reader)
	}
	return resolveClusterDependencies(settings.LocalNamespace)
}

func resolveClusterDependencies(ns string) (localDepOverrides, error) {
	var out localDepOverrides
	required := []localDepSpec{
		{name: "PostgreSQL", namespace: ns, service: "postgres", localPort: "5432", remotePort: "5432", probe: probePostgres},
		{name: "Redis", namespace: ns, service: "redis", localPort: "6379", remotePort: "6379", probe: probeRedis},
	}
	for _, spec := range required {
		if err := ensureClusterDep(spec); err != nil {
			return out, err
		}
	}
	argo := localDepSpec{name: "ArgoCD", namespace: "argocd", service: "argocd-server", localPort: "8082", remotePort: "80", probe: probeHTTP}
	if ensureClusterDep(argo) == nil {
		out.argoServerURL = "http://127.0.0.1:" + argo.localPort
	}
	otel := localDepSpec{name: "OTel Collector", namespace: ns, service: "otel-collector", localPort: "4318", remotePort: "4318", probe: probeHTTP}
	if ensureClusterDep(otel) == nil {
		out.otelEndpoint = "http://127.0.0.1:" + otel.localPort
	}
	return out, nil
}

func portResponds(port, probe string) bool {
	conn, err := net.DialTimeout("tcp", "127.0.0.1:"+port, probeDialTimeout)
	if err != nil {
		return false
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(probeResponseTimeout))
	if _, err := conn.Write([]byte(probe)); err != nil {
		return false
	}
	_, err = conn.Read(make([]byte, 1))
	return err == nil
}

func ensureClusterDep(spec localDepSpec) error {
	if portOpen(spec.localPort) {
		if portResponds(spec.localPort, spec.probe) {
			return nil
		}
		return fmt.Errorf("%s: 127.0.0.1:%s accepts connections but does not answer (a stale or suspended port-forward); stop it with `pkill -f \"port-forward.*%s:\"` and retry", spec.name, spec.localPort, spec.localPort)
	}
	if !serviceExistsInNS(spec.namespace, spec.service) {
		return fmt.Errorf("%s is not available locally (no %s/svc/%s in the cluster and nothing on 127.0.0.1:%s); start it with `idp start` or choose cloud", spec.name, spec.namespace, spec.service, spec.localPort)
	}
	return forwardServiceDetached(spec)
}

func resolveCloudDependencies(reader *bufio.Reader) (localDepOverrides, error) {
	var out localDepOverrides
	out.databaseURL = promptLine(reader, "Enter DATABASE_URL (postgres://...): ")
	out.redisAddr = promptLine(reader, "Enter REDIS_ADDR (host:port): ")
	if out.databaseURL == "" || out.redisAddr == "" {
		return out, fmt.Errorf("DATABASE_URL and REDIS_ADDR are required for cloud dependencies")
	}
	out.argoServerURL = promptLine(reader, "Enter ARGOCD_SERVER_URL (https://..., blank to skip ArgoCD): ")
	if out.argoServerURL != "" {
		out.argoToken = promptLine(reader, "Enter ARGOCD_TOKEN (blank to run ArgoCD unconfigured): ")
	}
	out.otelEndpoint = promptLine(reader, "Enter OTEL_EXPORTER_OTLP_ENDPOINT (blank to skip): ")
	return out, nil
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

func isInteractiveStdin() bool {
	info, err := os.Stdin.Stat()
	return err == nil && (info.Mode()&os.ModeCharDevice) != 0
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

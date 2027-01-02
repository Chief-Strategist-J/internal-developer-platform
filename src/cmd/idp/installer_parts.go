/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IDP OPTIONAL INSTALL PARTS

 1. Role:
    - Asks which optional parts `idp install` should set up, remembers the answer and leaves the others out.
 2. Invariants:
    - The platform API, PostgreSQL, Redis, NATS and sign-in are always installed.
    - Skipping a part never deletes anything already in the cluster. Zero inline comments below this header.
*/
package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"

	"internal-developer-platform/src/infra/config"
)

const (
	partPortal       = "developer-portal"
	partMonitoring   = "grafana"
	partArgoCD       = "argocd"
	partScanner      = "trivy-scanner"
	partIngress      = "ingress-nginx"
	partMetrics      = "metrics-server"
	skippedPartsFile = "skipped-parts"
	skippedPartsKey  = "IDP_SKIPPED_PARTS"
)

type installPart struct {
	key, question string
	forwards      []string
}

var optionalParts = []installPart{
	{key: partPortal, question: "the web portal, the browser interface"},
	{key: partMonitoring, question: "monitoring with Grafana, Prometheus, Loki and Tempo, needed for logs, metrics and traces", forwards: []string{"tempo", "otel-collector"}},
	{key: partArgoCD, question: "Argo CD, needed to deploy from Git"},
	{key: partScanner, question: "the image scanner, without it deployments that scan images fail"},
	{key: partIngress, question: "the ingress controller, needed to reach apps by host name"},
	{key: partMetrics, question: "the metrics server, needed for autoscaling"},
}

var generatedSuffix = regexp.MustCompile(`-[2456789bcdfghkmt]{10}$`)

func skipped(part string) bool {
	return parseExcludedTargets(config.LoadCLISettings().SkippedParts)[part]
}

func askParts(a asker) {
	var left []string
	for _, part := range optionalParts {
		fallback := "y"
		if skipped(part.key) {
			fallback = "n"
		}
		if strings.HasPrefix(strings.ToLower(a.ask("Install "+part.question+"? (y/n)", fallback)), "n") {
			left = append(left, part.key)
		}
	}
	_ = os.Setenv(skippedPartsKey, strings.Join(left, ","))
}

func closedForwards(settings config.CLISettings) map[string]bool {
	closed := parseExcludedTargets(settings.ExcludedTargets)
	left := parseExcludedTargets(settings.SkippedParts)
	for _, part := range optionalParts {
		if !left[part.key] {
			continue
		}
		closed[part.key] = true
		for _, forward := range part.forwards {
			closed[forward] = true
		}
	}
	return closed
}

func rememberParts() error {
	return os.WriteFile(filepath.Join(runDir(), skippedPartsFile), []byte(config.LoadCLISettings().SkippedParts), 0o600)
}

func applyOverlay(root string) error {
	overlay := filepath.Join(root, "deploy", "k8s", "overlays", "dev")
	drop, err := skippedObjects(root)
	if err != nil {
		return err
	}
	rendered, err := exec.Command("kubectl", "kustomize", overlay).Output()
	if err != nil {
		return fmt.Errorf("render manifests: %w", err)
	}
	secrets, err := exec.Command("kubectl", "kustomize", filepath.Join(overlay, "secrets")).Output()
	if err != nil {
		return fmt.Errorf("render secret templates: %w", err)
	}
	objects, err := decodeObjects(bytes.Join([][]byte{secrets, rendered}, []byte("\n---\n")))
	if err != nil {
		return err
	}
	prepared, err := prepareObjects(objects, drop, secretExists)
	if err != nil {
		return err
	}
	kept, err := encodeObjects(prepared)
	if err != nil {
		return err
	}
	cmd := kubectlContextCmd("apply", "-f", "-", "--server-side", "--force-conflicts")
	cmd.Stdin, cmd.Stdout, cmd.Stderr = bytes.NewReader(kept), os.Stdout, os.Stderr
	return cmd.Run()
}

func skippedObjects(root string) (map[string]bool, error) {
	drop := map[string]bool{}
	if skipped(partPortal) {
		drop["Deployment/"+partPortal], drop["Service/"+partPortal] = true, true
	}
	if skipped(partScanner) {
		drop["Deployment/"+partScanner], drop["Service/"+partScanner] = true, true
	}
	if !skipped(partMonitoring) {
		return drop, nil
	}
	rendered, err := exec.Command("kubectl", "kustomize", filepath.Join(root, "deploy", "k8s", "base", "observability")).Output()
	if err != nil {
		return nil, fmt.Errorf("render monitoring manifests: %w", err)
	}
	objects, err := decodeObjects(rendered)
	for _, object := range objects {
		drop[objectKey(object)] = true
	}
	return drop, err
}

func withoutAutomatedSync(manifest []byte) ([]byte, error) {
	var application map[string]any
	if err := yaml.Unmarshal(manifest, &application); err != nil {
		return nil, fmt.Errorf("read Argo CD application: %w", err)
	}
	spec, _ := application["spec"].(map[string]any)
	if policy, ok := spec["syncPolicy"].(map[string]any); ok {
		delete(policy, "automated")
	}
	return yaml.Marshal(application)
}

func decodeObjects(manifest []byte) ([]map[string]any, error) {
	var objects []map[string]any
	decoder := yaml.NewDecoder(bytes.NewReader(manifest))
	for {
		var object map[string]any
		if err := decoder.Decode(&object); errors.Is(err, io.EOF) {
			return objects, nil
		} else if err != nil {
			return nil, fmt.Errorf("read manifests: %w", err)
		}
		if object != nil {
			objects = append(objects, object)
		}
	}
}

func objectKey(object map[string]any) string {
	metadata, _ := object["metadata"].(map[string]any)
	name, _ := metadata["name"].(string)
	return fmt.Sprintf("%v/%s", object["kind"], generatedSuffix.ReplaceAllString(name, ""))
}

func encodeObjects(objects []map[string]any) ([]byte, error) {
	var out bytes.Buffer
	encoder := yaml.NewEncoder(&out)
	for _, object := range objects {
		if err := encoder.Encode(object); err != nil {
			return nil, err
		}
	}
	return out.Bytes(), encoder.Close()
}

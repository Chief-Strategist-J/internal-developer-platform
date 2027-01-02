/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IDP CLUSTER QUESTIONS AND NETWORK SETUP

 1. Role:
    - Asks the person running `idp install` how the local cluster should be built, then builds it.
    - Standard network, or Cilium with Hubble Relay so the platform can show network flows.
 2. Invariants:
    - Enter keeps the shown default; without a terminal the defaults are used. An existing cluster is never rebuilt.
    - Downloaded tools are pinned and refused when their checksum differs. Zero inline comments below this header.
*/
package main

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

const (
	defaultHTTPPort      = "30080"
	defaultHTTPSPort     = "30443"
	networkStandard      = "standard"
	networkCilium        = "cilium"
	ciliumKindVersion    = "v0.33.0"
	ciliumCLIVersion     = "v0.20.3"
	defaultCiliumVersion = "1.20.6"
	ciliumNodeImage      = "kindest/node:v1.36.4@sha256:099e049362a1526b2db71494e1947aae99bd16290d7c895f2b7ea312e3cbfaed"
	ciliumReadyTimeout   = "10m"
	kindReleaseURL       = "https://github.com/kubernetes-sigs/kind/releases/download/%s/kind-linux-%s"
	ciliumReleaseURL     = "https://github.com/cilium/cilium-cli/releases/download/%s/cilium-linux-%s.tar.gz"
	clusterNameFile      = "cluster-name"
)

var kindChecksums = map[string]string{
	"amd64": "aee6151561422756b764a4ae28e7f44cda5af5a9eead3cc9985112b1de8d8e0d",
	"arm64": "20022bee6cfcd5086cb7234d218e3454e6090022f2a8f55d1fa7fcf42c3867a2",
}

var ciliumChecksums = map[string]string{
	"amd64": "b987ad0d195310d3fc96553aa7bcd41d1e97b64713ecdfee3eb48dd27e1ec7d7",
	"arm64": "fa1bd66b407ec205e88746fc0b17590a247f255bf71bb9dfb0008b14d158f68d",
}

type clusterChoice struct {
	name, network, httpPort, httpsPort, nodeImage, ciliumVersion string
}

type asker struct {
	in          *bufio.Reader
	interactive bool
}

func newAsker() asker {
	info, err := os.Stdin.Stat()
	return asker{in: bufio.NewReader(os.Stdin), interactive: err == nil && info.Mode()&os.ModeCharDevice != 0}
}

func (a asker) ask(question, fallback string) string {
	if !a.interactive {
		return fallback
	}
	fmt.Printf("%s [%s]: ", question, fallback)
	line, _ := a.in.ReadString('\n')
	if answer := strings.TrimSpace(line); answer != "" {
		return answer
	}
	return fallback
}

func askClusterChoice(a asker) clusterChoice {
	choice := clusterChoice{network: networkStandard, httpPort: defaultHTTPPort, httpsPort: defaultHTTPSPort}
	choice.name = a.ask("Cluster name (a new name creates a new cluster)", clusterName())
	askParts(a)
	if kindClusterExists(choice.name) {
		fmt.Printf("[INFO] '%s' already exists and keeps its network. To choose a network, run install again with a new name.\n", choice.name)
		return choice
	}
	answer := "1"
	if runtime.GOOS == "linux" {
		answer = a.ask("Cluster network: [1] standard  [2] Cilium with Hubble, needed to see network flows", answer)
	}
	if answer == "2" || strings.EqualFold(answer, networkCilium) {
		choice.network = networkCilium
		choice.nodeImage = a.ask("Kubernetes node image", ciliumNodeImage)
		choice.ciliumVersion = a.ask("Cilium version", defaultCiliumVersion)
	}
	choice.httpPort = a.ask("Port on this computer for HTTP", choice.httpPort)
	choice.httpsPort = a.ask("Port on this computer for HTTPS", choice.httpsPort)
	return choice
}

func kindManifest(choice clusterChoice) string {
	manifest := "kind: Cluster\napiVersion: kind.x-k8s.io/v1alpha4\n"
	if choice.network == networkCilium {
		manifest += "networking:\n  disableDefaultCNI: true\n"
	}
	return manifest + fmt.Sprintf(`nodes:
- role: control-plane
  extraPortMappings:
  - containerPort: 30080
    hostPort: %s
    listenAddress: 127.0.0.1
    protocol: TCP
  - containerPort: 30443
    hostPort: %s
    listenAddress: 127.0.0.1
    protocol: TCP
`, choice.httpPort, choice.httpsPort)
}

func createKindCluster(choice clusterChoice) error {
	fmt.Printf("[INFO] Creating Kind cluster '%s'...\n", choice.name)
	bin, args := "kind", []string{"create", "cluster", "--name", choice.name, "--config=-"}
	if choice.network == networkCilium {
		pinned, err := pinnedTool("kind-"+ciliumKindVersion, fmt.Sprintf(kindReleaseURL, ciliumKindVersion, runtime.GOARCH), kindChecksums[runtime.GOARCH])
		if err != nil {
			return err
		}
		bin, args = pinned, append(args, "--image", choice.nodeImage)
	}
	cmd := exec.Command(bin, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = strings.NewReader(kindManifest(choice)), os.Stdout, os.Stderr
	return cmd.Run()
}

func installCilium(choice clusterChoice) error {
	dir := filepath.Join(runDir(), "bin")
	name := "cilium-" + ciliumCLIVersion + ".tar.gz"
	archive, err := pinnedTool(name, fmt.Sprintf(ciliumReleaseURL, ciliumCLIVersion, runtime.GOARCH), ciliumChecksums[runtime.GOARCH])
	if err != nil {
		return err
	}
	if err = runStreamed("tar", "-xzf", archive, "-C", dir, "cilium"); err != nil {
		return err
	}
	cli, context := filepath.Join(dir, "cilium"), "kind-"+choice.name
	if kubectlContextCmd("get", "daemonset/cilium", "-n", "kube-system").Run() != nil {
		err = runStreamed(cli, "install", "--context", context, "--version", choice.ciliumVersion,
			"--set", "cni.exclusive=false", "--set", "socketLB.hostNamespaceOnly=true", "--set", "hubble.relay.enabled=true")
		if err != nil {
			return err
		}
	}
	if err = runStreamed(cli, "status", "--context", context, "--wait", "--wait-duration", ciliumReadyTimeout); err != nil {
		return err
	}
	fmt.Println("[INFO] Network flows: run 'kubectl -n kube-system port-forward svc/hubble-relay 4245:80', then save that address as the Hubble connection in the portal.")
	return nil
}

func networkFile(cluster string) string {
	return filepath.Join(runDir(), "network-"+cluster)
}

func rememberChoice(choice clusterChoice) error {
	if err := rememberCluster(choice.name); err != nil {
		return err
	}
	if choice.network == networkCilium {
		if err := os.WriteFile(networkFile(choice.name), []byte(choice.ciliumVersion), 0o600); err != nil {
			return err
		}
	}
	return rememberParts()
}

// A Cilium cluster is recorded as soon as it exists, so a failed Cilium install is finished by the next run.
func savedNetwork(cluster string) (string, string) {
	version, err := os.ReadFile(networkFile(cluster))
	if err != nil {
		return networkStandard, ""
	}
	return networkCilium, strings.TrimSpace(string(version))
}

func pinnedTool(name, url, checksum string) (string, error) {
	if checksum == "" {
		return "", fmt.Errorf("no pinned checksum for %s on %s", name, runtime.GOARCH)
	}
	path := filepath.Join(runDir(), "bin", name)
	if fileMatches(path, checksum) {
		return path, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	if err := runStreamed("curl", "-fsSL", "-o", path, url); err != nil {
		return "", err
	}
	if !fileMatches(path, checksum) {
		return "", fmt.Errorf("checksum mismatch for %s", name)
	}
	return path, os.Chmod(path, 0o755)
}

func fileMatches(path, checksum string) bool {
	file, err := os.Open(path)
	if err != nil {
		return false
	}
	defer func() { _ = file.Close() }()
	sum := sha256.New()
	if _, err = io.Copy(sum, file); err != nil {
		return false
	}
	return hex.EncodeToString(sum.Sum(nil)) == checksum
}

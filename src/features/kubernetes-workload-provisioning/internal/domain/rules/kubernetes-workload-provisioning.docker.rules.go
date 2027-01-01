/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DOCKER HOST VALIDATION RULES (V.3 role 05)

 1. Role:
    - Pure validation and conversion rules for the Docker host API: ids, names, endpoints, image references, resources, create requests.
 2. Invariants:
    - Patterns and limits come from the contracts constants; endpoint addresses must match an allow-list from configuration (empty list rejects everything).
    - Privileged mode, host networking and host bind mounts are not expressible in any accepted request.
    - Zero inline comments below this header.
*/
package rules

import (
	"fmt"
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

const (
	dockerNanoPerCPU   = int64(1_000_000_000)
	dockerNanoPerMilli = int64(1_000_000)
	dockerKi           = int64(1) << 10
	dockerMi           = int64(1) << 20
	dockerGi           = int64(1) << 30
	dockerTi           = int64(1) << 40
	dockerMaxPort      = 65535
	dockerUnixPrefix   = "/"
)

var (
	dockerHostIDRe    = regexp.MustCompile(contracts.DockerHostIDPattern)
	dockerHostNameRe  = regexp.MustCompile(contracts.DockerHostNamePattern)
	dockerObjectIDRe  = regexp.MustCompile(contracts.DockerObjectIDPattern)
	dockerNameRe      = regexp.MustCompile(contracts.DockerResourceNameRegexp)
	dockerVolumeRe    = regexp.MustCompile(contracts.DockerVolumeNameRegexp)
	dockerEnvKeyRe    = regexp.MustCompile(contracts.DockerEnvKeyPattern)
	dockerTagRe       = regexp.MustCompile(contracts.DockerImageTagPattern)
	dockerDigestRe    = regexp.MustCompile(contracts.DockerDigestPattern)
	dockerCPURe       = regexp.MustCompile(contracts.DockerCPUPattern)
	dockerMemoryRe    = regexp.MustCompile(contracts.DockerMemoryPattern)
	dockerPlatformRe  = regexp.MustCompile(contracts.DockerPlatformPattern)
	dockerRegistryRe  = regexp.MustCompile(contracts.DockerRegistryIDPattern)
	dockerSignals     = map[string]bool{"SIGKILL": true, "SIGTERM": true, "SIGINT": true, "SIGHUP": true, "SIGUSR1": true, "SIGUSR2": true}
	dockerDrivers     = map[string]bool{contracts.DockerNetworkDriverBridge: true, contracts.DockerNetworkDriverOverlay: true, contracts.DockerNetworkDriverMacvlan: true, contracts.DockerNetworkDriverIPvlan: true}
	dockerRestartToEn = map[string]string{contracts.DockerRestartNo: "no", contracts.DockerRestartAlways: "always", contracts.DockerRestartOnFailure: "on-failure", contracts.DockerRestartUnlessStopped: "unless-stopped"}
)

func dockerInvalid(format string, args ...any) error {
	return sharedErrors.NewValidationError(fmt.Sprintf(format, args...))
}

func DockerValidateHostID(id string) error {
	if !dockerHostIDRe.MatchString(id) {
		return dockerInvalid("hostId must match %s", contracts.DockerHostIDPattern)
	}
	return nil
}

func DockerValidateObjectID(id string) error {
	if !dockerObjectIDRe.MatchString(id) {
		return dockerInvalid("object id must match %s", contracts.DockerObjectIDPattern)
	}
	return nil
}

func DockerValidateHostName(name string) error {
	if !dockerHostNameRe.MatchString(name) {
		return dockerInvalid("name must match %s", contracts.DockerHostNamePattern)
	}
	return nil
}

func DockerValidateLabels(labels map[string]string) error {
	if len(labels) > contracts.DockerMaxHostLabels {
		return dockerInvalid("labels allow at most %d entries", contracts.DockerMaxHostLabels)
	}
	for k, v := range labels {
		if k == "" || len(v) > contracts.DockerMaxLabelValueLen {
			return dockerInvalid("label %q is empty or its value exceeds %d characters", k, contracts.DockerMaxLabelValueLen)
		}
	}
	return nil
}

func DockerValidateSecretRef(ref *contracts.SecretRef) error {
	if ref != nil && strings.TrimSpace(ref.Path) == "" {
		return dockerInvalid("secret reference path is required")
	}
	return nil
}

func DockerValidateEndpoint(ep contracts.DockerHostEndpoint, p contracts.DockerParams) error {
	u, err := url.Parse(strings.TrimSpace(ep.Address))
	if err != nil || ep.Address == "" {
		return dockerInvalid("endpoint address is not a valid URL")
	}
	switch ep.Type {
	case contracts.DockerEndpointUnixSocket:
		return dockerValidateUnix(u, p.AllowedUnixSockets)
	case contracts.DockerEndpointTCPTLS:
		return dockerValidateTCP(u, p.AllowedTCPHosts)
	case contracts.DockerEndpointSSH, contracts.DockerEndpointAgent:
		return sharedErrors.NewRuleViolationError("DOCKER_ENDPOINT_TYPE_UNSUPPORTED", "endpoint type "+ep.Type+" is not supported by this platform build")
	}
	return dockerInvalid("endpoint type must be one of UNIX_SOCKET, TCP_TLS, SSH, AGENT")
}

func dockerValidateUnix(u *url.URL, allowed []string) error {
	if u.Scheme != contracts.DockerSchemeUnix || !strings.HasPrefix(u.Path, dockerUnixPrefix) || u.Host != "" {
		return dockerInvalid("UNIX_SOCKET address must look like unix:///absolute/path")
	}
	if !containsString(allowed, u.Path) {
		return sharedErrors.NewRuleViolationError("DOCKER_ENDPOINT_NOT_ALLOWED", "unix socket path is not on the server allow-list (kubernetes.docker.allowed_unix_sockets is server-admin configuration and empty by default); ask the platform administrator to allow it")
	}
	return nil
}

func dockerValidateTCP(u *url.URL, allowed []string) error {
	port, perr := strconv.Atoi(u.Port())
	if u.Scheme != contracts.DockerSchemeTCP || u.Hostname() == "" || perr != nil || port < 1 || port > dockerMaxPort {
		return dockerInvalid("TCP_TLS address must look like tcp://host:port")
	}
	if !containsString(allowed, u.Hostname()) {
		return sharedErrors.NewRuleViolationError("DOCKER_ENDPOINT_NOT_ALLOWED", "tcp host is not on the server allow-list (kubernetes.docker.allowed_tcp_hosts is server-admin configuration and empty by default); ask the platform administrator to allow it")
	}
	return nil
}

func containsString(list []string, v string) bool {
	for _, item := range list {
		if item == v {
			return true
		}
	}
	return false
}

func DockerEndpointNetAddr(address string) (scheme, target string) {
	u, err := url.Parse(address)
	if err != nil {
		return "", ""
	}
	if u.Scheme == contracts.DockerSchemeUnix {
		return u.Scheme, u.Path
	}
	return u.Scheme, net.JoinHostPort(u.Hostname(), u.Port())
}

func DockerParseLabelFilter(raw string) (string, string, error) {
	if raw == "" {
		return "", "", nil
	}
	k, v, ok := strings.Cut(raw, "=")
	if !ok || k == "" {
		return "", "", dockerInvalid("label filter must be key=value")
	}
	return k, v, nil
}

func DockerValidateImageRef(ref contracts.ImageRef) error {
	if ref.Repository == "" || len(ref.Repository) > contracts.DockerMaxImageRepoLen || strings.ContainsAny(ref.Repository, " \t\n@") {
		return dockerInvalid("image.repository is required, at most %d characters, without whitespace or @", contracts.DockerMaxImageRepoLen)
	}
	if ref.Tag == "" && ref.Digest == "" {
		return dockerInvalid("image requires a tag or a digest")
	}
	if ref.Tag != "" && !dockerTagRe.MatchString(ref.Tag) {
		return dockerInvalid("image.tag must match %s", contracts.DockerImageTagPattern)
	}
	if ref.Digest != "" && !dockerDigestRe.MatchString(ref.Digest) {
		return dockerInvalid("image.digest must match %s", contracts.DockerDigestPattern)
	}
	return nil
}

func DockerImageReference(ref contracts.ImageRef) string {
	if ref.Digest != "" {
		return ref.Repository + "@" + ref.Digest
	}
	return ref.Repository + ":" + ref.Tag
}

func DockerParseImageReference(s string) contracts.ImageRef {
	if dockerDigestRe.MatchString(s) {
		return contracts.ImageRef{Repository: s, Digest: s}
	}
	if repo, digest, ok := strings.Cut(s, "@"); ok {
		return contracts.ImageRef{Repository: repo, Digest: digest}
	}
	slash := strings.LastIndex(s, "/")
	if colon := strings.LastIndex(s, ":"); colon > slash {
		return contracts.ImageRef{Repository: s[:colon], Tag: s[colon+1:]}
	}
	return contracts.ImageRef{Repository: s}
}

func DockerParseCPU(s string) (int64, error) {
	if !dockerCPURe.MatchString(s) {
		return 0, dockerInvalid("resources.cpu must match %s", contracts.DockerCPUPattern)
	}
	if milli, ok := strings.CutSuffix(s, "m"); ok {
		n, _ := strconv.ParseInt(milli, 10, 64)
		return n * dockerNanoPerMilli, nil
	}
	f, _ := strconv.ParseFloat(s, 64)
	return int64(f * float64(dockerNanoPerCPU)), nil
}

func DockerParseMemory(s string) (int64, error) {
	m := dockerMemoryRe.FindStringSubmatch(s)
	if m == nil {
		return 0, dockerInvalid("resources.memory must match %s", contracts.DockerMemoryPattern)
	}
	n, err := strconv.ParseInt(m[1], 10, 64)
	if err != nil {
		return 0, dockerInvalid("resources.memory is out of range")
	}
	unit := map[string]int64{"Ki": dockerKi, "Mi": dockerMi, "Gi": dockerGi, "Ti": dockerTi}[m[2]]
	return n * unit, nil
}

func DockerEngineRestartPolicy(api string) (string, error) {
	if api == "" {
		return dockerRestartToEn[contracts.DockerRestartNo], nil
	}
	name, ok := dockerRestartToEn[api]
	if !ok {
		return "", dockerInvalid("restartPolicy must be one of NO, ALWAYS, ON_FAILURE, UNLESS_STOPPED")
	}
	return name, nil
}

func DockerAPIRestartPolicy(engine string) string {
	for api, en := range dockerRestartToEn {
		if en == engine {
			return api
		}
	}
	return contracts.DockerRestartNo
}

func DockerValidateSignal(sig string) error {
	if sig != "" && !dockerSignals[sig] {
		return dockerInvalid("signal is not one of the allowed signals")
	}
	return nil
}

func DockerValidatePorts(ports []contracts.PortMapping) error {
	if len(ports) > contracts.DockerMaxPorts {
		return dockerInvalid("ports allow at most %d entries", contracts.DockerMaxPorts)
	}
	for _, p := range ports {
		if p.ContainerPort < 1 || p.ContainerPort > dockerMaxPort || p.HostPort < 0 || p.HostPort > dockerMaxPort {
			return dockerInvalid("port numbers must be between 1 and %d", dockerMaxPort)
		}
		if p.Protocol != "TCP" && p.Protocol != "UDP" {
			return dockerInvalid("port protocol must be TCP or UDP")
		}
	}
	return nil
}

func DockerValidateMounts(mounts []contracts.ContainerMount) error {
	if len(mounts) > contracts.DockerMaxMounts {
		return dockerInvalid("mounts allow at most %d entries", contracts.DockerMaxMounts)
	}
	for _, m := range mounts {
		if !strings.HasPrefix(m.Target, dockerUnixPrefix) || len(m.Target) < 2 {
			return dockerInvalid("mount target must be an absolute path")
		}
		if m.Type != contracts.DockerMountVolume && m.Type != contracts.DockerMountTmpfs {
			return dockerInvalid("mount type must be VOLUME or TMPFS; host bind mounts are not supported")
		}
		if m.Type == contracts.DockerMountVolume && !dockerVolumeRe.MatchString(m.Source) {
			return dockerInvalid("volume mount source must be a volume name")
		}
	}
	return nil
}

func DockerValidateCreateContainer(req contracts.CreateContainerRequest) error {
	if !dockerNameRe.MatchString(req.Name) {
		return dockerInvalid("name must match %s", contracts.DockerResourceNameRegexp)
	}
	if err := DockerValidateImageRef(req.Image); err != nil {
		return err
	}
	if req.RegistryID != "" {
		return sharedErrors.NewRuleViolationError("DOCKER_REGISTRY_CREDENTIALS_UNSUPPORTED", "registryId is not supported yet; pre-pull the image or use a public registry").At("registryId")
	}
	if err := dockerValidateCreateLimits(req); err != nil {
		return err
	}
	if _, err := DockerEngineRestartPolicy(req.RestartPolicy); err != nil {
		return err
	}
	if err := DockerValidatePorts(req.Ports); err != nil {
		return err
	}
	if err := DockerValidateMounts(req.Mounts); err != nil {
		return err
	}
	return DockerValidateLabels(req.Labels)
}

func dockerValidateCreateLimits(req contracts.CreateContainerRequest) error {
	if len(req.Env) > contracts.DockerMaxEnv || len(req.NetworkIDs) > contracts.DockerMaxNetworks || len(req.Command) > contracts.DockerMaxCommand {
		return dockerInvalid("env, networkIds or command exceed their maximum length")
	}
	for _, e := range req.Env {
		if !dockerEnvKeyRe.MatchString(e.Key) || (e.Value == nil) == (e.SecretRef == nil) {
			return dockerInvalid("each env entry needs a valid key and exactly one of value or secretRef")
		}
		if e.Value != nil && len(*e.Value) > contracts.DockerMaxEnvValueLen {
			return dockerInvalid("env value exceeds %d characters", contracts.DockerMaxEnvValueLen)
		}
		if err := DockerValidateSecretRef(e.SecretRef); err != nil {
			return err
		}
	}
	for _, id := range req.NetworkIDs {
		if err := DockerValidateObjectID(id); err != nil {
			return err
		}
	}
	return dockerValidateResources(req.Resources)
}

func dockerValidateResources(r *contracts.ResourceSpec) error {
	if r == nil {
		return nil
	}
	if r.CPU != "" {
		if _, err := DockerParseCPU(r.CPU); err != nil {
			return err
		}
	}
	if r.Memory != "" {
		if _, err := DockerParseMemory(r.Memory); err != nil {
			return err
		}
	}
	return nil
}

func DockerValidateCreateNetwork(req contracts.CreateNetworkRequest) error {
	if !dockerNameRe.MatchString(req.Name) {
		return dockerInvalid("name must match %s", contracts.DockerResourceNameRegexp)
	}
	if req.Driver != "" && !dockerDrivers[req.Driver] {
		return dockerInvalid("driver must be one of bridge, overlay, macvlan, ipvlan")
	}
	return DockerValidateLabels(req.Labels)
}

func DockerValidateCreateVolume(req contracts.CreateVolumeRequest) error {
	if !dockerVolumeRe.MatchString(req.Name) {
		return dockerInvalid("name must match %s", contracts.DockerVolumeNameRegexp)
	}
	if len(req.DriverOptions) > contracts.DockerMaxDriverOptions {
		return dockerInvalid("driverOptions allow at most %d entries", contracts.DockerMaxDriverOptions)
	}
	return DockerValidateLabels(req.Labels)
}

func DockerValidatePull(req contracts.PullImageRequest) error {
	if err := DockerValidateImageRef(req.Image); err != nil {
		return err
	}
	if req.RegistryID != "" {
		if !dockerRegistryRe.MatchString(req.RegistryID) {
			return dockerInvalid("registryId must match %s", contracts.DockerRegistryIDPattern)
		}
		return sharedErrors.NewRuleViolationError("DOCKER_REGISTRY_CREDENTIALS_UNSUPPORTED", "registryId is not supported yet; use a public registry").At("registryId")
	}
	if req.Platform != "" && !dockerPlatformRe.MatchString(req.Platform) {
		return dockerInvalid("platform must match %s", contracts.DockerPlatformPattern)
	}
	return nil
}

func DockerValidateNetworkAttach(containerID string, aliases []string) error {
	if err := DockerValidateObjectID(containerID); err != nil {
		return err
	}
	if len(aliases) > contracts.DockerMaxAliases {
		return dockerInvalid("aliases allow at most %d entries", contracts.DockerMaxAliases)
	}
	return nil
}

func DockerValidateName(name string) error {
	if !dockerNameRe.MatchString(name) {
		return dockerInvalid("name must match %s", contracts.DockerResourceNameRegexp)
	}
	return nil
}

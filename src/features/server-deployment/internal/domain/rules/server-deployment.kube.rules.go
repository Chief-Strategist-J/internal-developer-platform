/*
ALGORITHM & ARCHITECTURE BLUEPRINT: KUBERNETES (K3S) MANIFESTS AND COMMANDS (V.3 role 05)

 1. Role:
    - Manifests of applications and of the chosen web server on a k3s server, and the commands that apply, check and remove them.
 2. Invariants:
    - The web server pod uses the host network, so sites forward to 127.0.0.1 exactly as without kubernetes.
    - Proxied applications are NodePort services that k3s binds to loopback; only "none" publishes a port to the network.
    - Images are imported into k3s from docker, never pulled from a registry.
*/
package rules

import (
	"encoding/json"
	"path"
	"strconv"
	"strings"

	"internal-developer-platform/src/features/server-deployment/internal/contracts"
)

const (
	nginxConfMount = "/etc/nginx/conf.d"
	webComponent   = "app.kubernetes.io/component=web-server"
)

// KubeConfig moves every site file into the directory that becomes the web server's ConfigMap.
func KubeConfig(cfg contracts.Config, web string) contracts.Config {
	cfg.ProxyConfDir = path.Join(cfg.ProxyConfDir, "k3s")
	dir := path.Join(cfg.ProxyConfDir, web)
	cfg.NginxConfDir, cfg.ApacheConfDir, cfg.TraefikConfDir = dir, dir, dir
	return cfg
}

// KubeName is the resource name of an application; kubernetes names allow no underscore.
func KubeName(appID string) string {
	return strings.ToLower(strings.ReplaceAll(CertName(appID), "_", "-"))
}

func kubectl(cfg contracts.Config, argv ...string) []string {
	return append([]string{"k3s", "kubectl", "-n", cfg.KubeNamespace}, argv...)
}

func KubeApply() []string { return []string{"k3s", "kubectl", "apply", "-f", "-"} }

func KubeRolloutStatus(cfg contracts.Config, name string) []string {
	return kubectl(cfg, "rollout", "status", "deployment", name, "--timeout="+strconv.Itoa(cfg.CommandTimeoutSeconds)+"s")
}

// kubeReload publishes the config directory as the ConfigMap, restarts only when it changed and waits for the pod.
func kubeReload(cfg contracts.Config, web string) []string {
	const script = `out=$(k3s kubectl -n "$1" create configmap "$0" --from-file="$2" --dry-run=client -o yaml | k3s kubectl apply -f -) || exit 1; ` +
		`case "$out" in *unchanged) ;; *) k3s kubectl -n "$1" rollout restart deployment "$0" || exit 1 ;; esac; ` +
		`k3s kubectl -n "$1" rollout status deployment "$0" --timeout="$3"`
	return []string{"sh", "-c", script, ContainerName(web), cfg.KubeNamespace, ConfDir(cfg, web), strconv.Itoa(cfg.CommandTimeoutSeconds) + "s"}
}

// kubeValidate checks the config with the image the pod runs, before the ConfigMap changes; traefik has no checker.
func kubeValidate(cfg contracts.Config, web string) []string {
	switch web {
	case contracts.WebCaddy, contracts.WebHAProxy, contracts.WebEnvoy:
		return containerValidate(cfg, web)
	case contracts.WebNginx, contracts.WebApache:
		dir := ConfDir(cfg, web)
		target, test := nginxConfMount, []string{"nginx", "-t"}
		if web == contracts.WebApache {
			target, test = dir, []string{"httpd", "-t", "-f", path.Join(dir, "httpd.conf")}
		}
		argv := []string{"docker", "run", "--rm", "--network", "host", "-v", dir + ":" + target + ":ro", "-v", cfg.CertDir + ":" + cfg.CertDir + ":ro", Image(cfg, web)}
		return append(argv, test...)
	}
	return nil
}

// Commands are how a config change is checked, applied and proven on a server.
func Commands(cfg contracts.Config, web string, kube bool) (validate, reload, health []string) {
	if !kube {
		return ValidateCommand(cfg, web), ReloadCommand(cfg, web), HealthCommand(web)
	}
	return kubeValidate(cfg, web), kubeReload(cfg, web), KubeRolloutStatus(cfg, ContainerName(web))
}

// ApacheMain is the whole httpd.conf of the apache pod; the official image enables no proxy or TLS module.
func ApacheMain(cfg contracts.Config) (file, content string) {
	dir := ConfDir(cfg, contracts.WebApache)
	lines := []string{`ServerRoot "/usr/local/apache2"`}
	for _, mod := range []string{"mpm_event", "authz_core", "unixd", "log_config", "headers", "proxy", "proxy_http", "socache_shmcb", "ssl"} {
		lines = append(lines, "LoadModule "+mod+"_module modules/mod_"+mod+".so")
	}
	lines = append(lines, "User daemon", "Group daemon", "ServerName localhost", "ErrorLog /proc/self/fd/2",
		"Listen "+strconv.Itoa(cfg.NginxListenPort), "Listen "+strconv.Itoa(cfg.HTTPSListenPort),
		"IncludeOptional "+dir+"/idp-*.conf", "")
	return path.Join(dir, "httpd.conf"), strings.Join(lines, "\n")
}

func manifest(items ...m) string {
	// Strings, numbers, slices and maps always marshal.
	out, _ := json.Marshal(m{"apiVersion": "v1", "kind": "List", "items": items})
	return string(out)
}

func namespace(cfg contracts.Config) m {
	return m{"apiVersion": "v1", "kind": "Namespace", "metadata": m{"name": cfg.KubeNamespace}}
}

func deployment(cfg contracts.Config, name string, labels, strategy, annotations, pod m) m {
	return m{
		"apiVersion": "apps/v1", "kind": "Deployment",
		"metadata": m{"name": name, "namespace": cfg.KubeNamespace, "labels": labels},
		"spec": m{
			"replicas": 1, "strategy": strategy, "selector": m{"matchLabels": labels},
			"minReadySeconds": cfg.StartupCheckSeconds,
			"template":        m{"metadata": m{"labels": labels, "annotations": annotations}, "spec": pod},
		},
	}
}

// KubeWebManifest runs the chosen web server on the node's network with its config mounted from a ConfigMap.
func KubeWebManifest(cfg contracts.Config, web string) string {
	name, mount := ContainerName(web), ConfDir(cfg, web)
	container := m{"name": "web", "image": Image(cfg, web), "imagePullPolicy": "IfNotPresent"}
	switch web {
	case contracts.WebNginx:
		mount = nginxConfMount
	case contracts.WebApache:
		file, _ := ApacheMain(cfg)
		container["command"] = []string{"httpd-foreground", "-f", file}
	case contracts.WebTraefik:
		container["args"] = serverCommand(cfg, web)
	default:
		container["command"] = serverCommand(cfg, web)
	}
	container["volumeMounts"] = []m{{"name": "config", "mountPath": mount, "readOnly": true}, {"name": "certs", "mountPath": cfg.CertDir, "readOnly": true}}
	labels := m{"app.kubernetes.io/component": "web-server", "idp.web": web}
	return manifest(namespace(cfg), deployment(cfg, name, labels, m{"type": "Recreate"}, m{}, m{
		"hostNetwork": true, "dnsPolicy": "ClusterFirstWithHostNet", "securityContext": m{"runAsUser": 0},
		"containers": []m{container},
		"volumes":    []m{{"name": "config", "configMap": m{"name": name}}, {"name": "certs", "hostPath": m{"path": cfg.CertDir}}},
	}))
}

// KubeAppManifest is one release; exposed publishes the container port itself because no web server is in front.
func KubeAppManifest(cfg contracts.Config, appID, image, releaseID string, port int, exposed bool) string {
	name, kind := KubeName(appID), "NodePort"
	if exposed {
		kind = "LoadBalancer"
	}
	labels := m{"idp.app": appID}
	rolling := m{"type": "RollingUpdate", "rollingUpdate": m{"maxUnavailable": 0, "maxSurge": 1}}
	return manifest(namespace(cfg),
		deployment(cfg, name, labels, rolling, m{"idp.release": releaseID}, m{"containers": []m{{
			"name": "app", "image": image, "imagePullPolicy": "Never", "ports": []m{{"containerPort": port}},
		}}}),
		m{"apiVersion": "v1", "kind": "Service", "metadata": m{"name": name, "namespace": cfg.KubeNamespace, "labels": labels},
			"spec": m{"type": kind, "selector": labels, "ports": []m{{"port": port, "targetPort": port}}}},
	)
}

// KubeExists prints the deployment name when the application already runs on kubernetes.
func KubeExists(cfg contracts.Config, appID string) []string {
	return kubectl(cfg, "get", "deployment", KubeName(appID), "--ignore-not-found", "-o", "name")
}

// KubeAddress waits until the port answers on the node and prints it, or nothing for an exposed service.
func KubeAddress(cfg contracts.Config, appID string, exposed bool) []string {
	if exposed {
		// Pending forever when another service already holds the port.
		return kubectl(cfg, "wait", "--for=jsonpath={.status.loadBalancer.ingress}", "service/"+KubeName(appID), "--timeout="+strconv.Itoa(cfg.CommandTimeoutSeconds)+"s")
	}
	return kubectl(cfg, "get", "service", KubeName(appID), "-o", "jsonpath={.spec.ports[0].nodePort}")
}

func KubeUndo(cfg contracts.Config, appID string) []string {
	return kubectl(cfg, "rollout", "undo", "deployment", KubeName(appID))
}

func KubeRemove(cfg contracts.Config, appID string) []string {
	return kubectl(cfg, "delete", "deployment,service", "-l", "idp.app="+appID, "--ignore-not-found")
}

func KubeRemoveWeb(cfg contracts.Config, web string) []string {
	return kubectl(cfg, "delete", "deployment", ContainerName(web), "--ignore-not-found")
}

func KubeLogs(cfg contracts.Config, appID string, lines int) []string {
	return kubectl(cfg, "logs", "deployment/"+KubeName(appID), "--tail="+strconv.Itoa(lines))
}

// ImportImage copies a docker image into the containerd of k3s.
func ImportImage(image string) []string {
	return []string{"sh", "-c", `docker save "$0" | k3s ctr images import -`, image}
}

// RemoveImage drops an imported image; containerd stores docker's short names under docker.io.
func RemoveImage(image string) []string {
	return []string{"k3s", "ctr", "images", "rm", "docker.io/" + image}
}

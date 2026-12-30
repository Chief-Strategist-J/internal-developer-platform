/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CONTAINER AND SINGLE-CONFIG PROXIES (V.3 role 05)

 1. Role:
    - Which web servers run as containers or read one config, and the config of caddy, haproxy, envoy and lighttpd.
 2. Invariants:
    - A single config is rendered from every site of the server, sorted by application, so one change never drops another site.
*/
package rules

import (
	"cmp"
	"encoding/json"
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"

	"internal-developer-platform/src/features/server-deployment/internal/contracts"
)

func Containerised(web string) bool {
	switch web {
	case contracts.WebTraefik, contracts.WebCaddy, contracts.WebHAProxy, contracts.WebEnvoy:
		return true
	}
	return false
}

// SharedConfig reports whether all sites live in one file.
func SharedConfig(web string) bool {
	switch web {
	case contracts.WebCaddy, contracts.WebHAProxy, contracts.WebEnvoy, contracts.WebLighttpd:
		return true
	}
	return false
}

func ContainerName(web string) string { return "idp-" + web }

func Image(cfg contracts.Config, web string) string {
	switch web {
	case contracts.WebTraefik:
		return cfg.TraefikImage
	case contracts.WebCaddy:
		return cfg.CaddyImage
	case contracts.WebHAProxy:
		return cfg.HAProxyImage
	case contracts.WebEnvoy:
		return cfg.EnvoyImage
	case contracts.WebNginx:
		return cfg.NginxImage
	case contracts.WebApache:
		return cfg.ApacheImage
	}
	return ""
}

// ConfDir is the directory a containerised server mounts.
func ConfDir(cfg contracts.Config, web string) string {
	if web == contracts.WebTraefik {
		return cfg.TraefikConfDir
	}
	return path.Join(cfg.ProxyConfDir, web)
}

func sharedPath(cfg contracts.Config, web string) string {
	switch web {
	case contracts.WebCaddy:
		return path.Join(ConfDir(cfg, web), "Caddyfile")
	case contracts.WebHAProxy:
		return path.Join(ConfDir(cfg, web), "haproxy.cfg")
	case contracts.WebEnvoy:
		return path.Join(ConfDir(cfg, web), "envoy.yaml")
	}
	return path.Join(cfg.LighttpdConfDir, "idp.conf")
}

func mounts(cfg contracts.Config, web string) []string {
	dir := ConfDir(cfg, web)
	out := []string{"--user", "root", "-v", dir + ":" + dir + ":ro", "-v", cfg.CertDir + ":" + cfg.CertDir + ":ro"}
	if web == contracts.WebEnvoy {
		out = append(out, "-e", "ENVOY_UID=0")
	}
	return out
}

// ContainerRun starts the long running container of a containerised server.
func ContainerRun(cfg contracts.Config, web string) []string {
	argv := append([]string{"docker", "run", "-d", "--name", ContainerName(web), "--restart", "unless-stopped", "--network", "host"}, mounts(cfg, web)...)
	return append(append(argv, Image(cfg, web)), serverCommand(cfg, web)...)
}

// serverCommand is what the image of a containerised server runs.
func serverCommand(cfg contracts.Config, web string) []string {
	switch web {
	case contracts.WebCaddy:
		return []string{"caddy", "run", "--config", sharedPath(cfg, web), "--adapter", "caddyfile"}
	case contracts.WebHAProxy:
		return []string{"haproxy", "-W", "-db", "-f", sharedPath(cfg, web)}
	case contracts.WebEnvoy:
		return []string{"envoy", "-c", sharedPath(cfg, web)}
	}
	return []string{"--providers.file.directory=" + cfg.TraefikConfDir, "--providers.file.watch=true",
		"--entrypoints.web.address=:" + strconv.Itoa(cfg.NginxListenPort), "--entrypoints.websecure.address=:" + strconv.Itoa(cfg.HTTPSListenPort)}
}

func containerValidate(cfg contracts.Config, web string) []string {
	argv := append([]string{"docker", "run", "--rm", "--network", "host"}, mounts(cfg, web)...)
	argv = append(argv, Image(cfg, web))
	switch web {
	case contracts.WebCaddy:
		return append(argv, "caddy", "validate", "--config", sharedPath(cfg, web), "--adapter", "caddyfile")
	case contracts.WebHAProxy:
		return append(argv, "haproxy", "-c", "-f", sharedPath(cfg, web))
	}
	return append(argv, "envoy", "--mode", "validate", "-c", sharedPath(cfg, web))
}

// RenewHook is certbot's deploy hook: it reloads whichever web server is running after a renewal.
func RenewHook(cfg contracts.Config) (file, script string) {
	lines := []string{"#!/bin/sh"}
	for _, web := range []string{contracts.WebNginx, contracts.WebApache, contracts.WebLighttpd, contracts.WebHAProxy, contracts.WebCaddy, contracts.WebEnvoy} {
		lines = append(lines, Quote(ReloadCommand(cfg, web))+" 2>/dev/null")
	}
	lines = append(lines, Quote(kubectl(cfg, "rollout", "restart", "deployment", "-l", webComponent))+" 2>/dev/null")
	lines = append(lines, "touch -c "+Quote([]string{cfg.TraefikConfDir})+"/idp-*.yml 2>/dev/null", "true", "")
	return path.Join(cfg.CertDir, "renewal-hooks", "deploy", "idp-reload.sh"), strings.Join(lines, "\n")
}

// KeyLink makes haproxy find the private key next to the certificate it loads.
func KeyLink(cfg contracts.Config, appID string) []string {
	return []string{"ln", "-sfn", "privkey.pem", CertPath(cfg, appID) + ".key"}
}

// RenderShared renders the one config of a SharedConfig server.
func RenderShared(cfg contracts.Config, web string, sites []Site) string {
	sites = slices.Clone(sites)
	slices.SortFunc(sites, func(a, b Site) int { return cmp.Compare(a.AppID, b.AppID) })
	switch web {
	case contracts.WebCaddy:
		return caddyConfig(cfg, sites)
	case contracts.WebHAProxy:
		return haproxyConfig(cfg, sites)
	case contracts.WebEnvoy:
		return envoyConfig(cfg, sites)
	}
	return lighttpdConfig(cfg, sites)
}

func caddyConfig(cfg contracts.Config, sites []Site) string {
	out := "{\n    auto_https off\n}\n"
	block := func(s Site) string {
		body := ""
		if cfg.ACMEHTTPPort > 0 {
			body = fmt.Sprintf("    handle %s* {\n        reverse_proxy 127.0.0.1:%d\n    }\n", acmePath, cfg.ACMEHTTPPort)
		}
		return body + fmt.Sprintf("    handle {\n        reverse_proxy 127.0.0.1:%d\n    }\n}\n", s.Upstream)
	}
	for _, s := range sites {
		out += fmt.Sprintf("http://%s:%d {\n", s.Hostname, cfg.NginxListenPort) + block(s)
		if s.TLS {
			out += fmt.Sprintf("https://%s:%d {\n    tls %s %s\n", s.Hostname, cfg.HTTPSListenPort, CertPath(cfg, s.AppID), certFile(cfg, s.AppID, "privkey.pem")) + block(s)
		}
	}
	return out
}

func haproxyConfig(cfg contracts.Config, sites []Site) string {
	var certs, rules, backends strings.Builder
	for _, s := range sites {
		if s.TLS {
			certs.WriteString(" crt " + CertPath(cfg, s.AppID))
		}
		name := CertName(s.AppID)
		fmt.Fprintf(&rules, "    use_backend %s if { req.hdr(host),host_only -i %s }\n", name, s.Hostname)
		fmt.Fprintf(&backends, "backend %s\n    server app 127.0.0.1:%d\n", name, s.Upstream)
	}
	out := fmt.Sprintf("global\n    log stdout format raw local0\ndefaults\n    mode http\n    log global\n    timeout connect %[1]ds\n    timeout client %[1]ds\n    timeout server %[1]ds\nfrontend idp\n    bind :%[2]d\n",
		cfg.ProxyTimeoutSeconds, cfg.NginxListenPort)
	if certs.Len() > 0 {
		out += fmt.Sprintf("    bind :%d ssl%s\n", cfg.HTTPSListenPort, certs.String())
	}
	out += "    option forwardfor\n    http-request set-header X-Forwarded-Proto https if { ssl_fc }\n    http-request set-header X-Forwarded-Proto http if !{ ssl_fc }\n"
	if cfg.ACMEHTTPPort > 0 {
		out += "    use_backend idp-acme if { path_beg " + acmePath + " }\n"
		fmt.Fprintf(&backends, "backend idp-acme\n    server acme 127.0.0.1:%d\n", cfg.ACMEHTTPPort)
	}
	return out + rules.String() + backends.String()
}

type m = map[string]any

func envoyAddress(ip string, port int) m {
	return m{"socket_address": m{"address": ip, "port_value": port}}
}

func envoyType(name string) string { return "type.googleapis.com/envoy.extensions." + name }

func envoyHTTP(cfg contracts.Config, sites []Site) []m {
	timeout := strconv.Itoa(cfg.ProxyTimeoutSeconds) + "s"
	hosts := []m{}
	for _, s := range sites {
		var routes []m
		if cfg.ACMEHTTPPort > 0 {
			routes = append(routes, m{"match": m{"prefix": acmePath}, "route": m{"cluster": "idp-acme"}})
		}
		routes = append(routes, m{"match": m{"prefix": "/"}, "route": m{"cluster": CertName(s.AppID), "timeout": timeout}})
		hosts = append(hosts, m{"name": CertName(s.AppID), "domains": []string{s.Hostname, s.Hostname + ":*"}, "routes": routes})
	}
	return []m{{"name": "envoy.filters.network.http_connection_manager", "typed_config": m{
		"@type":       envoyType("filters.network.http_connection_manager.v3.HttpConnectionManager"),
		"stat_prefix": "idp", "upgrade_configs": []m{{"upgrade_type": "websocket"}},
		"route_config": m{"virtual_hosts": hosts},
		"http_filters": []m{{"name": "envoy.filters.http.router", "typed_config": m{"@type": envoyType("filters.http.router.v3.Router")}}},
	}}}
}

// envoyConfig is JSON, which envoy reads as YAML.
func envoyConfig(cfg contracts.Config, sites []Site) string {
	cluster := func(name string, port int) m {
		return m{"name": name, "type": "STATIC", "connect_timeout": strconv.Itoa(cfg.ProxyTimeoutSeconds) + "s", "load_assignment": m{
			"cluster_name": name, "endpoints": []m{{"lb_endpoints": []m{{"endpoint": m{"address": envoyAddress("127.0.0.1", port)}}}}},
		}}
	}
	clusters, chains := []m{}, []m{}
	if cfg.ACMEHTTPPort > 0 {
		clusters = append(clusters, cluster("idp-acme", cfg.ACMEHTTPPort))
	}
	for _, s := range sites {
		clusters = append(clusters, cluster(CertName(s.AppID), s.Upstream))
		if s.TLS {
			chains = append(chains, m{
				"filter_chain_match": m{"server_names": []string{s.Hostname}}, "filters": envoyHTTP(cfg, []Site{s}),
				"transport_socket": m{"name": "envoy.transport_sockets.tls", "typed_config": m{
					"@type": envoyType("transport_sockets.tls.v3.DownstreamTlsContext"),
					"common_tls_context": m{"tls_certificates": []m{{
						"certificate_chain": m{"filename": CertPath(cfg, s.AppID)}, "private_key": m{"filename": certFile(cfg, s.AppID, "privkey.pem")},
					}}},
				}},
			})
		}
	}
	listeners := []m{{"name": "http", "address": envoyAddress("0.0.0.0", cfg.NginxListenPort), "filter_chains": []m{{"filters": envoyHTTP(cfg, sites)}}}}
	if len(chains) > 0 {
		listeners = append(listeners, m{"name": "https", "address": envoyAddress("0.0.0.0", cfg.HTTPSListenPort), "filter_chains": chains,
			"listener_filters": []m{{"name": "envoy.filters.listener.tls_inspector", "typed_config": m{"@type": envoyType("filters.listener.tls_inspector.v3.TlsInspector")}}}})
	}
	// Strings, numbers, slices and maps always marshal.
	out, _ := json.MarshalIndent(m{"static_resources": m{"listeners": listeners, "clusters": clusters}}, "", "  ")
	return string(out) + "\n"
}

func lighttpdConfig(cfg contracts.Config, sites []Site) string {
	var out, tls strings.Builder
	fmt.Fprintf(&out, "server.modules += ( \"mod_proxy\", \"mod_openssl\" )\nserver.port := %d\n", cfg.NginxListenPort)
	first := true
	for _, s := range sites {
		acme := ""
		if cfg.ACMEHTTPPort > 0 {
			acme = fmt.Sprintf("\"%s\" => (( \"host\" => \"127.0.0.1\", \"port\" => %d )), ", acmePath, cfg.ACMEHTTPPort)
		}
		fmt.Fprintf(&out, "$HTTP[\"host\"] == \"%s\" {\n    proxy.header = ( \"upgrade\" => \"enable\" )\n    proxy.server = ( %s\"\" => (( \"host\" => \"127.0.0.1\", \"port\" => %d )) )\n}\n", s.Hostname, acme, s.Upstream)
		if !s.TLS {
			continue
		}
		pem := fmt.Sprintf("ssl.pemfile = \"%s\"\n    ssl.privkey = \"%s\"\n", CertPath(cfg, s.AppID), certFile(cfg, s.AppID, "privkey.pem"))
		if first {
			// The socket needs a default certificate before any host picks its own.
			tls.WriteString("    ssl.engine = \"enable\"\n    " + pem)
			first = false
		}
		fmt.Fprintf(&tls, "    $HTTP[\"host\"] == \"%s\" {\n    %s    }\n", s.Hostname, pem)
	}
	if !first {
		fmt.Fprintf(&out, "$SERVER[\"socket\"] == \":%d\" {\n%s}\n", cfg.HTTPSListenPort, tls.String())
	}
	return out.String()
}

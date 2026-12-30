/*
ALGORITHM & ARCHITECTURE BLUEPRINT: WEB SERVER AND SETUP RULES (V.3 role 05)

 1. Role:
    - One site renderer and command set per web server (nginx, apache, traefik), OS family selection and setup input checks.
 2. Invariants:
    - Pure functions; hostnames and ids reaching a config file were validated at the API boundary.
*/
package rules

import (
	"fmt"
	"net"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"internal-developer-platform/src/features/server-deployment/internal/contracts"
)

const (
	acmePath        = "/.well-known/acme-challenge/"
	opensslNotAfter = "notAfter="
	opensslLayout   = "Jan _2 15:04:05 2006 MST"
)

func ValidWebServer(name string) error {
	switch name {
	case contracts.WebNginx, contracts.WebApache, contracts.WebTraefik:
		return nil
	}
	return invalid("webServer", "must be nginx, apache or traefik")
}

type Site struct {
	AppID    string
	Hostname string
	Upstream int
	TLS      bool
}

func CertName(appID string) string { return "idp-" + appID }

func certFile(cfg contracts.Config, appID, file string) string {
	return path.Join(cfg.CertDir, "live", CertName(appID), file)
}

func CertPath(cfg contracts.Config, appID string) string {
	return certFile(cfg, appID, "fullchain.pem")
}

func SitePath(cfg contracts.Config, web, appID string) string {
	switch web {
	case contracts.WebApache:
		return path.Join(cfg.ApacheConfDir, CertName(appID)+".conf")
	case contracts.WebTraefik:
		return path.Join(cfg.TraefikConfDir, CertName(appID)+".yml")
	}
	return path.Join(cfg.NginxConfDir, CertName(appID)+".conf")
}

// ValidateCommand and ReloadCommand are nil for traefik, which watches its directory.
func ValidateCommand(web string) []string {
	switch web {
	case contracts.WebApache:
		return []string{"apachectl", "configtest"}
	case contracts.WebTraefik:
		return nil
	}
	return []string{"nginx", "-t"}
}

func ReloadCommand(web string) []string {
	switch web {
	case contracts.WebApache:
		return []string{"apachectl", "graceful"}
	case contracts.WebTraefik:
		return nil
	}
	return []string{"nginx", "-s", "reload"}
}

func VersionCommand(web string) []string {
	switch web {
	case contracts.WebApache:
		return []string{"apachectl", "-v"}
	case contracts.WebTraefik:
		return []string{"docker", "inspect", "-f", "{{.Config.Image}}", contracts.TraefikContainer}
	}
	return []string{"nginx", "-v"}
}

func ServiceName(web string) string {
	if web == contracts.WebApache {
		return "apache2"
	}
	return web
}

func HealthCommand(web string) []string {
	if web == contracts.WebTraefik {
		return []string{"docker", "inspect", "-f", "{{.State.Status}}", contracts.TraefikContainer}
	}
	return []string{"systemctl", "is-active", ServiceName(web)}
}

func RenderSite(cfg contracts.Config, web string, s Site) string {
	switch web {
	case contracts.WebApache:
		return apacheSite(cfg, s)
	case contracts.WebTraefik:
		return traefikSite(cfg, s)
	}
	return nginxSite(cfg, s)
}

func nginxSite(cfg contracts.Config, s Site) string {
	var locations strings.Builder
	if cfg.ACMEHTTPPort > 0 {
		fmt.Fprintf(&locations, "    location %s {\n        proxy_pass http://127.0.0.1:%d;\n        proxy_set_header Host $host;\n    }\n", acmePath, cfg.ACMEHTTPPort)
	}
	fmt.Fprintf(&locations, `    location / {
        proxy_pass http://127.0.0.1:%d;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection "upgrade";
    }
`, s.Upstream)
	out := fmt.Sprintf("server {\n    listen %d;\n    server_name %s;\n%s}\n", cfg.NginxListenPort, s.Hostname, locations.String())
	if s.TLS {
		out += fmt.Sprintf("server {\n    listen %d ssl;\n    server_name %s;\n    ssl_certificate %s;\n    ssl_certificate_key %s;\n%s}\n",
			cfg.HTTPSListenPort, s.Hostname, CertPath(cfg, s.AppID), certFile(cfg, s.AppID, "privkey.pem"), locations.String())
	}
	return out
}

func apacheSite(cfg contracts.Config, s Site) string {
	var proxy strings.Builder
	proxy.WriteString("    ProxyPreserveHost On\n")
	if cfg.ACMEHTTPPort > 0 {
		fmt.Fprintf(&proxy, "    ProxyPass %s http://127.0.0.1:%d%s\n", acmePath, cfg.ACMEHTTPPort, acmePath)
	}
	fmt.Fprintf(&proxy, "    ProxyPass / http://127.0.0.1:%d/ upgrade=websocket\n    ProxyPassReverse / http://127.0.0.1:%d/\n", s.Upstream, s.Upstream)
	out := fmt.Sprintf("<VirtualHost *:%d>\n    ServerName %s\n%s</VirtualHost>\n", cfg.NginxListenPort, s.Hostname, proxy.String())
	if s.TLS {
		out += fmt.Sprintf("<VirtualHost *:%d>\n    ServerName %s\n    SSLEngine on\n    SSLCertificateFile %s\n    SSLCertificateKeyFile %s\n    RequestHeader set X-Forwarded-Proto https\n%s</VirtualHost>\n",
			cfg.HTTPSListenPort, s.Hostname, CertPath(cfg, s.AppID), certFile(cfg, s.AppID, "privkey.pem"), proxy.String())
	}
	return out
}

func traefikSite(cfg contracts.Config, s Site) string {
	name, rule := CertName(s.AppID), "Host(`"+s.Hostname+"`)"
	router := func(id, rule, entry, service string, tls bool) string {
		out := fmt.Sprintf("    %s:\n      rule: \"%s\"\n      entryPoints: [%s]\n      service: %s\n", id, rule, entry, service)
		if tls {
			out += "      tls: {}\n"
		}
		return out
	}
	service := func(id string, port int) string {
		return fmt.Sprintf("    %s:\n      loadBalancer:\n        servers:\n          - url: http://127.0.0.1:%d\n", id, port)
	}
	routers, services := router(name, rule, "web", name, false), service(name, s.Upstream)
	if cfg.ACMEHTTPPort > 0 {
		routers += router(name+"-acme", rule+" && PathPrefix(`"+acmePath+"`)", "web", name+"-acme", false)
		services += service(name+"-acme", cfg.ACMEHTTPPort)
	}
	if s.TLS {
		routers += router(name+"-tls", rule, "websecure", name, true)
	}
	out := "http:\n  routers:\n" + routers + "  services:\n" + services
	if s.TLS {
		out += fmt.Sprintf("tls:\n  certificates:\n    - certFile: %s\n      keyFile: %s\n", CertPath(cfg, s.AppID), certFile(cfg, s.AppID, "privkey.pem"))
	}
	return out
}

func TraefikRun(cfg contracts.Config) []string {
	return []string{
		"docker", "run", "-d", "--name", contracts.TraefikContainer, "--restart", "unless-stopped", "--network", "host",
		"-v", cfg.TraefikConfDir + ":" + cfg.TraefikConfDir + ":ro", "-v", cfg.CertDir + ":" + cfg.CertDir + ":ro", cfg.TraefikImage,
		"--providers.file.directory=" + cfg.TraefikConfDir, "--providers.file.watch=true",
		"--entrypoints.web.address=:" + strconv.Itoa(cfg.NginxListenPort), "--entrypoints.websecure.address=:" + strconv.Itoa(cfg.HTTPSListenPort),
	}
}

// DeployHook runs after certbot renews, for whichever web server is active then.
func DeployHook(cfg contracts.Config, appID string) string {
	return "nginx -s reload 2>/dev/null; apachectl graceful 2>/dev/null; touch -c " + Quote([]string{SitePath(cfg, contracts.WebTraefik, appID)}) + " 2>/dev/null; true"
}

// OSFamily picks the configured family of the ID line of /etc/os-release.
func OSFamily(osRelease string, families map[string]map[string][]string) (string, map[string][]string, bool) {
	id := ""
	for _, line := range strings.Split(osRelease, "\n") {
		if value, ok := strings.CutPrefix(strings.TrimSpace(line), "ID="); ok {
			id = strings.Trim(value, `"'`)
		}
	}
	for _, family := range families {
		if slices.Contains(family["ids"], id) {
			return id, family, true
		}
	}
	return id, nil, false
}

// NotAfter reads `openssl x509 -enddate -noout` output.
func NotAfter(out string) (time.Time, error) {
	return time.Parse(opensslLayout, strings.TrimPrefix(strings.TrimSpace(out), opensslNotAfter))
}

func CertState(expires *time.Time, lastError string, window time.Duration, now time.Time) string {
	switch {
	case expires == nil && lastError != "":
		return contracts.CertFailed
	case expires == nil:
		return contracts.CertNone
	case !expires.After(now):
		return contracts.CertExpired
	case expires.Sub(now) <= window:
		return contracts.CertExpiring
	}
	return contracts.CertActive
}

// ImageTag is the tag the platform build gave a run's image; a cluster import drops the tag from the repository.
func ImageTag(repository, runID string) string {
	if strings.Contains(path.Base(repository), ":") {
		return repository
	}
	return repository + ":" + strings.ToLower(runID)
}

// RecordType is the DNS record type that points a name at the server address.
func RecordType(host string) string {
	ip := net.ParseIP(host)
	switch {
	case ip == nil:
		return "CNAME"
	case ip.To4() != nil:
		return "A"
	}
	return "AAAA"
}

// SameRecord reports whether the provider holds exactly the one record the platform wrote.
func SameRecord(entries []contracts.DNSEntry, r contracts.DNSRecord) bool {
	return len(entries) == 1 && entries[0].Type == r.Type && len(entries[0].Values) == 1 &&
		strings.EqualFold(strings.TrimSuffix(entries[0].Values[0], "."), r.Value)
}

// Addressing keeps the record sets that decide where a name points.
func Addressing(entries []contracts.DNSEntry) []contracts.DNSEntry {
	return slices.DeleteFunc(entries, func(e contracts.DNSEntry) bool { return e.Type != "A" && e.Type != "AAAA" && e.Type != "CNAME" })
}

func SaveDNS(r contracts.SaveDNSRequest) error {
	switch {
	case r.Provider != "ROUTE53" && r.Provider != "CLOUD_DNS":
		return invalid("provider", "must be ROUTE53 or CLOUD_DNS")
	case strings.TrimSpace(r.ZoneRef) == "":
		return invalid("zoneRef", "is required")
	case strings.TrimSpace(r.CloudConnectionID) == "":
		return invalid("cloudConnectionId", "is required")
	case r.TTL <= 0:
		return invalid("ttl", "must be a positive number of seconds")
	}
	return nil
}

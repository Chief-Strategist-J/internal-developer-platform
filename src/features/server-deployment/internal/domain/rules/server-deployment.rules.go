/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SERVER DEPLOYMENT RULES (V.3 role 05)

 1. Role:
    - Allow-list validation of every user value that reaches a remote command or an nginx file, shell quoting and nginx rendering.
 2. Invariants:
    - Pure functions; a value that does not match its pattern never leaves this boundary.
*/
package rules

import (
	"errors"
	"fmt"
	"net"
	"path"
	"regexp"
	"strconv"
	"strings"

	"internal-developer-platform/src/features/server-deployment/internal/contracts"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

const maxTCPPort = 65535

var (
	namePattern       = regexp.MustCompile(`^[a-z][a-z0-9-]{1,62}$`)
	userPattern       = regexp.MustCompile(`^[a-z_][a-z0-9_-]{0,31}$`)
	hostPattern       = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9.-]{0,251}[A-Za-z0-9])?$`)
	shaPattern        = regexp.MustCompile(`^[0-9a-f]{40}$`)
	dockerfilePattern = regexp.MustCompile(`^[A-Za-z0-9._][A-Za-z0-9._/-]{0,254}$`)
)

func invalid(field, message string) error {
	return sharedErrors.NewValidationError(field + " " + message)
}

func validHost(h string) bool { return net.ParseIP(h) != nil || hostPattern.MatchString(h) }

func validPort(p int) bool { return p > 0 && p <= maxTCPPort }

func Server(r contracts.RegisterServerRequest, maxKeyBytes int) error {
	switch {
	case !namePattern.MatchString(r.Name):
		return invalid("name", "must be 2-63 lowercase letters, digits or hyphens, starting with a letter")
	case !validHost(r.Host):
		return invalid("host", "must be an IP address or hostname")
	case !validPort(r.Port):
		return invalid("port", "must be between 1 and 65535")
	case !userPattern.MatchString(r.User):
		return invalid("user", "must be a Linux user name")
	case r.PrivateKey == "" || len(r.PrivateKey) > maxKeyBytes:
		return invalid("privateKey", "is required and must be within the size limit")
	}
	return nil
}

func App(r contracts.CreateAppRequest) error {
	switch {
	case !namePattern.MatchString(r.Name):
		return invalid("name", "must be 2-63 lowercase letters, digits or hyphens, starting with a letter")
	case r.ServerID == "":
		return invalid("serverId", "is required")
	case r.RepositoryID == "":
		return invalid("repositoryId", "is required")
	case !validPort(r.ContainerPort):
		return invalid("containerPort", "must be between 1 and 65535")
	case !validHost(r.Hostname):
		return invalid("hostname", "must be an IP address or hostname")
	case !dockerfilePattern.MatchString(r.Dockerfile) || strings.Contains(r.Dockerfile, "..") || path.IsAbs(r.Dockerfile):
		return invalid("dockerfile", "must be a relative path inside the repository")
	}
	return Commit(r.CommitSHA)
}

func Commit(sha string) error {
	if !shaPattern.MatchString(sha) {
		return invalid("commitSha", "must be a full 40 character commit SHA")
	}
	return nil
}

// Quote builds one POSIX shell command line in which every argument is a literal.
func Quote(argv []string) string {
	out := make([]string, len(argv))
	for i, a := range argv {
		out[i] = "'" + strings.ReplaceAll(a, "'", `'\''`) + "'"
	}
	return strings.Join(out, " ")
}

func Privileged(user string, argv ...string) []string {
	if user == contracts.RootUser {
		return argv
	}
	return append([]string{"sudo", "-n"}, argv...)
}

// PublishedPort reads the loopback port from `docker port` output such as "127.0.0.1:49153".
func PublishedPort(out string) (int, error) {
	line, _, _ := strings.Cut(strings.TrimSpace(out), "\n")
	_, raw, err := net.SplitHostPort(strings.TrimSpace(line))
	if err != nil {
		return 0, errors.New("docker did not report a published port")
	}
	p, err := strconv.Atoi(raw)
	if err != nil || !validPort(p) {
		return 0, errors.New("docker reported an invalid port")
	}
	return p, nil
}

func NginxSite(hostname string, listenPort, upstreamPort int) string {
	return fmt.Sprintf(`server {
    listen %d;
    server_name %s;
    location / {
        proxy_pass http://127.0.0.1:%d;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection "upgrade";
    }
}
`, listenPort, hostname, upstreamPort)
}

func URL(hostname string, listenPort int) string {
	host := hostname
	if ip := net.ParseIP(hostname); ip != nil && ip.To4() == nil {
		host = "[" + hostname + "]"
	}
	if listenPort == 80 {
		return "http://" + host
	}
	return "http://" + host + ":" + strconv.Itoa(listenPort)
}

// DialAllowed rejects addresses that would let a tenant reach the platform host or cloud metadata.
func DialAllowed(ip net.IP, allowLoopback bool) bool {
	if ip == nil || ip.IsUnspecified() || ip.IsMulticast() || ip.IsLinkLocalUnicast() {
		return false
	}
	return allowLoopback || !ip.IsLoopback()
}

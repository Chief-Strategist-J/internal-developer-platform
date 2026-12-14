/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL URL AND SSRF RULES (V.3 role 07, SEC-SSRF)

 1. Role:
    - Pure checks for provider base URLs, host allow-lists, blocked address ranges and repository URL detection.
 2. Invariants:
    - https only, no userinfo, query or fragment; hosts must be in the catalogue cloud hosts or the tenant allow-list.
    - Literal IPs and resolved IPs share one blocklist; loopback only passes with the explicit dev switch.
    - Zero inline comments below this header.
*/
package rules

import (
	"net"
	"net/netip"
	"net/url"
	"slices"
	"strings"

	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
)

const (
	schemeHTTPS = "https"
	schemeHTTP  = "http"
	cgnatPrefix = "100.64.0.0/10"
	gitSuffix   = ".git"
)

type URLPolicy struct {
	AllowedHosts          []string
	AllowInsecureLoopback bool
}

func hostMatches(host string, allowed []string) bool {
	for _, entry := range allowed {
		if strings.EqualFold(strings.TrimSpace(entry), host) {
			return true
		}
	}
	return false
}

func schemeAllowed(scheme string, policy URLPolicy) bool {
	return scheme == schemeHTTPS || (scheme == schemeHTTP && policy.AllowInsecureLoopback)
}

func ValidateBaseURL(raw string, policy URLPolicy) (*url.URL, error) {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Host == "" || !schemeAllowed(parsed.Scheme, policy) {
		return nil, contracts.ErrHostNotAllowed
	}
	if parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" || parsed.Hostname() == "" {
		return nil, contracts.ErrHostNotAllowed
	}
	if !hostMatches(parsed.Hostname(), policy.AllowedHosts) {
		return nil, contracts.ErrHostNotAllowed
	}
	if addr, perr := netip.ParseAddr(parsed.Hostname()); perr == nil && IsBlockedAddr(addr, policy.AllowInsecureLoopback) {
		return nil, contracts.ErrHostNotAllowed
	}
	return parsed, nil
}

func IsBlockedAddr(addr netip.Addr, allowLoopback bool) bool {
	addr = addr.Unmap()
	if addr.IsLoopback() {
		return !allowLoopback
	}
	cgnat := netip.MustParsePrefix(cgnatPrefix)
	return addr.IsPrivate() || addr.IsLinkLocalUnicast() || addr.IsLinkLocalMulticast() || addr.IsMulticast() ||
		addr.IsUnspecified() || cgnat.Contains(addr) || !addr.IsValid()
}

func IsBlockedIP(ip net.IP, allowLoopback bool) bool {
	addr, ok := netip.AddrFromSlice(ip)
	return !ok || IsBlockedAddr(addr, allowLoopback)
}

func AllowedHostsFor(spec contracts.ProviderSpec, tenantHosts []string) []string {
	out := slices.Clone(spec.CloudHosts)
	return append(out, tenantHosts...)
}

func SameHost(a, b *url.URL) bool { return strings.EqualFold(a.Host, b.Host) && a.Scheme == b.Scheme }

func hostOwnedBy(host string, spec contracts.ProviderSpec) bool {
	return hostMatches(host, spec.WebHosts) || hostMatches(host, spec.CloudHosts)
}

func splitRepositoryPath(path string) (owner, name string, ok bool) {
	segments := strings.Split(strings.Trim(path, "/"), "/")
	if len(segments) < 2 {
		return "", "", false
	}
	name = strings.TrimSuffix(segments[len(segments)-1], gitSuffix)
	return strings.Join(segments[:len(segments)-1], "/"), name, name != ""
}

func DetectRepository(raw string, cfg contracts.Config, tenantHosts []string) (contracts.DetectedRepository, error) {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Host == "" || parsed.User != nil || !schemeAllowed(parsed.Scheme, URLPolicy{AllowInsecureLoopback: cfg.AllowInsecureLoopback}) {
		return contracts.DetectedRepository{}, contracts.ErrInvalid
	}
	owner, name, ok := splitRepositoryPath(parsed.Path)
	if !ok {
		return contracts.DetectedRepository{}, contracts.ErrInvalid
	}
	for _, kind := range cfg.ProviderTypes() {
		if spec, found := cfg.Provider(kind); found && hostOwnedBy(parsed.Hostname(), spec) {
			return contracts.DetectedRepository{Provider: kind, BaseURL: spec.DefaultBaseURL, Owner: owner, Name: name, Host: parsed.Hostname()}, nil
		}
	}
	if hostMatches(parsed.Hostname(), tenantHosts) {
		return contracts.DetectedRepository{Host: parsed.Hostname(), Owner: owner, Name: name, BaseURL: parsed.Scheme + "://" + parsed.Host}, nil
	}
	return contracts.DetectedRepository{}, contracts.ErrUnsupportedProvider
}

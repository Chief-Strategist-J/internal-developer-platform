/*
ALGORITHM & ARCHITECTURE BLUEPRINT: Routing VALIDATION RULES

  - Every value that reaches a manifest matches a declared pattern (AP-91).
*/
package rules

import (
	"net/netip"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"internal-developer-platform/src/features/routing/internal/contracts"
)

var (
	namePattern  = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)
	hostPattern  = regexp.MustCompile(`^(\*\.)?[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)*$`)
	labelPattern = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9_./-]{0,251}[A-Za-z0-9])?$`)
	idPattern    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,127}$`)
	textPattern  = regexp.MustCompile(`^[\x20-\x7e]+$`)

	protocols  = []string{"HTTP", "HTTPS", "TLS", "TCP", "GRPC", "HTTP2"}
	tlsModes   = []string{"", "SIMPLE", "MUTUAL", "PASSTHROUGH"}
	algorithms = []string{"", "ROUND_ROBIN", "LEAST_REQUEST", "RANDOM", "PASSTHROUGH"}
	matchKinds = []string{"URI_PREFIX", "HOST", "METHOD", "HEADER"}
	retryOn    = []string{
		"connect-failure", "refused-stream", "reset", "unavailable", "cancelled", "retriable-status-codes",
		"gateway-error", "5xx", "retriable-4xx", "deadline-exceeded", "resource-exhausted",
	}
)

const maxPort, percent, maxText = 65535, 100, 1024

type findings []contracts.Finding

func (f *findings) need(ok bool, field, detail string) {
	if !ok {
		*f = append(*f, contracts.Finding{Code: contracts.RuleInvalid, Severity: contracts.SeverityError, Field: field, Detail: detail})
	}
}

func (f *findings) hosts(field string, hosts []string) {
	f.need(len(hosts) > 0, field, "at least one host is required")
	for _, h := range hosts {
		f.need(hostPattern.MatchString(h) && len(h) <= 253, field, "invalid host "+strconv.Quote(h))
	}
}

func (f *findings) port(field string, port int, protocol string) {
	f.need(port > 0 && port <= maxPort, field, "port must be between 1 and 65535")
	f.need(slices.Contains(protocols, protocol), field, "unsupported protocol")
}

func Validate(resource contracts.Resource) []contracts.Finding {
	f := &findings{}
	head := resource.Base()
	f.need(namePattern.MatchString(head.Namespace), "namespace", "invalid namespace")
	f.need(namePattern.MatchString(head.Name), "name", "invalid name")
	f.need(namePattern.MatchString(head.Environment), "environment", "invalid environment")
	f.need(idPattern.MatchString(head.ClusterID), "clusterId", "invalid clusterId")
	switch r := resource.(type) {
	case *contracts.Gateway:
		f.gateway(r)
	case *contracts.VirtualService:
		f.virtualService(r)
	case *contracts.DestinationRule:
		f.destinationRule(r)
	case *contracts.ServiceEntry:
		f.serviceEntry(r)
	case *contracts.EgressGateway:
		f.egress(r)
	case *contracts.AppTrafficPolicy:
		f.policy(r)
	}
	return append([]contracts.Finding{}, *f...)
}

func (f *findings) gateway(g *contracts.Gateway) {
	f.need(len(g.Servers) > 0, "servers", "at least one server is required")
	for _, s := range g.Servers {
		f.port("servers", s.Port, s.Protocol)
		f.hosts("servers.hosts", s.Hosts)
		f.need(slices.Contains(tlsModes, s.TlsMode), "servers.tlsMode", "unsupported TLS mode")
		f.need(s.TlsSecretName == "" || namePattern.MatchString(s.TlsSecretName), "servers.tlsSecretName", "invalid secret name")
		f.need((s.TlsMode != "SIMPLE" && s.TlsMode != "MUTUAL") || s.TlsSecretName != "", "servers.tlsSecretName", "this TLS mode needs a secret name")
	}
}

func (f *findings) virtualService(v *contracts.VirtualService) {
	f.hosts("hosts", v.Hosts)
	f.need(len(v.Routes) > 0, "routes", "at least one route is required")
	for _, route := range v.Routes {
		f.route(route)
	}
}

func (f *findings) route(route contracts.Route) {
	f.need(route.Name == "" || namePattern.MatchString(route.Name), "routes.name", "invalid route name")
	for _, m := range route.Matches {
		f.need(slices.Contains(matchKinds, m.Kind) && validText(m.Value), "routes.matches", "invalid match")
		f.need(m.Kind != "HEADER" || labelPattern.MatchString(m.Key), "routes.matches.key", "a header match needs a header name")
	}
	total := 0
	for _, d := range route.Destinations {
		total += d.Weight
		f.need(hostPattern.MatchString(d.Host), "routes.destinations.host", "invalid destination host")
		f.need(d.Port >= 0 && d.Port <= maxPort && d.Weight >= 0, "routes.destinations", "invalid port or weight")
		f.need(d.Subset == "" || namePattern.MatchString(d.Subset), "routes.destinations.subset", "invalid subset")
	}
	f.need(total == percent, "routes.destinations.weight", "weights must sum to 100")
}

func (f *findings) destinationRule(d *contracts.DestinationRule) {
	f.hosts("host", []string{d.Host})
	seen := map[string]bool{}
	for _, s := range d.Subsets {
		f.need(namePattern.MatchString(s.Name) && !seen[s.Name], "subsets.name", "subset names must be valid and unique")
		seen[s.Name] = true
		f.need(len(s.Labels) > 0, "subsets.labels", "a subset needs labels")
		for k, v := range s.Labels {
			f.need(labelPattern.MatchString(k) && labelPattern.MatchString(v), "subsets.labels", "invalid label")
		}
	}
	if p := d.TrafficPolicy; p != nil {
		f.need(slices.Contains(algorithms, p.LbAlgorithm) && p.MaxConnections >= 0, "trafficPolicy", "invalid traffic policy")
		f.outlier(p.Outlier)
	}
}

func (f *findings) outlier(o *contracts.Outlier) {
	if o != nil {
		f.need(min(o.ConsecutiveErrors, o.IntervalMs, o.BaseEjectionMs, o.MaxEjectionPercent) >= 0 && o.MaxEjectionPercent <= percent,
			"outlier", "outlier values are out of range")
	}
}

func (f *findings) serviceEntry(s *contracts.ServiceEntry) {
	f.hosts("hosts", s.Hosts)
	f.need(s.Location == "MESH_EXTERNAL" || s.Location == "MESH_INTERNAL", "location", "invalid location")
	f.need(slices.Contains([]string{"NONE", "STATIC", "DNS"}, s.Resolution), "resolution", "invalid resolution")
	f.need(len(s.Ports) > 0, "ports", "at least one port is required")
	for _, p := range s.Ports {
		f.port("ports", p.Number, p.Protocol)
		f.need(namePattern.MatchString(p.Name), "ports.name", "invalid port name")
	}
	for _, e := range s.Endpoints {
		_, err := netip.ParseAddr(e.Address)
		f.need(err == nil || hostPattern.MatchString(e.Address), "endpoints.address", "invalid address")
		f.need(e.Port >= 0 && e.Port <= maxPort, "endpoints.port", "invalid port")
	}
}

func (f *findings) egress(e *contracts.EgressGateway) {
	f.hosts("hosts", e.Hosts)
	f.need(len(e.Servers) > 0, "servers", "at least one server is required")
	for _, s := range e.Servers {
		f.port("servers", s.Port, s.Protocol)
	}
}

func (f *findings) policy(p *contracts.AppTrafficPolicy) {
	f.hosts("host", []string{p.Host})
	f.need(p.TimeoutMs >= 0 && slices.Contains(algorithms, p.LbAlgorithm), "policy", "invalid timeout or algorithm")
	if r := p.Retries; r != nil {
		f.need(r.Attempts >= 0 && r.PerTryTimeoutMs >= 0, "retries", "invalid retry values")
		f.need(r.Attempts == 0 || len(r.RetryOn) > 0, "retries.retryOn", "retries need explicit safe retry conditions")
		for _, c := range r.RetryOn {
			f.need(slices.Contains(retryOn, c), "retries.retryOn", "unsupported retry condition")
		}
	}
	if c := p.CircuitBreaker; c != nil {
		f.need(min(c.MaxConnections, c.MaxPendingRequests, c.MaxRequestsPerConnection) >= 0, "circuitBreaker", "limits must not be negative")
		f.outlier(c.Outlier)
	}
}

func ValidSettings(s contracts.DeliverySettings) []contracts.Finding {
	f := &findings{}
	f.need(validText(s.GitRepositoryURL), "gitRepositoryUrl", "a repository URL is required")
	f.need(labelPattern.MatchString(s.GitRef), "gitRef", "a branch is required")
	f.need(labelPattern.MatchString(s.ManifestPath) && !strings.Contains(s.ManifestPath, ".."), "manifestPath", "a relative manifest path is required")
	f.need(namePattern.MatchString(s.ArgoApplicationName), "argoApplicationName", "an Argo CD application is required")
	f.need(min(s.ChangeExpirySeconds, s.SyncTimeoutSeconds, s.VerifyTimeoutSecs, s.MaxP99LatencyMs) > 0, "timeouts",
		"expiry, sync timeout, verify timeout and latency limit must be positive")
	f.need(s.MaxErrorRatio > 0 && s.MaxErrorRatio <= 1, "maxErrorRatio", "the error ratio must be above 0 and at most 1")
	return append([]contracts.Finding{}, *f...)
}

func validText(value string) bool { return len(value) <= maxText && textPattern.MatchString(value) }

func ValidPlatform(s contracts.PlatformSettings) []contracts.Finding {
	f := &findings{}
	f.need(s.ApplyLeaseSeconds == nil || *s.ApplyLeaseSeconds > 0, "applyLeaseSeconds", "must be positive")
	if s.EgressGatewaySelector != nil {
		key, value, found := strings.Cut(*s.EgressGatewaySelector, "=")
		f.need(found && labelPattern.MatchString(key) && labelPattern.MatchString(value), "egressGatewaySelector", "must be one key=value label")
	}
	return *f
}

func ValidGitHost(host string) bool {
	return hostPattern.MatchString(host) && !strings.HasPrefix(host, "*.")
}

/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY OPERATIONS RULES (V.3 role 07, Invariant B)

 1. Role:
    - Validates log sources and health checks, derives health and coverage, and turns evidence into findings.
 2. Invariants:
    - Health is unknown without data, never healthy. Names placed into a source query match a closed character set. Zero inline comments below this header.
*/
package rules

import (
	"net"
	"net/url"
	"regexp"
	"strings"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

var querySafeName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,252}$`)

func SafeName(name string) bool { return querySafeName.MatchString(name) }

func invalid(detail string) error { return sharedErrors.NewValidationError(detail) }

func CheckLogSource(s contracts.LogSourceSpec) error {
	switch {
	case strings.TrimSpace(s.Name) == "" || s.ServerID == "":
		return invalid("name and serverId are required")
	case s.Type != "file" && s.Type != "journal" && s.Type != "container":
		return invalid("type must be file, journal or container")
	case s.Type == "file" && !strings.HasPrefix(s.Path, "/"):
		return invalid("path must be absolute for a file source")
	case !strings.HasPrefix(s.Selector, "{") || !strings.HasSuffix(s.Selector, "}"):
		return invalid("selector must be a LogQL stream selector")
	}
	return nil
}

func CheckHealthCheck(s contracts.HealthCheckSpec) error {
	switch {
	case strings.TrimSpace(s.Name) == "" || strings.TrimSpace(s.Module) == "":
		return invalid("name and module are required")
	case s.ServiceName != "" && !SafeName(s.ServiceName):
		return invalid("serviceName has characters that are not allowed")
	case s.PeriodSeconds < 1 || s.TimeoutSeconds < 1 || s.TimeoutSeconds > s.PeriodSeconds:
		return invalid("periodSeconds and timeoutSeconds must be positive and the timeout not above the period")
	case s.FailureThreshold < 1 || s.SuccessThreshold < 1 || s.DegradedLatencyMs < 0:
		return invalid("thresholds must be positive")
	}
	return checkTarget(s.Type, s.Target)
}

func checkTarget(kind, target string) error {
	switch kind {
	case contracts.CheckHTTP:
		u, err := url.Parse(target)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil {
			return invalid("target must be an http or https URL without user info")
		}
	case contracts.CheckTCP:
		host, port, err := net.SplitHostPort(target)
		if err != nil || host == "" || port == "" {
			return invalid("target must be host:port")
		}
	default:
		return invalid("type must be http or tcp")
	}
	return nil
}

func NextCheckStatus(prev contracts.CheckStatus, spec contracts.HealthCheckSpec, success bool) contracts.CheckStatus {
	next := prev
	if next.State == "" {
		next.State = contracts.StateUnknown
	}
	if success {
		next.ConsecutiveSuccesses, next.ConsecutiveFailures = prev.ConsecutiveSuccesses+1, 0
		if next.ConsecutiveSuccesses >= spec.SuccessThreshold {
			next.State = contracts.StateHealthy
		}
		return next
	}
	next.ConsecutiveFailures, next.ConsecutiveSuccesses = prev.ConsecutiveFailures+1, 0
	if next.ConsecutiveFailures >= spec.FailureThreshold {
		next.State = contracts.StateUnhealthy
	}
	return next
}

var healthRank = map[string]int{contracts.StateUnknown: 0, contracts.StateHealthy: 1, contracts.StateDegraded: 2, contracts.StateUnhealthy: 3}

func Health(signals []contracts.HealthSignal) string {
	state := contracts.StateUnknown
	for _, s := range signals {
		if healthRank[s.State] > healthRank[state] {
			state = s.State
		}
	}
	return state
}

func Coverage(serverID string, capabilities []contracts.Capability) contracts.CoverageReport {
	out := contracts.CoverageReport{ServerID: serverID, Capabilities: capabilities}
	for _, c := range capabilities {
		if c.Status == contracts.CoverageNotApplicable {
			continue
		}
		out.Applicable++
		if c.Status == contracts.CoverageVerified {
			out.Verified++
		}
	}
	if out.Applicable > 0 {
		ratio := float64(out.Verified) / float64(out.Applicable)
		out.Ratio = &ratio
	}
	return out
}

var coverageActions = map[string]string{
	contracts.CapabilityHostMetrics:      "Add a Prometheus connection and install a node exporter on the server",
	contracts.CapabilityContainerMetrics: "Scrape a cAdvisor exporter for the container runtime",
	contracts.CapabilityLogs:             "Add a Loki connection and register a log source whose selector returns lines",
	contracts.CapabilityTraces:           "Add a Tempo connection and send spans from the services",
	contracts.CapabilityHealthChecks:     "Add a Blackbox exporter connection and create a health check",
}

func CoverageAdvice(capabilities []contracts.Capability) []contracts.Recommendation {
	out := []contracts.Recommendation{}
	for _, c := range capabilities {
		if c.Status == contracts.CoverageMissing || c.Status == contracts.CoverageNotConfigured {
			out = append(out, contracts.Recommendation{Code: c.Name, Action: coverageActions[c.Name]})
		}
	}
	return out
}

var findingTexts = map[string][2]string{
	contracts.FindingRestarts:      {"The service restarted in the window", "Read the logs before the restart and check memory limits"},
	contracts.FindingErrorIncrease: {"Error log lines rose against the previous window", "Read the new error lines and compare with the latest change"},
	contracts.FindingFailedChecks:  {"Health checks failed in the window", "Open the check results and test the target"},
	contracts.FindingCPU:           {"CPU is saturated", "Find the busiest processes or add CPU"},
	contracts.FindingMemory:        {"Memory is saturated", "Find the largest processes or add memory"},
	contracts.FindingDisk:          {"A filesystem is nearly full", "Free space or grow the volume"},
	contracts.FindingDependency:    {"A dependency is unhealthy", "Investigate the dependency first"},
	contracts.FindingRecentChange:  {"A change happened in the window", "Review it and roll back if the timing matches"},
}

func Findings(evidence []contracts.Evidence, saturationPercent, errorFactor float64) ([]contracts.Finding, []contracts.Recommendation) {
	order, ids := []string{}, map[string][]string{}
	for _, e := range evidence {
		hit := e.Available && e.Value > 0
		switch e.Kind {
		case contracts.FindingCPU, contracts.FindingMemory, contracts.FindingDisk:
			hit = e.Available && e.Value >= saturationPercent
		case contracts.FindingErrorIncrease:
			hit = e.Available && e.Value > 0 && e.Value >= e.Baseline*errorFactor
		}
		if !hit {
			continue
		}
		if ids[e.Kind] == nil {
			order = append(order, e.Kind)
		}
		ids[e.Kind] = append(ids[e.Kind], e.ID)
	}
	findings, advice := []contracts.Finding{}, []contracts.Recommendation{}
	for _, code := range order {
		findings = append(findings, contracts.Finding{Code: code, Summary: findingTexts[code][0], EvidenceIDs: ids[code]})
		advice = append(advice, contracts.Recommendation{Code: code, Action: findingTexts[code][1]})
	}
	return findings, advice
}

/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INCIDENT MANAGEMENT RULES (V.3 role 07, P0-01, P0-02)

 1. Role:
    - Pure decisions: fingerprint, grouping, severity, escalation step, post-mortem obligation.
 2. Invariants:
    - The fingerprint is Hash(service, cluster, environment); alertname is used only when service is absent.
    - A missing or unknown severity label pages (sev2) instead of staying silent.
    - No time, IO or randomness. Zero inline comments below this header.
*/
package rules

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"sort"
	"strings"

	"internal-developer-platform/src/features/incident-management/internal/contracts"
)

func VerifyWebhookHMAC(body []byte, sigHeader string, secret []byte) bool {
	if len(secret) == 0 || strings.TrimSpace(sigHeader) == "" {
		return false
	}
	sig := strings.TrimPrefix(strings.TrimSpace(sigHeader), "sha256=")
	sigBytes, err := hex.DecodeString(sig)
	if err != nil {
		return false
	}
	mac := hmac.New(sha256.New, secret)
	mac.Write(body)
	return hmac.Equal(sigBytes, mac.Sum(nil))
}

type Group struct {
	Fingerprint string
	Service     string
	Cluster     string
	Environment string
	Title       string
	Severity    string
	Firing      bool
	Alerts      []contracts.Alert
}

var severityRank = map[string]int{contracts.Sev1: 4, contracts.Sev2: 3, contracts.Sev3: 2, contracts.Sev4: 1}

func Outranks(a, b string) bool { return severityRank[a] > severityRank[b] }

func ClassifySeverity(label string, mapping map[string]string) string {
	if severity, ok := mapping[strings.ToLower(strings.TrimSpace(label))]; ok {
		return severity
	}
	return contracts.Sev2
}

func normalized(value string) string { return strings.ToLower(strings.TrimSpace(value)) }

func serviceOf(a contracts.Alert) string {
	if service := normalized(a.Labels[contracts.LabelService]); service != "" {
		return service
	}
	return contracts.LabelAlertName + "=" + normalized(a.Labels[contracts.LabelAlertName])
}

func AlertKey(a contracts.Alert) string {
	id := a.Fingerprint
	if id == "" {
		pairs := make([]string, 0, len(a.Labels))
		for k, v := range a.Labels {
			pairs = append(pairs, k+"="+v)
		}
		slices.Sort(pairs)
		id = contracts.Hash(pairs...)
	}
	return contracts.Hash(id, a.StartsAt.UTC().String())
}

func (g *Group) add(a contracts.Alert, mapping map[string]string) {
	g.Alerts = append(g.Alerts, a)
	if a.Status != contracts.AlertFiring {
		return
	}
	severity := ClassifySeverity(a.Labels[contracts.LabelSeverity], mapping)
	if !g.Firing || Outranks(severity, g.Severity) {
		g.Severity, g.Title = severity, a.Labels[contracts.LabelAlertName]
	}
	g.Firing = true
}

func GroupAlerts(alerts []contracts.Alert, mapping map[string]string) []*Group {
	byPrint := map[string]*Group{}
	for _, a := range alerts {
		service, cluster, environment := serviceOf(a), normalized(a.Labels[contracts.LabelCluster]), normalized(a.Labels[contracts.LabelEnvironment])
		print := contracts.Hash(service, cluster, environment)
		if byPrint[print] == nil {
			byPrint[print] = &Group{Fingerprint: print, Service: service, Cluster: cluster, Environment: environment}
		}
		byPrint[print].add(a, mapping)
	}
	out := make([]*Group, 0, len(byPrint))
	for _, g := range byPrint {
		out = append(out, g)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Fingerprint < out[j].Fingerprint })
	return out
}

func PagingRequired(severity string, policy map[string][]contracts.Tier) bool {
	return len(policy[severity]) > 0
}

func AfterPage(inc contracts.Incident, ok bool, cfg contracts.Config) contracts.Step {
	tiers := cfg.Policy[inc.Severity]
	if !ok && inc.Attempts+1 < cfg.PageMaxAttempts {
		return contracts.Step{Tier: inc.Tier, Attempts: inc.Attempts + 1, Delay: cfg.PageRetryDelay}
	}
	next := inc.Tier + 1
	if next >= len(tiers) {
		step := contracts.Step{Tier: next, Done: true}
		if ok && len(tiers) > 0 {
			step.Delay = tiers[len(tiers)-1].AckDeadline
			step.Done = false
		}
		return step
	}
	if !ok {
		return contracts.Step{Tier: next}
	}
	return contracts.Step{Tier: next, Delay: tiers[inc.Tier].AckDeadline}
}

func RequiresPostMortem(severity string) bool {
	return severity == contracts.Sev1 || severity == contracts.Sev2
}

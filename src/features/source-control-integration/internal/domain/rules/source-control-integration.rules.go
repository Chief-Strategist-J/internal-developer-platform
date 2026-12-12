/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL DECISION RULES (V.3 role 07, SCI-RULES)

 1. Role:
    - Pure decisions: capability mapping, write mode per branch policy, idempotency keys, branch names, template expansion, limits.
 2. Invariants:
    - No force push and no direct write to a protected branch exist as outcomes of these rules.
    - Zero inline comments below this header.
*/
package rules

import (
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
)

const (
	ModeDirect = "direct"
	ModePR     = "pull-request"
	keyJoiner  = "\x1f"
	branchHash = 12
	placeOpen  = "{"
	placeClose = "}"
)

var purposeCapabilities = map[string]string{
	contracts.PurposeRead:        contracts.PurposeRead,
	contracts.PurposeWriteBranch: contracts.PurposeWriteBranch,
	contracts.PurposeOpenPR:      contracts.PurposeOpenPR,
	contracts.PurposeWebhook:     contracts.PurposeWebhook,
	contracts.PurposeCITrigger:   contracts.PurposeCITrigger,
}

func MissingCapabilities(purposes, granted []string) []string {
	var missing []string
	for _, purpose := range purposes {
		need := purposeCapabilities[purpose]
		if need != "" && !slices.Contains(granted, need) {
			missing = append(missing, need)
		}
	}
	slices.Sort(missing)
	return slices.Compact(missing)
}

func CapabilitiesFromScopes(spec contracts.ProviderSpec, scopes []string) []string {
	if len(scopes) == 0 {
		return slices.Clone(spec.DefaultCapabilities)
	}
	var caps []string
	for _, scope := range scopes {
		caps = append(caps, spec.ScopeCapabilities[strings.TrimSpace(scope)]...)
	}
	slices.Sort(caps)
	return slices.Compact(caps)
}

func IsProtected(repo contracts.Repository, defaults []string, branch string) bool {
	list := repo.ProtectedBranches
	if len(list) == 0 {
		list = defaults
	}
	return slices.Contains(list, branch) || branch == repo.DefaultBranch
}

func ChooseMode(repo contracts.Repository, defaults []string, target string) (string, error) {
	if repo.BranchPolicy == contracts.BranchPolicyDirect && !IsProtected(repo, defaults, target) {
		return ModeDirect, nil
	}
	if !repo.AllowsPurpose(contracts.PurposeOpenPR) {
		return "", contracts.ErrProtectedBranch
	}
	return ModePR, nil
}

func digest(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, keyJoiner)))
	return hex.EncodeToString(sum[:])
}

func RunKey(repositoryID, ref, sha, pipeline string) string {
	return digest(repositoryID, ref, sha, pipeline)
}

func ChangeBranch(prefix, key string) string {
	if len(key) > branchHash {
		key = key[:branchHash]
	}
	return prefix + key
}

func ExpandTemplate(template string, vars map[string]string) string {
	out := template
	for key, value := range vars {
		out = strings.ReplaceAll(out, placeOpen+key+placeClose, url.PathEscape(value))
	}
	return out
}

func ExpandRaw(template string, vars map[string]string) string {
	out := template
	for key, value := range vars {
		out = strings.ReplaceAll(out, placeOpen+key+placeClose, value)
	}
	return out
}

func WithinLimit(current, limit int) error {
	if current >= limit {
		return contracts.ErrLimitReached
	}
	return nil
}

func RequiredCredentialKeys(spec contracts.ProviderSpec, scheme string) []string {
	return slices.Clone(spec.AuthCredentialKeys[scheme])
}

func CredentialRefsComplete(spec contracts.ProviderSpec, scheme string, refs map[string]string) bool {
	need := RequiredCredentialKeys(spec, scheme)
	if len(need) == 0 || len(refs) != len(need) {
		return false
	}
	for _, key := range need {
		if refs[key] == "" {
			return false
		}
	}
	return true
}

func SelectCapabilities(identity, repo []string) []string {
	merged := append(slices.Clone(identity), repo...)
	slices.Sort(merged)
	return slices.Compact(merged)
}

func RepoMatches(event string, repo contracts.Repository) bool {
	full := repo.FullName()
	return strings.EqualFold(event, full) || strings.EqualFold(event, repo.Name) && strings.HasSuffix(strings.ToLower(full), "/"+strings.ToLower(event))
}

var runStates = map[string]string{
	"success": contracts.RunSucceeded, "succeeded": contracts.RunSucceeded, "completed": contracts.RunSucceeded, "passed": contracts.RunSucceeded,
	"failure": contracts.RunFailed, "failed": contracts.RunFailed, "error": contracts.RunFailed, "timed_out": contracts.RunFailed,
	"cancelled": contracts.RunCancelled, "canceled": contracts.RunCancelled, "skipped": contracts.RunCancelled, "stopped": contracts.RunCancelled,
	"running": contracts.RunRunning, "in_progress": contracts.RunRunning, "inprogress": contracts.RunRunning, "started": contracts.RunRunning,
	"queued": contracts.RunQueued, "pending": contracts.RunQueued, "created": contracts.RunQueued, "waiting": contracts.RunQueued, "notstarted": contracts.RunQueued,
}

func NormalizeRunState(raw string) (string, bool) {
	state, ok := runStates[strings.ToLower(strings.TrimSpace(raw))]
	return state, ok
}

func LedgerKey(parent, integrationID string, ordinal int) string {
	return parent + contracts.LedgerSeparator + integrationID + ":" + strconv.Itoa(ordinal)
}

func ParamsDigest(parts ...string) string { return digest(parts...) }

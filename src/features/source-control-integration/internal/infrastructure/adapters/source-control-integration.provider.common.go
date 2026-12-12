/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL PROVIDER ADAPTER COMMON (V.3 role 11, H-31, H-86)

 1. Role:
    - Helpers shared by the Git host adapters: catalogue path expansion, credential access, capability mapping and run-state mapping.
 2. Invariants:
    - Paths come from the catalogue entry of the connection, never from literals in code.
    - Every adapter receives its APIClient by injection; none builds an http client.
    - Zero inline comments below this header.
*/
package adapters

import (
	"encoding/base64"
	"net/url"
	"strconv"
	"strings"

	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
	"internal-developer-platform/src/features/source-control-integration/internal/domain/rules"
)

const (
	headerAuthorization = "Authorization"
	bearerPrefix        = "Bearer "
	basicPrefix         = "Basic "
	permPull            = "pull"
	permPush            = "push"
	permAdmin           = "admin"
)

type providerBase struct {
	api *APIClient
}

func repoVars(owner, repo string) map[string]string {
	return map[string]string{"owner": owner, "repo": repo, "project": owner + "/" + repo}
}

func escapePath(path string) string {
	parts := strings.Split(path, "/")
	for i, part := range parts {
		parts[i] = url.PathEscape(part)
	}
	return strings.Join(parts, "/")
}

func expand(t contracts.ProviderTarget, key string, vars map[string]string) string {
	template := t.Spec.Path(key)
	raw := map[string]string{}
	if path, ok := vars["path"]; ok {
		raw["path"] = escapePath(path)
	}
	safe := map[string]string{}
	for name, value := range vars {
		if name != "path" {
			safe[name] = value
		}
	}
	return rules.ExpandRaw(rules.ExpandTemplate(template, safe), raw)
}

func token(t contracts.ProviderTarget) string {
	return t.Credentials[contracts.CredentialKeyToken].Reveal()
}

func bearer(t contracts.ProviderTarget) map[string]string {
	return map[string]string{headerAuthorization: bearerPrefix + token(t)}
}

func basicPAT(t contracts.ProviderTarget) map[string]string {
	return map[string]string{headerAuthorization: basicPrefix + base64.StdEncoding.EncodeToString([]byte(":"+token(t)))}
}

func splitScopes(raw string) []string {
	var out []string
	for _, part := range strings.Split(raw, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}

func permissionCaps(pull, push, admin bool) []string {
	var caps []string
	if pull {
		caps = append(caps, contracts.PurposeRead)
	}
	if push {
		caps = append(caps, contracts.PurposeWriteBranch, contracts.PurposeOpenPR, contracts.PurposeCITrigger)
	}
	if admin {
		caps = append(caps, contracts.PurposeWebhook)
	}
	return caps
}

func asString(value any) string {
	switch typed := value.(type) {
	case string:
		return typed
	case float64:
		return strconv.FormatFloat(typed, 'f', -1, 64)
	}
	return ""
}

func normalizeState(raw string) string {
	state, ok := rules.NormalizeRunState(raw)
	if !ok {
		return contracts.RunQueued
	}
	return state
}

func statusRepoError(status int) error {
	if status == 200 {
		return nil
	}
	return contracts.ErrRepoNotAccessible
}

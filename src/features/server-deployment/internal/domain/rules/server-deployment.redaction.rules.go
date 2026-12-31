/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SERVER DEPLOYMENT LOG REDACTION (V.3 role 07)

 1. Role:
    - Masks credentials in container logs before they leave the platform.
*/
package rules

import "regexp"

const redacted = "[redacted]"

var redactions = []struct {
	pattern *regexp.Regexp
	with    string
}{
	{regexp.MustCompile(`(?s)-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----.*?(-----END [A-Z0-9 ]*PRIVATE KEY-----|$)`), redacted},
	{regexp.MustCompile(`(?i)((?:password|passwd|pwd|secret|token|api[_-]?key|access[_-]?key|secret[_-]?key|authorization)["']?\s*[=:]\s*)(?:"[^"]*"|'[^']*'|(?:(?:bearer|basic|token)\s+)?[^\s,;&"']+)`), "${1}" + redacted},
	{regexp.MustCompile(`(?i)\b(bearer\s+)[A-Za-z0-9._~+/=-]{8,}`), "${1}" + redacted},
	{regexp.MustCompile(`([a-zA-Z][a-zA-Z0-9+.-]*://)[^/\s:@]*:[^/\s@]+@`), "${1}" + redacted + "@"},
}

// shortcut: matches known shapes only; a secret printed without a name is not found.
func Redact(log string) string {
	for _, r := range redactions {
		log = r.pattern.ReplaceAllString(log, r.with)
	}
	return log
}

/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY RESPONSE BOUNDS AND DLP (V.3 role 07, I-185)

 1. Role:
    - RedactText masks credentials and identifiers in vendor text; BoundTrace caps spans, attributes per span and value size.
 2. Invariants:
    - Defense in depth: the collectors redact at ingest, this layer redacts again before any vendor text leaves the API.
    - Redaction is idempotent and keeps benign text unchanged. An attribute whose key names a credential is masked whatever its value.
    - Attributes are kept in key order so a bounded response is deterministic; every cut sets the truncated flag.
    - Pure functions; zero inline comments below this header.
*/
package rules

import (
	"cmp"
	"maps"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
)

var sensitiveKey = regexp.MustCompile(`(?i)(pass(word|wd)?|secret|token|authorization|cookie|api[-_.]?key|credential|private[-_.]?key|session)`)

type redactRule struct {
	pattern     *regexp.Regexp
	replacement string
}

var redactRules = []redactRule{
	{regexp.MustCompile(`-----BEGIN [A-Z ]*PRIVATE KEY-----[\s\S]*`), contracts.RedactedValue},
	{regexp.MustCompile(`(?i)bearer\s+[a-z0-9._~+/=-]{8,}`), "Bearer " + contracts.RedactedValue},
	{regexp.MustCompile(`eyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]*`), contracts.RedactedValue},
	{regexp.MustCompile(`AKIA[0-9A-Z]{16}`), contracts.RedactedValue},
	{regexp.MustCompile(`\b\d{3}-\d{2}-\d{4}\b`), contracts.RedactedValue},
	{regexp.MustCompile(`(?i)\b(pass(?:word|wd)?|secret|token|api[-_]?key|cookie|sid)(\s*[=:]\s*)[^\s",;&]+`), "${1}${2}" + contracts.RedactedValue},
}

func RedactText(text string) string {
	for _, rule := range redactRules {
		text = rule.pattern.ReplaceAllString(text, rule.replacement)
	}
	return text
}

func cutValue(value string, limit int) (string, bool) {
	if len(value) <= limit {
		return value, false
	}
	cut := value[:limit]
	for !utf8.ValidString(cut) && len(cut) > 0 {
		cut = cut[:len(cut)-1]
	}
	return cut, true
}

func boundAttributes(attrs map[string]string, b contracts.TraceBounds) (map[string]string, bool) {
	keys := slices.Sorted(maps.Keys(attrs))
	cut := len(keys) > b.MaxAttributesPerSpan
	out := make(map[string]string, min(len(keys), b.MaxAttributesPerSpan))
	for _, key := range keys[:min(len(keys), b.MaxAttributesPerSpan)] {
		value := contracts.RedactedValue
		if !sensitiveKey.MatchString(key) {
			value = RedactText(attrs[key])
		}
		var clipped bool
		out[key], clipped = cutValue(value, b.MaxAttributeValueBytes)
		cut = cut || clipped
	}
	return out, cut
}

func BoundTrace(spans []contracts.Span, b contracts.TraceBounds) ([]contracts.Span, bool) {
	ordered := slices.Clone(spans)
	slices.SortStableFunc(ordered, func(x, y contracts.Span) int {
		return cmp.Or(cmp.Compare(x.StartNanos, y.StartNanos), strings.Compare(x.SpanID, y.SpanID))
	})
	truncated := len(ordered) > b.MaxSpans
	ordered = ordered[:min(len(ordered), b.MaxSpans)]
	for i := range ordered {
		var cut bool
		ordered[i].Attributes, cut = boundAttributes(ordered[i].Attributes, b)
		ordered[i].Name = RedactText(ordered[i].Name)
		truncated = truncated || cut
	}
	return ordered, truncated
}

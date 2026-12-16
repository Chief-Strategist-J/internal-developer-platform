package rules

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
)

const (
	MaskToken       = "[REDACTED_PII]"
	maskTokenPrefix = "[REDACTED_PII:"
	maskTokenSuffix = "]"
	rootPath        = "$"
	keyPathFormat   = "%s.%s"
	indexPathFormat = "%s[%d]"
	hashHexChars    = 12
	keyNoiseChars   = "_-. "
	panMinDigits    = 13
	panMaxDigits    = 19
	luhnModulus     = 10
	luhnDigitMax    = 9
	ssnAreaInvalid  = "000"
	ssnAreaBadLead  = "666"
	ssnAreaMaxFirst = '8'
	ssnGroupInvalid = "00"
	ssnSerialBad    = "0000"
	ssnAreaLen      = 3
	ssnGroupEnd     = 6
	ssnGroupStart   = 4
	panLeadFirst    = '3'
	panLeadLast     = '6'
	panLeadTwoChar  = '2'
	panLeadTwoMin   = '2'
	panLeadTwoMax   = '7'
	panLeadTwoIdx   = 1
)

type FindingKind string

const (
	KindPAN         FindingKind = "pan"
	KindSSN         FindingKind = "ssn"
	KindJWT         FindingKind = "jwt"
	KindBearerToken FindingKind = "bearer_token"
	KindAPIToken    FindingKind = "api_token"
	KindAWSKey      FindingKind = "aws_access_key"
	KindGCPKey      FindingKind = "gcp_api_key"
	KindPrivateKey  FindingKind = "private_key_pem"
	KindSecretField FindingKind = "secret_field"
)

type Finding struct {
	Kind FindingKind
	Path string
}

type Result struct {
	Payload  any
	Findings []Finding
	DLP      bool
}

type stringRule struct {
	kind     FindingKind
	re       *regexp.Regexp
	validate func(s string, loc []int) bool
}

var (
	uuidRe = regexp.MustCompile(`(?i)\b[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\b`)

	stringRules = []stringRule{
		{KindPrivateKey, regexp.MustCompile(`(?s)-----BEGIN [A-Z ]*PRIVATE KEY-----.*?-----END [A-Z ]*PRIVATE KEY-----`), nil},
		{KindJWT, regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{5,}\.[A-Za-z0-9_-]{5,}\.[A-Za-z0-9_-]*`), nil},
		{KindBearerToken, regexp.MustCompile(`(?i)\bbearer\s+[A-Za-z0-9._~+/=-]{8,}`), nil},
		{KindAWSKey, regexp.MustCompile(`\b(?:AKIA|ASIA|AGPA|AIDA|AROA)[0-9A-Z]{16}\b`), nil},
		{KindGCPKey, regexp.MustCompile(`\bAIza[0-9A-Za-z_-]{35}\b`), nil},
		{KindAPIToken, regexp.MustCompile(`\b(?:gh[pousr]_[A-Za-z0-9]{36,}|github_pat_[A-Za-z0-9_]{22,}|glpat-[A-Za-z0-9_-]{20,}|xox[abprs]-[A-Za-z0-9-]{10,}|sk-[A-Za-z0-9_-]{20,})`), nil},
		{KindSSN, regexp.MustCompile(`\b\d{3}-\d{2}-\d{4}\b`), validSSN},
		{KindPAN, regexp.MustCompile(`\b\d(?:[ -]?\d){12,18}\b`), validPAN},
	}

	sensitiveKeyFragments = []string{
		"password", "passwd", "passphrase", "secret", "token", "apikey", "privatekey",
		"accesskey", "authorization", "credential", "cardnumber", "ssn",
	}
)

type Redactor struct {
	key []byte
}

func NewRedactor(correlationKey []byte) *Redactor {
	return &Redactor{key: slices.Clone(correlationKey)}
}

func (r *Redactor) Redact(payload any) Result {
	var findings []Finding
	out := r.walk(payload, rootPath, &findings)
	return Result{Payload: out, Findings: findings, DLP: len(findings) > 0}
}

func (r *Redactor) mask(raw string) string {
	if len(r.key) == 0 {
		return MaskToken
	}
	mac := hmac.New(sha256.New, r.key)
	mac.Write([]byte(raw))
	return maskTokenPrefix + hex.EncodeToString(mac.Sum(nil))[:hashHexChars] + maskTokenSuffix
}

func (r *Redactor) walk(v any, path string, findings *[]Finding) any {
	switch t := v.(type) {
	case string:
		return r.scanString(t, path, findings)
	case map[string]any:
		return r.walkMap(t, path, findings)
	case map[string]string:
		return r.walkStringMap(t, path, findings)
	case []any:
		return r.walkSlice(t, path, findings)
	case []string:
		return r.walkStrings(t, path, findings)
	}
	return v
}

func (r *Redactor) walkMap(m map[string]any, path string, findings *[]Finding) map[string]any {
	out := make(map[string]any, len(m))
	for _, k := range slices.Sorted(maps.Keys(m)) {
		child := fmt.Sprintf(keyPathFormat, path, k)
		if sensitiveKey(k) && !alreadyMasked(m[k]) {
			*findings = append(*findings, Finding{KindSecretField, child})
			out[k] = r.mask(fmt.Sprint(m[k]))
			continue
		}
		out[k] = r.walk(m[k], child, findings)
	}
	return out
}

func (r *Redactor) walkStringMap(m map[string]string, path string, findings *[]Finding) map[string]string {
	generic := make(map[string]any, len(m))
	for k, v := range m {
		generic[k] = v
	}
	out := make(map[string]string, len(m))
	for k, v := range r.walkMap(generic, path, findings) {
		out[k] = v.(string)
	}
	return out
}

func (r *Redactor) walkSlice(s []any, path string, findings *[]Finding) []any {
	out := make([]any, len(s))
	for i, v := range s {
		out[i] = r.walk(v, fmt.Sprintf(indexPathFormat, path, i), findings)
	}
	return out
}

func (r *Redactor) walkStrings(s []string, path string, findings *[]Finding) []string {
	out := make([]string, len(s))
	for i, v := range s {
		out[i] = r.scanString(v, fmt.Sprintf(indexPathFormat, path, i), findings)
	}
	return out
}

func (r *Redactor) scanString(s, path string, findings *[]Finding) string {
	for _, rule := range stringRules {
		locs := validMatches(s, rule)
		if len(locs) == 0 {
			continue
		}
		*findings = append(*findings, Finding{rule.kind, path})
		s = r.replaceRanges(s, locs)
	}
	return s
}

func (r *Redactor) replaceRanges(s string, locs [][]int) string {
	var b strings.Builder
	last := 0
	for _, loc := range locs {
		b.WriteString(s[last:loc[0]])
		b.WriteString(r.mask(s[loc[0]:loc[1]]))
		last = loc[1]
	}
	b.WriteString(s[last:])
	return b.String()
}

func validMatches(s string, rule stringRule) [][]int {
	var out [][]int
	for _, loc := range rule.re.FindAllStringIndex(s, -1) {
		if rule.validate == nil || rule.validate(s, loc) {
			out = append(out, loc)
		}
	}
	return out
}

func sensitiveKey(key string) bool {
	norm := strings.ToLower(key)
	for _, c := range keyNoiseChars {
		norm = strings.ReplaceAll(norm, string(c), "")
	}
	return slices.ContainsFunc(sensitiveKeyFragments, func(f string) bool { return strings.Contains(norm, f) })
}

func alreadyMasked(v any) bool {
	if v == nil {
		return true
	}
	s, ok := v.(string)
	return ok && (s == "" || strings.HasPrefix(s, MaskToken[:len(maskTokenPrefix)-1]))
}

func validSSN(s string, loc []int) bool {
	v := s[loc[0]:loc[1]]
	area, group, serial := v[:ssnAreaLen], v[ssnGroupStart:ssnGroupStart+2], v[len(v)-4:]
	return area != ssnAreaInvalid && area != ssnAreaBadLead && v[0] <= ssnAreaMaxFirst &&
		group != ssnGroupInvalid && serial != ssnSerialBad
}

func validPAN(s string, loc []int) bool {
	digits := digitsOf(s[loc[0]:loc[1]])
	if len(digits) < panMinDigits || len(digits) > panMaxDigits || !panIssuerPrefix(digits) {
		return false
	}
	return luhnValid(digits) && !insideUUID(s, loc)
}

func panIssuerPrefix(d string) bool {
	if d[0] >= panLeadFirst && d[0] <= panLeadLast {
		return true
	}
	return d[0] == panLeadTwoChar && d[panLeadTwoIdx] >= panLeadTwoMin && d[panLeadTwoIdx] <= panLeadTwoMax
}

func insideUUID(s string, loc []int) bool {
	for _, u := range uuidRe.FindAllStringIndex(s, -1) {
		if loc[0] < u[1] && u[0] < loc[1] {
			return true
		}
	}
	return false
}

func digitsOf(s string) string {
	var b strings.Builder
	for _, c := range s {
		if c >= '0' && c <= '9' {
			b.WriteRune(c)
		}
	}
	return b.String()
}

func luhnValid(d string) bool {
	sum, double := 0, false
	for i := len(d) - 1; i >= 0; i-- {
		n := int(d[i] - '0')
		if double {
			n *= 2
			if n > luhnDigitMax {
				n -= luhnDigitMax
			}
		}
		sum += n
		double = !double
	}
	return sum%luhnModulus == 0
}

/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY DLP TESTS (logs P0-01)

 1. Role:
    - Runs the exact patterns the collectors load (RE2, the same engine) against seeded secrets.
 2. Invariants:
    - No seeded secret survives, benign text is untouched, and redaction is idempotent.
    - Zero inline comments below this header.
*/
package tests

import (
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

const cobDeployDir = "../../../../deploy/k8s/base/observability/"

type cobRule struct {
	pattern     *regexp.Regexp
	replacement string
}

type cobRedaction struct {
	Processors map[string]struct {
		LogStatements []struct {
			Statements []string `yaml:"statements"`
		} `yaml:"log_statements"`
	} `yaml:"processors"`
}

func cobRules(t *testing.T) []cobRule {
	t.Helper()
	raw, err := os.ReadFile(cobDeployDir + "centralized-observability/redaction.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var doc cobRedaction
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	literal := regexp.MustCompile(`"(?:\\.|[^"\\])*"`)
	var out []cobRule
	for _, group := range doc.Processors["transform/redact"].LogStatements {
		for _, statement := range group.Statements {
			if !strings.HasPrefix(statement, "replace_pattern(body, ") {
				continue
			}
			parts := literal.FindAllString(statement, 2)
			pattern, _ := strconv.Unquote(parts[0])
			replacement, _ := strconv.Unquote(parts[1])
			out = append(out, cobRule{regexp.MustCompile(pattern), strings.ReplaceAll(replacement, "$$", "$")})
		}
	}
	if len(out) == 0 {
		t.Fatal("no redaction rules found")
	}
	return out
}

func cobRedact(rules []cobRule, text string) string {
	for _, rule := range rules {
		text = rule.pattern.ReplaceAllString(text, rule.replacement)
	}
	return text
}

func TestLogsP001_SeededSecretsNeverSurvive(t *testing.T) {
	rules := cobRules(t)
	cases := map[string]string{
		`{"password":"hunter2 abc"}`:                   "hunter2",
		`{"access_token": "tok-998877"}`:               "tok-998877",
		`Authorization: Bearer abcdefghijklmnop12345`:  "abcdefghijklmnop",
		`jwt eyJhbGciOi.eyJzdWIi.c2ln`:                 "eyJzdWIi",
		`card 4111 1111 1111 1111 ok`:                  "4111 1111",
		`ssn 123-45-6789`:                              "123-45-6789",
		`login password=s3cr3t done`:                   "s3cr3t",
		`Cookie: sid=abc123`:                           "abc123",
		`key AKIAABCDEFGHIJKLMNOP`:                     "AKIAABCDEFGHIJKLMNOP",
		"-----BEGIN " + "RSA PRIVATE KEY-----\nMIIEow": "MIIEow",
	}
	for input, secret := range cases {
		once := cobRedact(rules, input)
		if strings.Contains(once, secret) {
			t.Errorf("secret survived: %q -> %q", input, once)
		}
		if twice := cobRedact(rules, once); twice != once {
			t.Errorf("not idempotent: %q -> %q", once, twice)
		}
	}
}

func TestLogsP001_BenignTextIsUntouched(t *testing.T) {
	rules := cobRules(t)
	for _, input := range []string{`token_count=4`, `basic information`, `order 1234567 shipped`, `{"level":"info","msg":"ok"}`} {
		if got := cobRedact(rules, input); got != input {
			t.Errorf("over-redaction: %q -> %q", input, got)
		}
	}
}

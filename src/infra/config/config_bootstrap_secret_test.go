package config

import (
	"strings"
	"testing"
)

func TestBootstrapSecretGuard(t *testing.T) {
	strong := strings.Repeat("k", minSecretLength)
	for name, c := range map[string]struct {
		secret string
		isDev  bool
		refuse bool
	}{
		"short outside dev":  {strong[1:], false, true},
		"strong outside dev": {strong, false, false},
		"unset":              {"", false, false},
	} {
		if got := validateBootstrapSecret(c.secret, "production", c.isDev) != nil; got != c.refuse {
			t.Errorf("%s: refused = %v, want %v", name, got, c.refuse)
		}
	}
}

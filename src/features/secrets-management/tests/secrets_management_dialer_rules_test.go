/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SECRETS TARGET DIAL GUARD TESTS (I-84)

 1. Role:
    - Which resolved addresses a tenant-supplied database host may be dialled at.
 2. Invariants:
    - Zero inline comments below this header.
*/
package tests

import (
	"net/netip"
	"testing"

	"internal-developer-platform/src/features/secrets-management/internal/infrastructure/adapters"
)

func TestDialableAddress(t *testing.T) {
	cases := []struct {
		host, addr string
		want       bool
	}{
		{"db.internal", "10.0.0.5", true},
		{"db.internal", "169.254.169.254", false},
		{"db.internal", "::ffff:169.254.169.254", false},
		{"db.internal", "0.0.0.0", false},
		{"db.internal", "127.0.0.1", false},
		{"localhost", "127.0.0.1", true},
		{"::1", "::1", true},
	}
	for _, c := range cases {
		if got := adapters.DialableAddress(c.host, netip.MustParseAddr(c.addr)); got != c.want {
			t.Errorf("%s -> %s: got %v", c.host, c.addr, got)
		}
	}
}

/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ROLLBACK REASONS SEED MIGRATION TESTS (V.3 role 13)

1. Purpose: verifies the reference seed is an idempotent data migration whose down deletes only the seeded codes.
2. Invariants: zero inline comments below this header.
*/

package tests

import (
	"os"
	"strings"
	"testing"
)

const (
	reasonsSeedUp   = "../database/migrations/20261215135100_seed_rollback_reasons.up.sql"
	reasonsSeedDown = "../database/migrations/20261215135100_seed_rollback_reasons.down.sql"
	reasonsSeedCode = "'error_rate_high'"
)

func TestRB_SeedMigrationIsIdempotentAndDownDeletesOnlySeededCodes(t *testing.T) {
	up, err := os.ReadFile(reasonsSeedUp)
	if err != nil {
		t.Fatal(err)
	}
	down, err := os.ReadFile(reasonsSeedDown)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(up), "ON CONFLICT (code) DO NOTHING") {
		t.Fatal("seed must be idempotent on the natural key")
	}
	d := strings.ToUpper(string(down))
	if !strings.Contains(string(down), reasonsSeedCode) || strings.Contains(d, "TRUNCATE") || strings.Contains(d, "DROP") {
		t.Fatal("down must delete only the seeded codes")
	}
}

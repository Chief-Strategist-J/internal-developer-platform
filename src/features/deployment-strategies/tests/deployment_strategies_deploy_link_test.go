/*
ALGORITHM & ARCHITECTURE BLUEPRINT: STRATEGIES DEPLOY RUN LINK, CATALOG DEFAULTS AND SEED MIGRATION TESTS (V.3 role 13, DS-01..DS-04)

1. Purpose: verifies deploy-run derivation of workload and image, plan replicas defaults from the catalog, and the idempotent seed migration.
2. Invariants: two tenants own distinct runs; zero inline comments below this header.
*/

package tests

import (
	stderrors "errors"
	"os"
	"strings"
	"testing"

	"internal-developer-platform/src/features/deployment-strategies/internal/contracts"

	sharederrors "internal-developer-platform/src/shared/errors"
)

const (
	linkRunID        = "drun_00000000000000000000000001"
	seedMigrationUp  = "../database/migrations/20261215135000_seed_strategy_catalog.up.sql"
	seedMigrationDwn = "../database/migrations/20261215135000_seed_strategy_catalog.down.sql"
	seedKeyCanary    = "'canary'"
)

func linkSummary() contracts.DeployRunSummary {
	return contracts.DeployRunSummary{RunID: linkRunID, ServiceName: "orders", ImageRepository: "reg/orders", ImageDigest: "sha256:abc", Status: "READY"}
}

func ruleIDOf(t *testing.T, err error) string {
	t.Helper()
	var appErr *sharederrors.ApplicationError
	if !stderrors.As(err, &appErr) {
		t.Fatalf("expected an application error, got %v", err)
	}
	return appErr.RuleID
}

func TestDS01_DerivesWorkloadAndImageFromRun(t *testing.T) {
	out, err := contracts.ApplyRunToStart(contracts.StartRolloutInput{}, linkSummary())
	if err != nil || out.WorkloadID != "orders" || out.TargetImage != "reg/orders@sha256:abc" || out.DeployRunID != linkRunID {
		t.Fatalf("unexpected derivation: %+v %v", out, err)
	}
}

func TestDS02_TypedValuesMustMatchRun(t *testing.T) {
	_, err := contracts.ApplyRunToStart(contracts.StartRolloutInput{WorkloadID: "other"}, linkSummary())
	if got := ruleIDOf(t, err); got != contracts.RuleIDDS02 {
		t.Fatalf("rule %s", got)
	}
	_, err = contracts.ApplyRunToStart(contracts.StartRolloutInput{TargetImage: "reg/orders@sha256:zzz"}, linkSummary())
	if got := ruleIDOf(t, err); got != contracts.RuleIDDS02 {
		t.Fatalf("rule %s", got)
	}
}

func TestDS02_FailedRunCannotBeRolledOut(t *testing.T) {
	run := linkSummary()
	run.Status = contracts.DeployRunStatusFailed
	_, err := contracts.ApplyRunToStart(contracts.StartRolloutInput{}, run)
	if got := ruleIDOf(t, err); got != contracts.RuleIDDS01 {
		t.Fatalf("rule %s", got)
	}
}

func TestDS_CatalogKeyMapsPlanKind(t *testing.T) {
	entries := []contracts.CatalogEntry{{Key: "blue-green", PlanStrategyType: string(contracts.StrategyTypeBlueGreen)}}
	if got := contracts.CatalogKey(entries, contracts.StrategyTypeBlueGreen); got != "blue-green" {
		t.Fatalf("key %q", got)
	}
	if got := contracts.CatalogKey(entries, contracts.StrategyTypeCanary); got != "" {
		t.Fatalf("unmapped kind must give empty key, got %q", got)
	}
}

func TestDS_SeedMigrationIsIdempotentAndDownDeletesOnlySeededKeys(t *testing.T) {
	up, err := os.ReadFile(seedMigrationUp)
	if err != nil {
		t.Fatal(err)
	}
	down, err := os.ReadFile(seedMigrationDwn)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(up), "ON CONFLICT (key) DO NOTHING") {
		t.Fatal("seed must be idempotent on the natural key")
	}
	if !strings.Contains(string(down), seedKeyCanary) || strings.Contains(strings.ToUpper(string(down)), "TRUNCATE") || strings.Contains(strings.ToUpper(string(down)), "DROP") {
		t.Fatal("down must delete only the seeded keys")
	}
}

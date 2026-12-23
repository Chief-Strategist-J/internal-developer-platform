package tests

import (
	"context"

	"testing"
	"time"

	"internal-developer-platform/src/features/gitops-reconciliation/internal/contracts"
	"internal-developer-platform/src/features/gitops-reconciliation/internal/domain/rules"
	"internal-developer-platform/src/features/gitops-reconciliation/internal/infrastructure/adapters"

	"internal-developer-platform/src/shared/errors"
)

func TestGitOpsReconciliationAdversarialStaleCASConflict(t *testing.T) {
	store := adapters.NewPostgresGitOpsRepositoryAdapter(openDatabase(t))
	now := time.Now().UTC()

	rec := contracts.ReconciliationRecord{
		ID:             unique("rec-cas"),
		TenantID:       unique("tenant-cas"),
		ServiceID:      "svc-cas",
		AppName:        "cas-dev",
		TargetRevision: "rev-1",
		SyncPhase:      contracts.SyncPhasePending,
		HealthStatus:   contracts.HealthStatusProgressing,
		IdempotencyKey: unique("idem-cas"),
		Version:        1,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	if err := store.Save(context.Background(), rec); err != nil {
		t.Fatalf("failed to seed record: %v", err)
	}

	// Update is compare-and-swap on the version the caller last read; the store then moves it to 2.
	if err := store.Update(context.Background(), rec); err != nil {
		t.Fatalf("expected update at the stored version to succeed: %v", err)
	}

	stale := rec
	err := store.Update(context.Background(), stale)
	if err == nil {
		t.Fatal("expected stale CAS update to return conflict error")
	}
	if !errors.IsConflictError(err) {
		t.Fatalf("expected ConflictError, got %T: %v", err, err)
	}
}

func TestGitOpsReconciliationGuardrailBlocksClusterScopedResource(t *testing.T) {
	if err := rules.ValidateTenantProjectGuardrails(true, "ClusterRole"); err == nil {
		t.Fatal("expected guardrail to reject ClusterRole in tenant-scoped project")
	}
}

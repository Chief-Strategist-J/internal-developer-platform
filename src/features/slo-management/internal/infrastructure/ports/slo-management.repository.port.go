/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SLO MANAGEMENT REPOSITORY PORT

 1. Role:
    - Declares the persistence boundary for tenant_ref, SLO definitions, append-only evaluations,
    alert dispatches, error budget freezes, VP/Director overrides, monthly scorecards, and outbox events.
 2. Invariants:
    - Zero database/sql types leak across this port.
    - All mutating commands use atomic *WithOutbox persistence and optimistic version checks.
    - Zero comments below package declaration.
*/
package ports

import (
	"context"
	"time"

	"internal-developer-platform/src/features/slo-management/internal/contracts"
	"internal-developer-platform/src/shared/types"
)

type PersistEvaluationInput struct {
	SLO              contracts.SLODefinition
	SLOChanged       bool
	ExpectedSLOVer   int64
	Evaluation       contracts.SLOEvaluation
	Freeze           *contracts.ErrorBudgetFreeze
	RecoverFreezeID  string
	RecoverFreezeVer int64
	OutboxEvents     []contracts.OutboxEvent
}

type SLORepositoryPort interface {
	types.OwnershipSource
	UpsertTenantRef(ctx context.Context, tenantID string, status string, now time.Time) error

	CreateSLODefinitionWithOutbox(ctx context.Context, slo contracts.SLODefinition, evt contracts.OutboxEvent) error
	GetSLODefinitionByID(ctx context.Context, tenantID string, id string) (*contracts.SLODefinition, error)
	GetSLODefinitionByService(ctx context.Context, tenantID string, serviceName string) (*contracts.SLODefinition, error)
	ListSLODefinitions(ctx context.Context, filter contracts.SLOFilter) ([]contracts.SLODefinition, error)
	UpdateSLOLifecycleWithOutbox(ctx context.Context, slo contracts.SLODefinition, expectedVer int64, evt contracts.OutboxEvent) error

	UpdateSLOSpecWithOutbox(ctx context.Context, slo contracts.SLODefinition, expectedVer int64, evt contracts.OutboxEvent) error

	PersistEvaluationWithFreezeAndOutbox(ctx context.Context, in PersistEvaluationInput) error
	GetEvaluationBefore(ctx context.Context, tenantID, sloID string, before time.Time) (*contracts.SLOEvaluation, error)
	GetScorecardByMonth(ctx context.Context, tenantID, month string) (*contracts.MonthlyScorecard, error)
	GetLatestEvaluationBySLO(ctx context.Context, tenantID string, sloID string) (*contracts.SLOEvaluation, error)
	ListEvaluationsBySLO(ctx context.Context, tenantID, sloID, afterID string, limit int) ([]contracts.SLOEvaluation, error)

	CreateAlertDispatchIntent(ctx context.Context, d contracts.AlertDispatch) (*contracts.AlertDispatch, error)
	UpdateAlertDispatchWithOutbox(ctx context.Context, d contracts.AlertDispatch, expectedVer int64, evt *contracts.OutboxEvent) error

	GetActiveFreezeBySLO(ctx context.Context, tenantID string, sloID string) (*contracts.ErrorBudgetFreeze, error)

	CreateOverrideWithOutbox(ctx context.Context, ov contracts.BudgetOverride, evt contracts.OutboxEvent) error
	GetOverrideByID(ctx context.Context, tenantID string, id string) (*contracts.BudgetOverride, error)
	GetOverrideByTokenHash(ctx context.Context, tenantID string, tokenHash string) (*contracts.BudgetOverride, error)
	ConsumeOverrideWithOutbox(ctx context.Context, ov contracts.BudgetOverride, expectedVer int64, now time.Time, evt contracts.OutboxEvent) error
	UpdateOverrideStatusWithOutbox(ctx context.Context, ov contracts.BudgetOverride, expectedVer int64, evt contracts.OutboxEvent) error

	SaveMonthlyScorecardWithOutbox(ctx context.Context, sc contracts.MonthlyScorecard, evt contracts.OutboxEvent) error
	ListMonthlyScorecards(ctx context.Context, filter contracts.ScorecardFilter) ([]contracts.MonthlyScorecard, error)
}

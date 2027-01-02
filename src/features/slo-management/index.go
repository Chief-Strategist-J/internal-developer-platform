/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SLO MANAGEMENT FEATURE INDEX (V.3 role 13, X-03, X-05)

 1. Public Surface:
    - Exports only SLOManagementModule, BuildModule, ModuleDeps, PolicyConfig, BurnWindowRule,
    FreezeMode, DeploymentType, PromQLConfig, NotifierConfig, and SLOBudgetGateProvider.
    - Keeps internal domain, service, ports, and adapters encapsulated behind internal/.
 2. Invariants:
    - Zero comments below the package declaration.
*/
package slomanagement

import (
	"context"

	"internal-developer-platform/src/features/slo-management/internal/contracts"
)

type PolicyConfig = contracts.SLOPolicyConfig
type BurnWindowRule = contracts.BurnWindowRule
type FreezeMode = contracts.FreezeMode
type DeploymentType = contracts.DeploymentType

const (
	FreezeModeEnforce   FreezeMode = contracts.FreezeModeEnforce
	FreezeModeAuditOnly FreezeMode = contracts.FreezeModeAuditOnly

	DeploymentTypeFeature     DeploymentType = contracts.DeploymentTypeFeature
	DeploymentTypeReliability DeploymentType = contracts.DeploymentTypeReliability
	DeploymentTypeHotfix      DeploymentType = contracts.DeploymentTypeHotfix
	DeploymentTypeBugfix      DeploymentType = contracts.DeploymentTypeBugfix
	DeploymentTypeRollback    DeploymentType = contracts.DeploymentTypeRollback
)

type IncidentRef = contracts.IncidentRef

type IncidentLookup = contracts.IncidentLookup

type BudgetGateRequest struct {
	TenantID       string
	ServiceName    string
	DeploymentType DeploymentType
	DeploymentID   string
	OverrideToken  string
	Enforce        bool
}

type BudgetGateDecision struct {
	Allowed            bool
	FreezeActive       bool
	FreezeMode         FreezeMode
	ReasonCode         string
	Reason             string
	RemainingBudgetPpm int64
	SLOID              string
	OverrideConsumed   bool
}

type SLOBudgetGateProvider interface {
	CheckDeploymentBudgetGate(ctx context.Context, req BudgetGateRequest) (BudgetGateDecision, error)
}

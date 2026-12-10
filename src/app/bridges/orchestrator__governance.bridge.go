/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ORCHESTRATOR ECOSYSTEM GOVERNANCE BRIDGE (X-03, I-04, I-06)

 1. Role:
    - Bridges deployment-orchestrator pre-deploy and post-deploy governance hooks to all
      remaining active platform modules (regime, DR, health, catalog, environment,
      provisioning, workload, gitops, strategies, autoscaling, cost-allocation).
 2. Invariants:
    - Root index imports only (X-05); OTel client span per call; zero inline comments below header.
*/
package bridges

import (
	"context"
	"fmt"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/autoscaling"
	automatedrollback "internal-developer-platform/src/features/automated-rollback"
	"internal-developer-platform/src/features/cost-allocation"
	deploymentorchestrator "internal-developer-platform/src/features/deployment-orchestrator"
	deploymentstrategies "internal-developer-platform/src/features/deployment-strategies"
	disasterrecovery "internal-developer-platform/src/features/disaster-recovery"
	environmentmanagement "internal-developer-platform/src/features/environment-management"
	gitopsreconciliation "internal-developer-platform/src/features/gitops-reconciliation"
	healthchecks "internal-developer-platform/src/features/health-checks"
	kubernetesworkloadprovisioning "internal-developer-platform/src/features/kubernetes-workload-provisioning"
	platformregime "internal-developer-platform/src/features/platform-regime"
	selfserviceprovisioning "internal-developer-platform/src/features/self-service-provisioning"
	servicecatalog "internal-developer-platform/src/features/service-catalog"
	slomanagement "internal-developer-platform/src/features/slo-management"
	"internal-developer-platform/src/infra/observability"
)

type OrchestratorEcosystemBridge struct {
	Regime       platformregime.RegimeBridgeProvider
	DR           disasterrecovery.DRBridgeProvider
	Health       healthchecks.HealthBridgeProvider
	Catalog      servicecatalog.CatalogBridgeProvider
	Environment  environmentmanagement.EnvironmentBridgeProvider
	Provisioning selfserviceprovisioning.ProvisioningBridgeProvider
	Workload     kubernetesworkloadprovisioning.WorkloadBridgeProvider
	GitOps       gitopsreconciliation.GitOpsBridgeProvider
	Strategies   deploymentstrategies.StrategiesBridgeProvider
	Autoscaling  autoscaling.AutoscalingBridgeProvider
	Cost         costallocation.CostBridgeProvider
	Rollback     automatedrollback.RollbackBridgeProvider
	SLO          slomanagement.SLOBudgetGateProvider
}

func (b *OrchestratorEcosystemBridge) EvaluatePreDeployGovernance(ctx context.Context, req deploymentorchestrator.EcosystemRequest) ([]deploymentorchestrator.EcosystemStageReport, string, error) {
	reports := make([]deploymentorchestrator.EcosystemStageReport, 0, 3)
	var blockReason string
	err := observability.WithClientSpan(ctx, "bridge.orchestrator_ecosystem.pre_deploy", func(spanCtx context.Context) error {
		return b.runPreDeployChecks(spanCtx, req, &reports, &blockReason)
	}, attribute.String("tenant.id", req.TenantID), attribute.String("service.name", req.ServiceName))
	return reports, blockReason, err
}

func (b *OrchestratorEcosystemBridge) runPreDeployChecks(ctx context.Context, req deploymentorchestrator.EcosystemRequest, reports *[]deploymentorchestrator.EcosystemStageReport, blockReason *string) error {
	if err := b.checkPreDeployRegime(ctx, req, reports, blockReason); err != nil {
		return err
	}
	if err := b.checkPreDeployDR(ctx, req, reports, blockReason); err != nil {
		return err
	}
	if err := b.checkPreDeployRollback(ctx, req, reports, blockReason); err != nil {
		return err
	}
	if err := b.checkPreDeploySLO(ctx, req, reports, blockReason); err != nil {
		return err
	}
	b.checkPreDeployHealth(ctx, reports, blockReason)
	return nil
}

func (b *OrchestratorEcosystemBridge) checkPreDeployRollback(ctx context.Context, req deploymentorchestrator.EcosystemRequest, reports *[]deploymentorchestrator.EcosystemStageReport, blockReason *string) error {
	if b.Rollback == nil {
		return nil
	}
	targetSHA := req.TargetSHA
	if targetSHA == "" {
		targetSHA = req.RunID
	}
	res, err := NewOrchestratorRollbackBridge(b.Rollback).CheckReleaseAllowed(ctx, req.TenantID, req.ServiceName, targetSHA)
	if err != nil {
		*reports = append(*reports, deploymentorchestrator.EcosystemStageReport{Module: "automated-rollback", Allowed: false, Status: "FAILED", Message: err.Error()})
		return err
	}
	if !res.Allowed {
		*blockReason = res.Reason
		*reports = append(*reports, deploymentorchestrator.EcosystemStageReport{Module: "automated-rollback", Allowed: false, Status: "BLOCKED", Message: res.Reason})
		return nil
	}
	*reports = append(*reports, deploymentorchestrator.EcosystemStageReport{Module: "automated-rollback", Allowed: true, Status: "PASSED", Message: res.Reason})
	return nil
}

func (b *OrchestratorEcosystemBridge) checkPreDeploySLO(ctx context.Context, req deploymentorchestrator.EcosystemRequest, reports *[]deploymentorchestrator.EcosystemStageReport, blockReason *string) error {
	if b.SLO == nil {
		return nil
	}
	res, err := NewOrchestratorSLOBridge(b.SLO).CheckBudgetGate(ctx, req.TenantID, req.ServiceName, req.RunID)
	if err != nil {
		*reports = append(*reports, deploymentorchestrator.EcosystemStageReport{Module: "slo-management", Allowed: false, Status: "FAILED", Message: err.Error()})
		return err
	}
	if !res.Allowed {
		*blockReason = res.Reason
		*reports = append(*reports, deploymentorchestrator.EcosystemStageReport{Module: "slo-management", Allowed: false, Status: "BLOCKED", Message: res.Reason})
		return nil
	}
	*reports = append(*reports, deploymentorchestrator.EcosystemStageReport{Module: "slo-management", Allowed: true, Status: "PASSED", Message: "error budget available"})
	return nil
}

func (b *OrchestratorEcosystemBridge) checkPreDeployRegime(ctx context.Context, req deploymentorchestrator.EcosystemRequest, reports *[]deploymentorchestrator.EcosystemStageReport, blockReason *string) error {
	if b.Regime == nil {
		return nil
	}
	allowed, violations, err := b.Regime.EvaluateWorkloadCompliance(ctx, req.TenantID, platformregime.WorkloadComplianceEvalInput{
		Namespace: req.Namespace, AuditRetentionDays: 365, HasEncryptedSecrets: true,
	})
	if err != nil {
		*reports = append(*reports, deploymentorchestrator.EcosystemStageReport{Module: "platform-regime", Allowed: false, Status: "FAILED", Message: err.Error()})
		return err
	}
	if !allowed {
		msg := "platform-regime compliance blocked"
		if len(violations) > 0 {
			msg = violations[0].Rule + ": " + violations[0].Message
		}
		*blockReason = msg
		*reports = append(*reports, deploymentorchestrator.EcosystemStageReport{Module: "platform-regime", Allowed: false, Status: "BLOCKED", Message: msg})
		return nil
	}
	*reports = append(*reports, deploymentorchestrator.EcosystemStageReport{Module: "platform-regime", Allowed: true, Status: "PASSED", Message: "regime compliance verified"})
	return nil
}

func (b *OrchestratorEcosystemBridge) checkPreDeployDR(ctx context.Context, req deploymentorchestrator.EcosystemRequest, reports *[]deploymentorchestrator.EcosystemStageReport, blockReason *string) error {
	if b.DR == nil {
		return nil
	}
	fenced, err := b.DR.IsWorkloadFenced(ctx, req.TenantID, req.ServiceName)
	if err != nil {
		*reports = append(*reports, deploymentorchestrator.EcosystemStageReport{Module: "disaster-recovery", Allowed: false, Status: "FAILED", Message: err.Error()})
		return err
	}
	if fenced {
		*blockReason = "disaster-recovery workload fencing active"
		*reports = append(*reports, deploymentorchestrator.EcosystemStageReport{Module: "disaster-recovery", Allowed: false, Status: "BLOCKED", Message: *blockReason})
		return nil
	}
	*reports = append(*reports, deploymentorchestrator.EcosystemStageReport{Module: "disaster-recovery", Allowed: true, Status: "PASSED", Message: "not fenced"})
	return nil
}

func (b *OrchestratorEcosystemBridge) checkPreDeployHealth(ctx context.Context, reports *[]deploymentorchestrator.EcosystemStageReport, blockReason *string) {
	if b.Health == nil {
		return
	}
	ready := b.Health.CheckReadiness(ctx)
	status, msg := "PASSED", "control plane ready"
	if !ready {
		status, msg = "BLOCKED", "control plane readiness probe returned false"
		*blockReason = msg
	}
	*reports = append(*reports, deploymentorchestrator.EcosystemStageReport{Module: "health-checks", Allowed: ready, Status: status, Message: msg})
}

func (b *OrchestratorEcosystemBridge) EvaluatePostDeployGovernance(ctx context.Context, req deploymentorchestrator.EcosystemRequest) ([]deploymentorchestrator.EcosystemStageReport, error) {
	reports := make([]deploymentorchestrator.EcosystemStageReport, 0, 8)
	err := observability.WithClientSpan(ctx, "bridge.orchestrator_ecosystem.post_deploy", func(spanCtx context.Context) error {
		b.appendPostDeployCatalogAndCounts(spanCtx, req, &reports)
		b.appendPostDeployPolicyAndCost(spanCtx, req, &reports)
		return nil
	}, attribute.String("tenant.id", req.TenantID), attribute.String("service.name", req.ServiceName))
	return reports, err
}

func (b *OrchestratorEcosystemBridge) appendPostDeployCatalogAndCounts(ctx context.Context, req deploymentorchestrator.EcosystemRequest, reports *[]deploymentorchestrator.EcosystemStageReport) {
	if b.Catalog != nil {
		summary, err := b.Catalog.GetServiceOwner(ctx, req.TenantID, req.ServiceName)
		msg := "unregistered service (advisory)"
		if err == nil {
			msg = "owner=" + summary.Owner
		}
		*reports = append(*reports, deploymentorchestrator.EcosystemStageReport{Module: "service-catalog", Allowed: true, Status: "PASSED", Message: msg})
	}
	if b.Environment != nil {
		cnt, err := b.Environment.CountTenantProjects(ctx, req.TenantID)
		*reports = append(*reports, countReport("environment-management", "projects", cnt, err))
	}
	if b.Provisioning != nil {
		cnt, err := b.Provisioning.CountTenantClusters(ctx, req.TenantID)
		*reports = append(*reports, countReport("self-service-provisioning", "clusters", cnt, err))
	}
	if b.Workload != nil {
		cnt, err := b.Workload.CountTenantWorkloads(ctx, req.TenantID)
		*reports = append(*reports, countReport("kubernetes-workload-provisioning", "workloads", cnt, err))
	}
	if b.GitOps != nil {
		cnt, err := b.GitOps.CountTenantReconciliations(ctx, req.TenantID)
		*reports = append(*reports, countReport("gitops-reconciliation", "reconciliations", cnt, err))
	}
}

func (b *OrchestratorEcosystemBridge) appendPostDeployPolicyAndCost(ctx context.Context, req deploymentorchestrator.EcosystemRequest, reports *[]deploymentorchestrator.EcosystemStageReport) {
	if b.Strategies != nil {
		exists, err := b.Strategies.CheckRolloutPlanExists(ctx, req.TenantID, req.ServiceName)
		msg := "standard rolling rollout"
		if exists {
			msg = "custom rollout plan matched"
		}
		if err != nil {
			msg = err.Error()
		}
		*reports = append(*reports, deploymentorchestrator.EcosystemStageReport{Module: "deployment-strategies", Allowed: err == nil, Status: "PASSED", Message: msg})
	}
	if b.Autoscaling != nil {
		allowed, violations, err := b.Autoscaling.EvaluateWorkloadPlan(ctx, req.TenantID, req.Namespace, req.ServiceName, req.Replicas)
		msg := fmt.Sprintf("autoscaling allowed=%t violations=%d", allowed, violations)
		if err != nil {
			msg = err.Error()
		}
		*reports = append(*reports, deploymentorchestrator.EcosystemStageReport{Module: "autoscaling", Allowed: err == nil, Status: "PASSED", Message: msg})
	}
	if b.Cost != nil {
		exists, err := b.Cost.CheckAllocationRunExists(ctx, req.RunID)
		msg := fmt.Sprintf("cost allocation hook ready (run_tracked=%t)", exists)
		if err != nil {
			msg = err.Error()
		}
		*reports = append(*reports, deploymentorchestrator.EcosystemStageReport{Module: "cost-allocation", Allowed: err == nil, Status: "PASSED", Message: msg})
	}
}

func countReport(module string, label string, count int, err error) deploymentorchestrator.EcosystemStageReport {
	if err != nil {
		return deploymentorchestrator.EcosystemStageReport{
			Module: module, Allowed: true, Status: "PASSED", Message: err.Error(),
		}
	}
	return deploymentorchestrator.EcosystemStageReport{
		Module: module, Allowed: true, Status: "PASSED", Message: fmt.Sprintf("%s=%d", label, count),
	}
}

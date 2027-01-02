"use client";

import React from "react";
import { AutoscalingViewComponent } from "./autoscaling/index";
import { DeploymentStrategiesViewComponent } from "./deployment-strategies/index";
import { DisasterRecoveryViewComponent } from "./disaster-recovery/index";
import { EnvironmentManagementViewComponent } from "./environment-management/index";
import { GitOpsReconciliationViewComponent } from "./gitops-reconciliation/index";
import { InfrastructureAsCodeViewComponent } from "./infrastructure-as-code/index";
import { KubernetesWorkloadProvisioningViewComponent } from "./kubernetes-workload-provisioning/index";
import { SelfServiceProvisioningViewComponent } from "./self-service-provisioning/index";

export function buildDeliveryInfraConsoles(props: {
  token: string;
  baseUrl: string;
  onSignIn: () => void;
  deployRuns?: React.ComponentProps<typeof DeploymentStrategiesViewComponent>["deployRuns"];
  strategiesDefaultTab?: React.ComponentProps<typeof DeploymentStrategiesViewComponent>["defaultTab"];
  onOpenConnectors?: () => void;
  onOpenClusters?: () => void;
  onOpenIncidents?: () => void;
}): Record<string, React.ReactNode> {
  const { deployRuns, strategiesDefaultTab, onOpenConnectors, onOpenClusters, onOpenIncidents, ...common } = props;
  return {
    "deployment-strategies": <DeploymentStrategiesViewComponent {...common} deployRuns={deployRuns} defaultTab={strategiesDefaultTab} />,
    "gitops-reconciliation": <GitOpsReconciliationViewComponent {...common} />,
    "environment-management": <EnvironmentManagementViewComponent {...common} />,
    "infrastructure-as-code": <InfrastructureAsCodeViewComponent {...common} />,
    "kubernetes-workload-provisioning": <KubernetesWorkloadProvisioningViewComponent {...common} onOpenIncidents={onOpenIncidents} />,
    "autoscaling": <AutoscalingViewComponent {...common} />,
    "disaster-recovery": <DisasterRecoveryViewComponent {...common} />,
    "self-service-provisioning": <SelfServiceProvisioningViewComponent {...common} onOpenConnectors={onOpenConnectors} onOpenClusters={onOpenClusters} />
  };
}

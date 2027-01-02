import { RollbackOverview } from "../../features/automated-rollback/ui/automated-rollback.overview";
import { ClustersOverview, DockerHostsCard } from "../../features/cluster-overview/ui/cluster-overview.overview";
import { DeploymentsOverview } from "../../features/deployment-orchestrator/ui/deployment-orchestrator.overview";
import { StrategiesOverview } from "../../features/deployment-strategies/ui/deployment-strategies.overview";
import { GitOpsOverview } from "../../features/gitops-reconciliation/ui/gitops-reconciliation.overview";
import { CloudConnectionsCard, InfrastructureOverview } from "../../features/infrastructure-as-code/ui/infrastructure-as-code.overview";
import { MeshOverview } from "../../features/mesh/ui/mesh.overview";
import { RoutingOverview } from "../../features/routing/ui/routing.overview";
import { DomainsOverview } from "../../features/service-catalog/ui/service-catalog.domains.overview";
import { GitConnectionsCard, SourceControlOverview } from "../../features/source-control-integration/ui/source-control-integration.overview";
import { OverviewGrid } from "../../shared/ui/watch-card";
import type { OverviewProps, Overviews } from "./types";

// Composed here because each card belongs to another feature.
function ConnectorsOverview(props: Readonly<OverviewProps>) {
  return (
    <OverviewGrid>
      <CloudConnectionsCard {...props} />
      <GitConnectionsCard {...props} />
      <DockerHostsCard {...props} />
    </OverviewGrid>
  );
}

export const DELIVERY_OVERVIEWS: Overviews = {
  "deployment-orchestrator": DeploymentsOverview,
  "deployment-strategies": StrategiesOverview,
  "automated-rollback": RollbackOverview,
  "gitops-reconciliation": GitOpsOverview,
  "source-control-integration": SourceControlOverview,
  "cluster-overview": ClustersOverview,
  "infrastructure-as-code": InfrastructureOverview,
  "mesh": MeshOverview,
  "routing": RoutingOverview,
  "domains": DomainsOverview,
  "connectors": ConnectorsOverview
};

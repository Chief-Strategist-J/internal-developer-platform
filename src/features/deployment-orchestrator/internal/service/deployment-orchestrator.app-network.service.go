/*
ALGORITHM & ARCHITECTURE BLUEPRINT: APPLICATION DEPLOYMENT NETWORK PUBLICATION (V.3 role 07)

 1. Role:
    - After a healthy rollout, hands the stored network intent to the network services as the requester.
 2. Invariants:
    - A network failure never fails a healthy workload; it is recorded on the NETWORK phase.
    - Zero inline comments below this header.
*/
package service

import (
	"context"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/infrastructure/ports"
)

const maxPhaseMessage = 2000

func (s *DeploymentOrchestratorService) WithAppNetwork(network ports.AppNetworkPort) *DeploymentOrchestratorService {
	s.network = network
	return s
}

func (s *DeploymentOrchestratorService) publishNetwork(ctx context.Context, dep *contracts.ApplicationDeployment, req contracts.DeployRequest) error {
	network, err := s.execRepo.GetAppDeploymentNetwork(ctx, dep.TenantID, dep.ID)
	if err != nil || network == nil {
		return err
	}
	dep.Phases = append(dep.Phases, s.networkPhase(ctx, *dep, req, *network))
	return nil
}

func (s *DeploymentOrchestratorService) networkPhase(ctx context.Context, dep contracts.ApplicationDeployment, req contracts.DeployRequest, network contracts.DeploymentNetwork) contracts.DeploymentPhase {
	phase := contracts.DeploymentPhase{Name: contracts.PhaseNetwork, Status: contracts.PhaseSkipped}
	switch {
	case network.DomainID == "":
		phase.Message = "no domain was requested; sidecar injection is enabled per namespace by a platform admin in the mesh page"
	case s.network == nil || dep.RequestedBy == nil:
		phase.Status, phase.Message = contracts.PhaseFailed, "network services or the requester are unavailable"
	default:
		phase.Status = contracts.PhaseSucceeded
		message, err := s.network.PublishAppNetwork(ctx, contracts.AppNetworkPublication{
			TenantID: dep.TenantID, ActorID: dep.RequestedBy.ID, Environment: dep.Environment, ClusterID: dep.Target.ClusterID,
			Namespace: req.Namespace, Service: req.ServiceName, Port: req.Port, Network: network,
		})
		if err != nil {
			phase.Status, message = contracts.PhaseFailed, err.Error()
		}
		phase.Message = message[:min(len(message), maxPhaseMessage)]
	}
	return phase
}

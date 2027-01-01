/*
ALGORITHM & ARCHITECTURE BLUEPRINT: OBSERVABILITY <-> SERVER DEPLOYMENT BRIDGE (X-03)

 1. Role:
    - Gives observability what another feature owns, in observability's own types.
 2. Invariants:
    - The other module is resolved on each call because it is built later.
    - Zero inline comments below this header.
*/
package bridges

import (
	"context"
	"time"

	observability "internal-developer-platform/src/features/centralized-observability"
	serverdeployment "internal-developer-platform/src/features/server-deployment"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

const (
	obsServersBridgeID = "centralized-observability-server-deployment"
	obsServersProvider = "server deployment"
)

type ObservabilityServerBridge struct {
	servers    func() *serverdeployment.ServerDeploymentModule
	hopTimeout time.Duration
}

func NewObservabilityServerBridge(servers func() *serverdeployment.ServerDeploymentModule, hopTimeout time.Duration) *ObservabilityServerBridge {
	return &ObservabilityServerBridge{servers: servers, hopTimeout: hopTimeout}
}

func (b *ObservabilityServerBridge) spec(operation string) bridgeCallSpec {
	return bridgeCallSpec{
		spanName: "bridge.observability_servers." + operation, integrationID: obsServersBridgeID,
		operation: operation, hopTimeout: b.hopTimeout,
		providerNil: b.servers() == nil, providerName: obsServersProvider,
	}
}

func notFound(err error) bool {
	appErr, ok := sharedErrors.AsApplicationError(err)
	return ok && appErr.CanonicalCode == "NOT_FOUND"
}

func (b *ObservabilityServerBridge) Server(ctx context.Context, tenantID, serverID string) (observability.ServerInfo, bool, error) {
	info, err := runBridgeCall(ctx, b.spec("server"), observability.ServerInfo{}, func(callCtx context.Context) (observability.ServerInfo, error) {
		host, containers, err := b.servers().Server(callCtx, tenantID, serverID)
		return observability.ServerInfo{Host: host, HasContainers: containers}, err
	})
	if notFound(err) {
		return observability.ServerInfo{}, false, nil
	}
	return info, err == nil, err
}

func (b *ObservabilityServerBridge) Checks(ctx context.Context, afterKey string, limit int) ([]observability.ApplicationCheck, error) {
	return runBridgeCall(ctx, b.spec("health_checks"), []observability.ApplicationCheck(nil), func(callCtx context.Context) ([]observability.ApplicationCheck, error) {
		checks, err := b.servers().HealthChecks(callCtx, afterKey, limit)
		out := make([]observability.ApplicationCheck, 0, len(checks))
		for _, c := range checks {
			out = append(out, observability.ApplicationCheck{TenantID: c.TenantID, ID: c.ID, Spec: observability.HealthCheckSpec{
				Type: c.Type, Target: c.Target, ServerID: c.ServerID, PeriodSeconds: c.PeriodSeconds, TimeoutSeconds: c.TimeoutSeconds,
				FailureThreshold: c.FailureThreshold, SuccessThreshold: c.SuccessThreshold,
			}})
		}
		return out, err
	})
}

func (b *ObservabilityServerBridge) Check(ctx context.Context, tenantID, id string) (observability.ApplicationCheck, bool, error) {
	check, err := runBridgeCall(ctx, b.spec("health_check"), observability.ApplicationCheck{}, func(callCtx context.Context) (observability.ApplicationCheck, error) {
		c, err := b.servers().HealthCheck(callCtx, tenantID, id)
		return observability.ApplicationCheck{TenantID: c.TenantID, ID: c.ID, Spec: observability.HealthCheckSpec{
			Type: c.Type, Target: c.Target, ServerID: c.ServerID, PeriodSeconds: c.PeriodSeconds, TimeoutSeconds: c.TimeoutSeconds,
			FailureThreshold: c.FailureThreshold, SuccessThreshold: c.SuccessThreshold,
		}}, err
	})
	if notFound(err) {
		return observability.ApplicationCheck{}, false, nil
	}
	return check, err == nil, err
}

func (b *ObservabilityServerBridge) PlanRetention(ctx context.Context, tenantID, actorID, componentID, retention string) (string, error) {
	return runBridgeCall(ctx, b.spec("plan_retention"), "", func(callCtx context.Context) (string, error) {
		return b.servers().PlanRetention(callCtx, tenantID, actorID, componentID, retention)
	})
}

func (b *ObservabilityServerBridge) Hosts(ctx context.Context, tenantID, afterID string, limit int) ([]observability.RegisteredHost, error) {
	return runBridgeCall(ctx, b.spec("hosts"), []observability.RegisteredHost(nil), func(callCtx context.Context) ([]observability.RegisteredHost, error) {
		servers, err := b.servers().Servers(callCtx, tenantID, afterID, limit)
		out := make([]observability.RegisteredHost, 0, len(servers))
		for _, s := range servers {
			out = append(out, observability.RegisteredHost{ID: s.ID, Name: s.Name, Host: s.Host})
		}
		return out, err
	})
}

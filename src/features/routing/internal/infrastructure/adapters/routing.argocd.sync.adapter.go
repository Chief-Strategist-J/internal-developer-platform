/*
ALGORITHM & ARCHITECTURE BLUEPRINT: Routing ARGO CD SYNC ADAPTER

  - Asks Argo CD to sync the application and reports whether the commit is live.
*/
package adapters

import (
	"context"

	"internal-developer-platform/src/features/routing/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/clients/argocd"
)

var _ ports.GitOpsSyncPort = (*ArgoCDSyncAdapter)(nil)

type ArgoCDSyncAdapter struct {
	client *argocd.ArgoCDClient
}

func NewArgoCDSyncAdapter(client *argocd.ArgoCDClient) *ArgoCDSyncAdapter {
	return &ArgoCDSyncAdapter{client: client}
}

func (a *ArgoCDSyncAdapter) Sync(ctx context.Context, application, revision string) (ports.SyncState, error) {
	app, err := a.client.GetApplication(ctx, application)
	if err != nil {
		return ports.SyncState{}, err
	}
	if app.Status.Sync.Revision == revision && app.Status.Sync.Status == argocd.SyncPhaseSynced {
		return ports.SyncState{
			Done:   app.Status.Health.Status == argocd.HealthStatusHealthy,
			Failed: app.Status.Health.Status == argocd.HealthStatusDegraded,
		}, nil
	}
	_, err = a.client.TriggerSync(ctx, application, revision, true, false)
	return ports.SyncState{}, err
}

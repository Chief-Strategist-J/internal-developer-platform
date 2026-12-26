package adapters

import (
	"context"
	"slices"
	"strings"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/gitops-reconciliation/internal/contracts"
	"internal-developer-platform/src/features/gitops-reconciliation/internal/domain/rules"
	"internal-developer-platform/src/infra/clients/argocd"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/constants"
	"internal-developer-platform/src/shared/errors"
)

type ArgoCDClientAdapter struct {
	client *argocd.ArgoCDClient
}

func NewLiveArgoCDClientAdapter(client *argocd.ArgoCDClient) *ArgoCDClientAdapter {
	return &ArgoCDClientAdapter{
		client: client,
	}
}

type UnconfiguredArgoCDAdapter struct{}

func NewUnconfiguredArgoCDAdapter() *UnconfiguredArgoCDAdapter {
	return &UnconfiguredArgoCDAdapter{}
}

func (a *UnconfiguredArgoCDAdapter) fail() error {
	return errors.NewDownstreamUnavailableError(constants.ErrArgoCDNotConfigured)
}

func (a *UnconfiguredArgoCDAdapter) TriggerSync(context.Context, string, string, bool, bool) (int, error) {
	return 0, a.fail()
}

func (a *UnconfiguredArgoCDAdapter) GetApplicationStatus(context.Context, string) (contracts.SyncPhase, contracts.HealthStatus, string, error) {
	return contracts.SyncPhaseFailed, contracts.HealthStatusUnknown, "", a.fail()
}

func (a *UnconfiguredArgoCDAdapter) DiffManifests(context.Context, string, string) ([]rules.ResourceManifest, rules.DriftReport, error) {
	return nil, rules.DriftReport{}, a.fail()
}

func (a *UnconfiguredArgoCDAdapter) GetDetailedDrift(context.Context, string, string) (*contracts.DetailedDriftReport, error) {
	return nil, a.fail()
}

func (a *UnconfiguredArgoCDAdapter) RefreshAppsForRepo(context.Context, string, string) ([]string, error) {
	return nil, a.fail()
}

func (c *ArgoCDClientAdapter) TriggerSync(ctx context.Context, appName string, revision string, prune bool, dryRun bool) (int, error) {
	return observability.RunTraced(ctx, "argocd.trigger_sync", func(ctx context.Context) (int, error) {
		resp, err := c.sendSync(ctx, appName, revision, prune, dryRun)
		if err != nil {
			observability.GetLogger().Error(ctx, "argocd trigger sync failed",
				observability.String("app_name", appName),
				observability.String("revision", revision),
				observability.String("error", err.Error()),
			)
			return 0, err
		}
		if resp != nil && resp.Status.OperationState != nil {
			count := len(resp.Status.OperationState.SyncResult.Resources)
			if count > 0 {
				return count, nil
			}
		}
		return 1, nil
	}, attribute.String("app.name", appName), attribute.String("revision", revision), attribute.Bool("dry_run", dryRun))
}

func (c *ArgoCDClientAdapter) GetApplicationStatus(ctx context.Context, appName string) (contracts.SyncPhase, contracts.HealthStatus, string, error) {
	ctx, span := observability.GetTracer().StartSpan(ctx, "argocd.get_application_status", attribute.String("app.name", appName))
	defer span.End()
	resp, err := c.getApplication(ctx, appName)
	if err != nil {
		observability.RecordError(span, err)
		observability.GetLogger().Error(ctx, "argocd get application status failed", observability.String("app_name", appName), observability.String("error", err.Error()))
		return contracts.SyncPhaseFailed, contracts.HealthStatusUnknown, "", err
	}
	return mapArgoSyncPhase(resp.Status.Sync.Status), mapArgoHealthStatus(resp.Status.Health.Status), resp.Status.Sync.Revision, nil
}

func (c *ArgoCDClientAdapter) sendSync(ctx context.Context, appName, revision string, prune, dryRun bool) (*argocd.ApplicationStatusResponse, error) {
	return instrument.ClientSpanResult(ctx, contracts.SpanArgoTriggerSync, func(ctx context.Context) (*argocd.ApplicationStatusResponse, error) {
		return c.client.TriggerSync(ctx, appName, revision, prune, dryRun)
	})
}

func (c *ArgoCDClientAdapter) getApplication(ctx context.Context, appName string) (*argocd.ApplicationStatusResponse, error) {
	return instrument.ClientSpanResult(ctx, contracts.SpanArgoGetApplication, func(ctx context.Context) (*argocd.ApplicationStatusResponse, error) {
		return c.client.GetApplication(ctx, appName)
	})
}

func (c *ArgoCDClientAdapter) listApplications(ctx context.Context) (*argocd.ApplicationList, error) {
	return instrument.ClientSpanResult(ctx, contracts.SpanArgoListApplications, c.client.ListApplications)
}

func (c *ArgoCDClientAdapter) refreshApplication(ctx context.Context, appName string) error {
	return instrument.ClientSpan(ctx, contracts.SpanArgoRefreshApplication, func(ctx context.Context) error {
		return c.client.RefreshApplication(ctx, appName)
	})
}

func mapArgoSyncPhase(s argocd.SyncPhase) contracts.SyncPhase {
	switch s {
	case argocd.SyncPhaseSynced:
		return contracts.SyncPhaseSynced
	case argocd.SyncPhaseOutOfSync:
		return contracts.SyncPhaseDriftDetected
	default:
		return contracts.SyncPhasePending
	}
}

func mapArgoHealthStatus(h argocd.HealthStatusCode) contracts.HealthStatus {
	switch h {
	case argocd.HealthStatusHealthy:
		return contracts.HealthStatusHealthy
	case argocd.HealthStatusProgressing:
		return contracts.HealthStatusProgressing
	case argocd.HealthStatusDegraded:
		return contracts.HealthStatusDegraded
	case argocd.HealthStatusMissing:
		return contracts.HealthStatusMissing
	default:
		return contracts.HealthStatusUnknown
	}
}

func (c *ArgoCDClientAdapter) DiffManifests(ctx context.Context, appName string, revision string) ([]rules.ResourceManifest, rules.DriftReport, error) {
	ctx, span := observability.GetTracer().StartSpan(ctx, "argocd.diff_manifests", attribute.String("app.name", appName), attribute.String("revision", revision))
	defer span.End()
	app, err := c.getApplication(ctx, appName)
	if err != nil {
		observability.RecordError(span, err)
		return nil, rules.DriftReport{}, err
	}
	manifests, modifiedCount := extractDiffManifests(app)
	return manifests, rules.EvaluateDriftSeverity(modifiedCount, 0), nil
}

func extractDiffManifests(app *argocd.ApplicationStatusResponse) ([]rules.ResourceManifest, int) {
	manifests := make([]rules.ResourceManifest, 0)
	modified := 0
	if app.Status.OperationState == nil {
		return manifests, modified
	}
	for _, res := range app.Status.OperationState.SyncResult.Resources {
		manifests = append(manifests, rules.ResourceManifest{Kind: res.Kind, Name: res.Name, Namespace: res.Namespace, SyncWave: res.SyncWave})
		if res.Status != "Synced" {
			modified++
		}
	}
	return manifests, modified
}

func (c *ArgoCDClientAdapter) GetDetailedDrift(ctx context.Context, appName string, revision string) (*contracts.DetailedDriftReport, error) {
	return observability.RunTraced(ctx, "argocd.get_detailed_drift", func(ctx context.Context) (*contracts.DetailedDriftReport, error) {
		app, err := c.getApplication(ctx, appName)
		if err != nil {
			observability.GetLogger().Error(ctx, "argocd get detailed drift failed", observability.String("app_name", appName), observability.String("error", err.Error()))
			return nil, err
		}
		return buildLiveDriftReport(app, appName, revision), nil
	}, attribute.String("app.name", appName), attribute.String("revision", revision))
}

func buildLiveDriftReport(app *argocd.ApplicationStatusResponse, appName, revision string) *contracts.DetailedDriftReport {
	items := make([]contracts.ClassifiedDriftItem, 0)
	ignoredCount, hasRealDrift := 0, false
	if app.Status.OperationState != nil {
		for _, res := range app.Status.OperationState.SyncResult.Resources {
			if res.Status == "Synced" {
				continue
			}
			isIgnored := rules.IsRuntimeIgnoredField(res.Kind, "spec.replicas")
			if isIgnored {
				ignoredCount++
			} else {
				hasRealDrift = true
			}
			items = append(items, contracts.ClassifiedDriftItem{
				ResourceKind: res.Kind, ResourceName: res.Name, Namespace: res.Namespace,
				Classification: contracts.DriftTypeAModified, LiveValue: "drifted", DesiredValue: "git-pinned",
				FieldPath: "spec.replicas", IsRuntimeIgnored: isIgnored,
			})
		}
	}
	return &contracts.DetailedDriftReport{
		AppName: appName, TargetRevision: revision, HasDrift: hasRealDrift, Items: items,
		TotalDriftCount: len(items), IgnoredCount: ignoredCount, CanAutoSync: !hasRealDrift || len(items) == ignoredCount,
	}
}

func (c *ArgoCDClientAdapter) RefreshAppsForRepo(ctx context.Context, repoURL string, branch string) ([]string, error) {
	return observability.RunTraced(ctx, "argocd.refresh_apps_for_repo", func(ctx context.Context) ([]string, error) {
		list, err := c.listApplications(ctx)
		if err != nil {
			return nil, err
		}
		var refreshed []string
		for _, app := range list.Items {
			sources := app.Spec.Sources
			if app.Spec.Source != nil {
				sources = append(sources, *app.Spec.Source)
			}
			if !slices.ContainsFunc(sources, func(src argocd.ApplicationSource) bool { return SourceTracks(src, repoURL, branch) }) {
				continue
			}
			if err := c.refreshApplication(ctx, app.Metadata.Name); err != nil {
				return refreshed, err
			}
			refreshed = append(refreshed, app.Metadata.Name)
		}
		return refreshed, nil
	}, attribute.String("repository.url", repoURL), attribute.String("branch", branch))
}

func SourceTracks(src argocd.ApplicationSource, repoURL, branch string) bool {
	normalize := func(u string) string {
		return strings.TrimSuffix(strings.TrimSuffix(strings.ToLower(strings.TrimSpace(u)), "/"), ".git")
	}
	if normalize(src.RepoURL) != normalize(repoURL) {
		return false
	}
	revision := strings.TrimPrefix(src.TargetRevision, "refs/heads/")
	return revision == "" || revision == "HEAD" || revision == strings.TrimPrefix(branch, "refs/heads/")
}

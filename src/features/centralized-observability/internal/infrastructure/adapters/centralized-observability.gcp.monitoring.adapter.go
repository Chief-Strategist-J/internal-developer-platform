/*
ALGORITHM & ARCHITECTURE BLUEPRINT: GCP MONITORING ADAPTER (V.3 role 11, I-04, I-13, I-14)

 1. Role:
    - Read-only Cloud Monitoring, Cloud Logging and Compute Engine calls with the official Google API client.
 2. Invariants:
    - One page per request. The token is the session's only; the project is the connection's, never the caller's.
    - Instance metadata is not returned: it may hold secrets. Vendor error text never leaves the adapter.
    - Zero inline comments below this header.
*/
package adapters

import (
	"context"
	"errors"
	"internal-developer-platform/src/infra/clients/resilience"
	"strconv"
	"time"

	"golang.org/x/oauth2"
	compute "google.golang.org/api/compute/v1"
	"google.golang.org/api/googleapi"
	logging "google.golang.org/api/logging/v2"
	dashboards "google.golang.org/api/monitoring/v1"
	monitoring "google.golang.org/api/monitoring/v3"
	"google.golang.org/api/option"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	sharedErrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/kernel"
)

type GCPMonitoringAdapter struct{ opts VendorOptions }

func NewGCPMonitoringAdapter(opts VendorOptions) *GCPMonitoringAdapter {
	return &GCPMonitoringAdapter{opts: opts}
}

type gcpCall struct {
	project string
	auth    option.ClientOption
	query   contracts.CloudQuery
}

var gcpReads = map[string]func(context.Context, gcpCall) (any, string, error){
	contracts.CloudMetrics:    gcpMetrics,
	contracts.CloudLogs:       gcpLogs,
	contracts.CloudAlarms:     gcpAlarms,
	contracts.CloudDashboards: gcpDashboards,
	contracts.CloudInstances:  gcpInstances,
	contracts.CloudNetworks:   gcpNetworks,
}

func (a *GCPMonitoringAdapter) Read(ctx context.Context, cred contracts.CloudCredential, q contracts.CloudQuery) (contracts.CloudResult, error) {
	if resilience.IsIntegrationDisabled(integrationPrefix+"gcp", "") {
		return contracts.CloudResult{}, sharedErrors.NewDownstreamUnavailableError("GCP monitoring is disabled by its kill switch")
	}
	read, ok := gcpReads[q.Kind]
	if !ok {
		return contracts.CloudResult{}, sharedErrors.NewNotFoundError(contracts.MsgCloudKind)
	}
	ctx, cancel := context.WithTimeout(ctx, a.opts.Timeout)
	defer cancel()
	auth := option.WithTokenSource(oauth2.StaticTokenSource(&oauth2.Token{AccessToken: cred.Token}))
	var items any
	var next string
	if err := measured(integrationPrefix+"gcp", q.Kind, func() (err error) {
		if items, next, err = read(ctx, gcpCall{project: cred.ProjectID, auth: auth, query: q}); err != nil {
			return gcpFailure(err)
		}
		return nil
	}); err != nil {
		return contracts.CloudResult{}, err
	}
	return contracts.CloudResult{Provider: contracts.CloudProviderGCP, Kind: q.Kind, Items: items, NextPageToken: next}, nil
}

func gcpFailure(err error) error {
	var appErr *sharedErrors.ApplicationError
	if errors.As(err, &appErr) {
		return appErr
	}
	var response *googleapi.Error
	if errors.As(err, &response) {
		return sourceStatusFailure(contracts.CloudProviderGCP, response.Code)
	}
	return portError(kernel.PortErrorUnavailable, contracts.MsgCloudFailed, nil)
}

func gcpMetrics(ctx context.Context, c gcpCall) (any, string, error) {
	service, err := monitoring.NewService(ctx, c.auth)
	if err != nil {
		return nil, "", err
	}
	if c.query.Filter == "" {
		out, err := service.Projects.MetricDescriptors.List("projects/" + c.project).PageToken(c.query.PageToken).Context(ctx).Do()
		if err != nil {
			return nil, "", err
		}
		return out.MetricDescriptors, out.NextPageToken, nil
	}
	w := c.query.Window
	out, err := service.Projects.TimeSeries.List("projects/" + c.project).Filter(c.query.Filter).
		IntervalStartTime(w.From.Format(time.RFC3339)).IntervalEndTime(w.To.Format(time.RFC3339)).
		AggregationAlignmentPeriod(strconv.Itoa(w.StepSeconds) + "s").AggregationPerSeriesAligner("ALIGN_MEAN").
		PageToken(c.query.PageToken).Context(ctx).Do()
	if err != nil {
		return nil, "", err
	}
	return out.TimeSeries, out.NextPageToken, nil
}

func gcpLogs(ctx context.Context, c gcpCall) (any, string, error) {
	service, err := logging.NewService(ctx, c.auth)
	if err != nil {
		return nil, "", err
	}
	w := c.query.Window
	filter := `timestamp>="` + w.From.Format(time.RFC3339) + `" AND timestamp<="` + w.To.Format(time.RFC3339) + `"`
	if c.query.Filter != "" {
		filter += " AND (" + c.query.Filter + ")"
	}
	out, err := service.Entries.List(&logging.ListLogEntriesRequest{
		ResourceNames: []string{"projects/" + c.project}, Filter: filter, OrderBy: "timestamp desc", PageToken: c.query.PageToken,
	}).Context(ctx).Do()
	if err != nil {
		return nil, "", err
	}
	return out.Entries, out.NextPageToken, nil
}

func gcpAlarms(ctx context.Context, c gcpCall) (any, string, error) {
	service, err := monitoring.NewService(ctx, c.auth)
	if err != nil {
		return nil, "", err
	}
	out, err := service.Projects.AlertPolicies.List("projects/" + c.project).PageToken(c.query.PageToken).Context(ctx).Do()
	if err != nil {
		return nil, "", err
	}
	return out.AlertPolicies, out.NextPageToken, nil
}

func gcpDashboards(ctx context.Context, c gcpCall) (any, string, error) {
	service, err := dashboards.NewService(ctx, c.auth)
	if err != nil {
		return nil, "", err
	}
	out, err := service.Projects.Dashboards.List("projects/" + c.project).PageToken(c.query.PageToken).Context(ctx).Do()
	if err != nil {
		return nil, "", err
	}
	return out.Dashboards, out.NextPageToken, nil
}

func gcpInstances(ctx context.Context, c gcpCall) (any, string, error) {
	service, err := compute.NewService(ctx, c.auth)
	if err != nil {
		return nil, "", err
	}
	out, err := service.Instances.AggregatedList(c.project).PageToken(c.query.PageToken).Context(ctx).Do()
	if err != nil {
		return nil, "", err
	}
	items := []map[string]any{}
	for zone, scoped := range out.Items {
		for _, i := range scoped.Instances {
			items = append(items, map[string]any{"name": i.Name, "zone": zone, "status": i.Status, "machineType": i.MachineType, "createdAt": utcTimestamp(i.CreationTimestamp)})
		}
	}
	return items, out.NextPageToken, nil
}

func utcTimestamp(value string) string {
	at, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return ""
	}
	return at.UTC().Format(time.RFC3339Nano)
}

func gcpNetworks(ctx context.Context, c gcpCall) (any, string, error) {
	service, err := compute.NewService(ctx, c.auth)
	if err != nil {
		return nil, "", err
	}
	out, err := service.Networks.List(c.project).PageToken(c.query.PageToken).Context(ctx).Do()
	if err != nil {
		return nil, "", err
	}
	return out.Items, out.NextPageToken, nil
}

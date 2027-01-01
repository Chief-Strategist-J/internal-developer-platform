/*
ALGORITHM & ARCHITECTURE BLUEPRINT: AWS MONITORING ADAPTER (V.3 role 11, I-04, I-13, I-14)

 1. Role:
    - Read-only CloudWatch (metrics, logs, alarms, dashboards), EC2, ELBv2 and RDS calls with the official SDK.
 2. Invariants:
    - One page per request; the SDK does not retry. Credentials are the session's only, never the host's.
    - Vendor error text never leaves the adapter. Zero inline comments below this header.
*/
package adapters

import (
	"context"
	"errors"
	"internal-developer-platform/src/infra/clients/resilience"
	"strconv"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awshttp "github.com/aws/aws-sdk-go-v2/aws/transport/http"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatch"
	cwtypes "github.com/aws/aws-sdk-go-v2/service/cloudwatch/types"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs"
	"github.com/aws/aws-sdk-go-v2/service/ec2"
	elb "github.com/aws/aws-sdk-go-v2/service/elasticloadbalancingv2"
	"github.com/aws/aws-sdk-go-v2/service/rds"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	sharedErrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/kernel"
)

type AWSMonitoringAdapter struct{ opts VendorOptions }

func NewAWSMonitoringAdapter(opts VendorOptions) *AWSMonitoringAdapter {
	return &AWSMonitoringAdapter{opts: opts}
}

type awsRead func(*AWSMonitoringAdapter, context.Context, aws.Config, contracts.CloudQuery) (any, *string, error)

var awsReads = map[string]awsRead{
	contracts.CloudMetrics:      (*AWSMonitoringAdapter).metrics,
	contracts.CloudLogs:         (*AWSMonitoringAdapter).logs,
	contracts.CloudAlarms:       (*AWSMonitoringAdapter).alarms,
	contracts.CloudDashboards:   (*AWSMonitoringAdapter).dashboards,
	contracts.CloudInstances:    (*AWSMonitoringAdapter).instances,
	contracts.CloudNetworks:     (*AWSMonitoringAdapter).networks,
	contracts.CloudTargetHealth: (*AWSMonitoringAdapter).targetHealth,
	contracts.CloudDatabases:    (*AWSMonitoringAdapter).databases,
}

func (a *AWSMonitoringAdapter) Read(ctx context.Context, cred contracts.CloudCredential, q contracts.CloudQuery) (contracts.CloudResult, error) {
	if resilience.IsIntegrationDisabled(integrationPrefix+"aws", "") {
		return contracts.CloudResult{}, sharedErrors.NewDownstreamUnavailableError("AWS monitoring is disabled by its kill switch")
	}
	read, ok := awsReads[q.Kind]
	if !ok {
		return contracts.CloudResult{}, sharedErrors.NewNotFoundError(contracts.MsgCloudKind)
	}
	if q.Region == "" {
		return contracts.CloudResult{}, sharedErrors.NewValidationError("region is required for AWS").AtQuery("region")
	}
	ctx, cancel := context.WithTimeout(ctx, a.opts.Timeout)
	defer cancel()
	cfg := staticAWSConfig(cred, q.Region, a.opts.Timeout)
	var items any
	var next *string
	if err := measured(integrationPrefix+"aws", q.Kind, func() (err error) {
		if items, next, err = read(a, ctx, cfg, q); err != nil {
			return awsFailure(err)
		}
		return nil
	}); err != nil {
		return contracts.CloudResult{}, err
	}
	return contracts.CloudResult{Provider: contracts.CloudProviderAWS, Kind: q.Kind, Items: items, NextPageToken: aws.ToString(next)}, nil
}

func awsFailure(err error) error {
	var appErr *sharedErrors.ApplicationError
	if errors.As(err, &appErr) {
		return appErr
	}
	var response *awshttp.ResponseError
	if errors.As(err, &response) {
		return sourceStatusFailure(contracts.CloudProviderAWS, response.HTTPStatusCode())
	}
	return portError(kernel.PortErrorUnavailable, contracts.MsgCloudFailed, nil)
}

func optional(value string) *string {
	if value == "" {
		return nil
	}
	return aws.String(value)
}

func awsDimensions(pairs []string) ([]cwtypes.Dimension, error) {
	out := make([]cwtypes.Dimension, 0, len(pairs))
	for _, pair := range pairs {
		name, value, found := strings.Cut(pair, ":")
		if !found {
			return nil, sharedErrors.NewValidationError("dimension must be Name:Value").AtQuery("dimension")
		}
		out = append(out, cwtypes.Dimension{Name: aws.String(name), Value: aws.String(value)})
	}
	return out, nil
}

func (a *AWSMonitoringAdapter) metrics(ctx context.Context, cfg aws.Config, q contracts.CloudQuery) (any, *string, error) {
	client := cloudwatch.NewFromConfig(cfg)
	if q.Metric == "" {
		out, err := client.ListMetrics(ctx, &cloudwatch.ListMetricsInput{Namespace: optional(q.Namespace), NextToken: optional(q.PageToken)})
		if err != nil {
			return nil, nil, err
		}
		return out.Metrics, out.NextToken, nil
	}
	if q.Namespace == "" {
		return nil, nil, sharedErrors.NewValidationError("namespace is required with metric").At("namespace")
	}
	dimensions, err := awsDimensions(q.Dimensions)
	if err != nil {
		return nil, nil, err
	}
	stat := &cwtypes.MetricStat{
		Metric: &cwtypes.Metric{Namespace: aws.String(q.Namespace), MetricName: aws.String(q.Metric), Dimensions: dimensions},
		Period: aws.Int32(int32(q.Window.StepSeconds)), Stat: aws.String("Average"),
	}
	out, err := client.GetMetricData(ctx, &cloudwatch.GetMetricDataInput{
		StartTime: aws.Time(q.Window.From), EndTime: aws.Time(q.Window.To), NextToken: optional(q.PageToken),
		MetricDataQueries: []cwtypes.MetricDataQuery{{Id: aws.String("m" + strconv.Itoa(0)), MetricStat: stat}},
	})
	if err != nil {
		return nil, nil, err
	}
	return out.MetricDataResults, out.NextToken, nil
}

func (a *AWSMonitoringAdapter) logs(ctx context.Context, cfg aws.Config, q contracts.CloudQuery) (any, *string, error) {
	client := cloudwatchlogs.NewFromConfig(cfg)
	if q.LogGroup == "" {
		out, err := client.DescribeLogGroups(ctx, &cloudwatchlogs.DescribeLogGroupsInput{NextToken: optional(q.PageToken)})
		if err != nil {
			return nil, nil, err
		}
		return out.LogGroups, out.NextToken, nil
	}
	out, err := client.FilterLogEvents(ctx, &cloudwatchlogs.FilterLogEventsInput{
		LogGroupName: aws.String(q.LogGroup), FilterPattern: optional(q.Filter), NextToken: optional(q.PageToken),
		StartTime: aws.Int64(q.Window.From.UnixMilli()), EndTime: aws.Int64(q.Window.To.UnixMilli()),
	})
	if err != nil {
		return nil, nil, err
	}
	return out.Events, out.NextToken, nil
}

func (a *AWSMonitoringAdapter) alarms(ctx context.Context, cfg aws.Config, q contracts.CloudQuery) (any, *string, error) {
	out, err := cloudwatch.NewFromConfig(cfg).DescribeAlarms(ctx, &cloudwatch.DescribeAlarmsInput{NextToken: optional(q.PageToken)})
	if err != nil {
		return nil, nil, err
	}
	return out.MetricAlarms, out.NextToken, nil
}

func (a *AWSMonitoringAdapter) dashboards(ctx context.Context, cfg aws.Config, q contracts.CloudQuery) (any, *string, error) {
	out, err := cloudwatch.NewFromConfig(cfg).ListDashboards(ctx, &cloudwatch.ListDashboardsInput{NextToken: optional(q.PageToken)})
	if err != nil {
		return nil, nil, err
	}
	return out.DashboardEntries, out.NextToken, nil
}

func (a *AWSMonitoringAdapter) instances(ctx context.Context, cfg aws.Config, q contracts.CloudQuery) (any, *string, error) {
	out, err := ec2.NewFromConfig(cfg).DescribeInstances(ctx, &ec2.DescribeInstancesInput{NextToken: optional(q.PageToken)})
	if err != nil {
		return nil, nil, err
	}
	return out.Reservations, out.NextToken, nil
}

func (a *AWSMonitoringAdapter) networks(ctx context.Context, cfg aws.Config, q contracts.CloudQuery) (any, *string, error) {
	out, err := ec2.NewFromConfig(cfg).DescribeVpcs(ctx, &ec2.DescribeVpcsInput{NextToken: optional(q.PageToken)})
	if err != nil {
		return nil, nil, err
	}
	return out.Vpcs, out.NextToken, nil
}

func (a *AWSMonitoringAdapter) targetHealth(ctx context.Context, cfg aws.Config, q contracts.CloudQuery) (any, *string, error) {
	client := elb.NewFromConfig(cfg)
	if q.TargetGroup == "" {
		out, err := client.DescribeTargetGroups(ctx, &elb.DescribeTargetGroupsInput{Marker: optional(q.PageToken)})
		if err != nil {
			return nil, nil, err
		}
		return out.TargetGroups, out.NextMarker, nil
	}
	out, err := client.DescribeTargetHealth(ctx, &elb.DescribeTargetHealthInput{TargetGroupArn: aws.String(q.TargetGroup)})
	if err != nil {
		return nil, nil, err
	}
	return out.TargetHealthDescriptions, nil, nil
}

func (a *AWSMonitoringAdapter) databases(ctx context.Context, cfg aws.Config, q contracts.CloudQuery) (any, *string, error) {
	out, err := rds.NewFromConfig(cfg).DescribeDBInstances(ctx, &rds.DescribeDBInstancesInput{Marker: optional(q.PageToken)})
	if err != nil {
		return nil, nil, err
	}
	items := make([]map[string]any, 0, len(out.DBInstances))
	for _, db := range out.DBInstances {
		items = append(items, map[string]any{
			"id": aws.ToString(db.DBInstanceIdentifier), "class": aws.ToString(db.DBInstanceClass), "engine": aws.ToString(db.Engine),
			"engineVersion": aws.ToString(db.EngineVersion), "status": aws.ToString(db.DBInstanceStatus), "availabilityZone": aws.ToString(db.AvailabilityZone),
		})
	}
	return items, out.Marker, nil
}

func staticAWSConfig(cred contracts.CloudCredential, region string, timeout time.Duration) aws.Config {
	return aws.Config{
		Region:           region,
		Credentials:      credentials.NewStaticCredentialsProvider(cred.AccessKey, cred.SecretKey, cred.Token),
		HTTPClient:       awshttp.NewBuildableClient().WithTimeout(timeout),
		RetryMaxAttempts: 1,
	}
}

/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SSP CLOUD REGION SDK ADAPTER

 1. Role:
    - Lists regions with AWS EC2 DescribeRegions and GCP compute regions.list using the caller's credential.
 2. Invariants:
    - Zero inline comments below this header.
*/
package adapters

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awshttp "github.com/aws/aws-sdk-go-v2/aws/transport/http"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/ec2"
	"golang.org/x/oauth2"
	compute "google.golang.org/api/compute/v1"
	"google.golang.org/api/option"

	"internal-developer-platform/src/features/self-service-provisioning/internal/contracts"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/kernel"
)

const (
	spanSDKListRegions  = "self_service.adapter.cloud_regions.list"
	gcpRegionStatusUp   = "UP"
	awsRegionOptedOut   = "not-opted-in"
	regionsIntegrationP = "self-service-regions-"
)

type CloudRegionSDKAdapter struct {
	timeout   time.Duration
	executors map[string]*resilience.ResilienceExecutor
}

func NewCloudRegionSDKAdapter(timeout time.Duration, res resilience.ResilienceConfig) *CloudRegionSDKAdapter {
	a := &CloudRegionSDKAdapter{timeout: timeout, executors: map[string]*resilience.ResilienceExecutor{}}
	for _, provider := range []string{"AWS", "GCP"} {
		own := res
		id := regionsIntegrationP + strings.ToLower(provider)
		own.IntegrationID, own.KillSwitchKey, own.Provider = id, id, id
		a.executors[provider] = resilience.NewResilienceExecutor(own)
	}
	return a
}

func (a *CloudRegionSDKAdapter) ListRegions(ctx context.Context, access contracts.CloudAccess) ([]contracts.CloudRegion, error) {
	return instrument.ClientSpanResult(ctx, spanSDKListRegions, func(ctx context.Context) ([]contracts.CloudRegion, error) {
		fetch := a.awsRegions
		if access.Provider == "GCP" {
			fetch = a.gcpRegions
		}
		ctx, cancel := context.WithTimeout(ctx, a.timeout)
		defer cancel()
		var out []contracts.CloudRegion
		err := a.executors[access.Provider].Execute(ctx, true, func(ctx context.Context) error {
			var callErr error
			out, callErr = fetch(ctx, access)
			if callErr != nil {
				return &kernel.PortError{Kind: kernel.PortErrorUnavailable, Message: access.Provider + " regions could not be listed; check the connected account", Retryable: true, Cause: instrument.FromExternal(callErr)}
			}
			return nil
		})
		slices.SortFunc(out, func(x, y contracts.CloudRegion) int { return strings.Compare(x.RegionCode, y.RegionCode) })
		return out, err
	})
}

func (a *CloudRegionSDKAdapter) awsRegions(ctx context.Context, access contracts.CloudAccess) ([]contracts.CloudRegion, error) {
	client := ec2.NewFromConfig(aws.Config{
		Region:           access.Region,
		Credentials:      credentials.NewStaticCredentialsProvider(access.AccessKeyID, access.SecretAccessKey, access.Token),
		HTTPClient:       awshttp.NewBuildableClient().WithTimeout(a.timeout),
		RetryMaxAttempts: 1,
	})
	res, err := client.DescribeRegions(ctx, &ec2.DescribeRegionsInput{})
	if err != nil {
		return nil, err
	}
	out := make([]contracts.CloudRegion, 0, len(res.Regions))
	for _, r := range res.Regions {
		out = append(out, cloudRegion(access.Provider, aws.ToString(r.RegionName), aws.ToString(r.OptInStatus) != awsRegionOptedOut))
	}
	return out, nil
}

func (a *CloudRegionSDKAdapter) gcpRegions(ctx context.Context, access contracts.CloudAccess) ([]contracts.CloudRegion, error) {
	svc, err := compute.NewService(ctx, option.WithTokenSource(oauth2.StaticTokenSource(&oauth2.Token{AccessToken: access.Token})))
	if err != nil {
		return nil, err
	}
	out := []contracts.CloudRegion{}
	err = svc.Regions.List(access.ProjectID).Pages(ctx, func(page *compute.RegionList) error {
		for _, r := range page.Items {
			out = append(out, cloudRegion(access.Provider, r.Name, r.Status == gcpRegionStatusUp))
		}
		return nil
	})
	return out, err
}

func cloudRegion(provider, code string, enabled bool) contracts.CloudRegion {
	return contracts.CloudRegion{Provider: provider, RegionCode: code, DisplayName: provider + " " + code, Enabled: enabled}
}

/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SSP AWS AND GCP INVENTORY PROJECTION SERVICE (SSP-13)

 1. Role:
    - Merges live provider inventory (when cloud HTTP adapter is configured) with persisted cloud_resources
    and maps rows into provider-specific AWS & GCP inventory views without hardcoded metadata fallbacks.
 2. Invariants:
    - Zero fabricated defaults; missing metadata attributes stay zero/empty.
    - Functions <= 28 lines, <= 5 parameters, zero inline comments below header.
*/
package service

import (
	"context"
	"strconv"
	"strings"

	"internal-developer-platform/src/features/self-service-provisioning/internal/contracts"
	"internal-developer-platform/src/features/self-service-provisioning/internal/domain/rules"
	"internal-developer-platform/src/infra/observability/instrument"
	sharederrors "internal-developer-platform/src/shared/errors"
)

const (
	spanSvcListAwsAccounts      = "self_service.service.list_aws_accounts"
	spanSvcListAwsEc2           = "self_service.service.list_aws_ec2"
	spanSvcGetAwsEc2            = "self_service.service.get_aws_ec2"
	spanSvcListAwsEcsClusters   = "self_service.service.list_aws_ecs_clusters"
	spanSvcListAwsEcsServices   = "self_service.service.list_aws_ecs_services"
	spanSvcListAwsEksClusters   = "self_service.service.list_aws_eks_clusters"
	spanSvcListAwsRds           = "self_service.service.list_aws_rds"
	spanSvcListAwsS3            = "self_service.service.list_aws_s3"
	spanSvcListAwsEcr           = "self_service.service.list_aws_ecr"
	spanSvcListAwsVpcs          = "self_service.service.list_aws_vpcs"
	spanSvcListAwsLoadBalancers = "self_service.service.list_aws_load_balancers"
	spanSvcListGcpProjects      = "self_service.service.list_gcp_projects"
	spanSvcListGcpCompute       = "self_service.service.list_gcp_compute"
	spanSvcGetGcpCompute        = "self_service.service.get_gcp_compute"
	spanSvcListGcpGke           = "self_service.service.list_gcp_gke"
	spanSvcListGcpCloudRun      = "self_service.service.list_gcp_cloud_run"
	spanSvcListGcpCloudSql      = "self_service.service.list_gcp_cloud_sql"
	spanSvcListGcpStorage       = "self_service.service.list_gcp_storage"
	spanSvcListGcpArtifactRepos = "self_service.service.list_gcp_artifact_repos"
	spanSvcListGcpNetworks      = "self_service.service.list_gcp_networks"
	spanSvcListGcpLoadBalancers = "self_service.service.list_gcp_load_balancers"
)

func (s *CloudDiscoveryService) ListRegions(provider string) []contracts.CloudRegion {
	codes := s.cfg.AWSRegions
	if provider == "GCP" {
		codes = s.cfg.GCPRegions
	}
	out := make([]contracts.CloudRegion, 0, len(codes))
	for _, c := range codes {
		out = append(out, contracts.CloudRegion{Provider: provider, RegionCode: c, DisplayName: strings.ToUpper(provider) + " " + c, Enabled: true})
	}
	return out
}

func (s *CloudDiscoveryService) listByProviderType(ctx context.Context, tenantID, provider, resType, region string) ([]contracts.CloudResource, error) {
	items, err := s.repo.ListCloudResources(ctx, tenantID, contracts.CloudResourceFilter{Provider: provider, ResourceType: resType, Region: region})
	if err != nil {
		return nil, mapSSPPortErrNonNil(err)
	}
	if s.provider == nil {
		return items, nil
	}
	live, liveErr := s.provider.FetchProviderInventory(ctx, provider, resType, "", region)
	if liveErr != nil {
		recordRecovered(ctx, "persisted_inventory", liveErr)
	}
	return mergeCloudResources(live, items), nil
}

func mergeCloudResources(live, persisted []contracts.CloudResource) []contracts.CloudResource {
	if len(live) == 0 {
		return persisted
	}
	seen, out := make(map[string]bool, len(live)+len(persisted)), make([]contracts.CloudResource, 0, len(live)+len(persisted))
	for _, r := range live {
		seen[resourceDedupKey(r)] = true
		out = append(out, r)
	}
	for _, r := range persisted {
		if !seen[resourceDedupKey(r)] {
			out = append(out, r)
		}
	}
	return out
}

func resourceDedupKey(r contracts.CloudResource) string {
	if r.ProviderResourceID != "" {
		return r.ProviderResourceID
	}
	return r.ResourceID
}

func metaStr(r contracts.CloudResource, key string) string {
	return strings.TrimSpace(r.Metadata[key])
}

func metaBool(r contracts.CloudResource, key string) bool {
	b, _ := strconv.ParseBool(strings.TrimSpace(r.Metadata[key]))
	return b
}

func metaInt(r contracts.CloudResource, key string) int {
	n, _ := strconv.Atoi(strings.TrimSpace(r.Metadata[key]))
	return n
}

func (s *CloudDiscoveryService) ListAwsAccounts(ctx context.Context, tenantID, connID string) ([]contracts.AwsAccount, error) {
	return instrument.SpanResult(ctx, spanSvcListAwsAccounts, func(ctx context.Context) ([]contracts.AwsAccount, error) {
		return s.listAwsAccounts(ctx, tenantID, connID)
	})
}

func (s *CloudDiscoveryService) listAwsAccounts(ctx context.Context, tenantID, connID string) ([]contracts.AwsAccount, error) {
	items, err := s.listByProviderType(ctx, tenantID, "AWS", "", "")
	if err != nil {
		return nil, err
	}
	seen, out := map[string]bool{}, []contracts.AwsAccount{}
	for _, r := range items {
		if (connID != "" && r.ConnectionID != connID) || seen[r.ConnectionID] {
			continue
		}
		seen[r.ConnectionID] = true
		out = append(out, contracts.AwsAccount{TenantID: tenantID, AccountID: metaStr(r, "accountId"), Alias: metaStr(r, "alias"), ConnectionID: r.ConnectionID, Status: r.Status, DefaultRegion: r.Region})
	}
	return out, nil
}

func (s *CloudDiscoveryService) ListAwsEc2(ctx context.Context, tenantID, connID, region, status string) ([]contracts.AwsEc2Instance, error) {
	return instrument.SpanResult(ctx, spanSvcListAwsEc2, func(ctx context.Context) ([]contracts.AwsEc2Instance, error) {
		return s.listAwsEc2(ctx, tenantID, connID, region, status)
	})
}

func (s *CloudDiscoveryService) listAwsEc2(ctx context.Context, tenantID, connID, region, status string) ([]contracts.AwsEc2Instance, error) {
	items, err := s.listByProviderType(ctx, tenantID, "AWS", "EC2_INSTANCE", region)
	if err != nil {
		return nil, err
	}
	out := make([]contracts.AwsEc2Instance, 0, len(items))
	for _, r := range items {
		if (connID != "" && r.ConnectionID != connID) || (status != "" && r.Status != status) {
			continue
		}
		out = append(out, mapAwsEc2(tenantID, r))
	}
	return out, nil
}

func (s *CloudDiscoveryService) GetAwsEc2(ctx context.Context, tenantID, instanceID string) (contracts.AwsEc2Instance, error) {
	return instrument.SpanResult(ctx, spanSvcGetAwsEc2, func(ctx context.Context) (contracts.AwsEc2Instance, error) {
		return s.getAwsEc2(ctx, tenantID, instanceID)
	})
}

func (s *CloudDiscoveryService) getAwsEc2(ctx context.Context, tenantID, instanceID string) (contracts.AwsEc2Instance, error) {
	if err := ruleSpan(ctx, "self_service.rules.cloud_i_d", func() error { return rules.ValidateCloudID(instanceID, "instanceId") }); err != nil {
		return contracts.AwsEc2Instance{}, err
	}
	items, err := s.ListAwsEc2(ctx, tenantID, "", "", "")
	if err != nil {
		return contracts.AwsEc2Instance{}, err
	}
	for _, it := range items {
		if it.InstanceID == instanceID || it.ResourceID == instanceID {
			return it, nil
		}
	}
	return contracts.AwsEc2Instance{}, sharederrors.NewNotFoundError("AWS EC2 instance not found")
}

func mapAwsEc2(tenantID string, r contracts.CloudResource) contracts.AwsEc2Instance {
	return contracts.AwsEc2Instance{
		TenantID: tenantID, ConnectionID: r.ConnectionID, Region: r.Region, InstanceID: r.ProviderResourceID, Name: r.Name,
		InstanceType: metaStr(r, "instanceType"), State: strings.ToLower(r.Status), AvailabilityZone: metaStr(r, "availabilityZone"),
		VpcID: metaStr(r, "vpcId"), SubnetID: metaStr(r, "subnetId"), ImageID: metaStr(r, "imageId"), LaunchTime: r.DiscoveredAt, ManagedBy: r.ManagedBy,
		Tags: nonNilTags(r.Tags), ResourceID: r.ResourceID,
	}
}

func (s *CloudDiscoveryService) ListAwsEcsClusters(ctx context.Context, tenantID, connID, region string) ([]contracts.AwsEcsCluster, error) {
	return instrument.SpanResult(ctx, spanSvcListAwsEcsClusters, func(ctx context.Context) ([]contracts.AwsEcsCluster, error) {
		return s.listAwsEcsClusters(ctx, tenantID, connID, region)
	})
}

func (s *CloudDiscoveryService) listAwsEcsClusters(ctx context.Context, tenantID, connID, region string) ([]contracts.AwsEcsCluster, error) {
	items, err := s.listByProviderType(ctx, tenantID, "AWS", "ECS_CLUSTER", region)
	if err != nil {
		return nil, err
	}
	out := []contracts.AwsEcsCluster{}
	for _, r := range items {
		if connID == "" || r.ConnectionID == connID {
			out = append(out, contracts.AwsEcsCluster{TenantID: tenantID, ConnectionID: r.ConnectionID, Region: r.Region, ClusterName: r.Name, ClusterARN: r.ProviderResourceID, Status: r.Status, RunningTasksCount: metaInt(r, "runningTasksCount"), ActiveServicesCount: metaInt(r, "activeServicesCount"), Tags: nonNilTags(r.Tags), ResourceID: r.ResourceID})
		}
	}
	return out, nil
}

func (s *CloudDiscoveryService) ListAwsEcsServices(ctx context.Context, tenantID, connID, clusterID, region string) ([]contracts.AwsEcsService, error) {
	return instrument.SpanResult(ctx, spanSvcListAwsEcsServices, func(ctx context.Context) ([]contracts.AwsEcsService, error) {
		return s.listAwsEcsServices(ctx, tenantID, connID, clusterID, region)
	})
}

func (s *CloudDiscoveryService) listAwsEcsServices(ctx context.Context, tenantID, connID, clusterID, region string) ([]contracts.AwsEcsService, error) {
	items, err := s.listByProviderType(ctx, tenantID, "AWS", "ECS_SERVICE", region)
	if err != nil {
		return nil, err
	}
	out := []contracts.AwsEcsService{}
	for _, r := range items {
		if (connID == "" || r.ConnectionID == connID) && (clusterID == "" || metaStr(r, "clusterName") == clusterID) {
			out = append(out, mapAwsEcsService(tenantID, r))
		}
	}
	return out, nil
}

func mapAwsEcsService(tenantID string, r contracts.CloudResource) contracts.AwsEcsService {
	return contracts.AwsEcsService{
		TenantID: tenantID, ConnectionID: r.ConnectionID, Region: r.Region, ServiceName: r.Name,
		ServiceARN: r.ProviderResourceID, ClusterName: metaStr(r, "clusterName"), Status: r.Status,
		DesiredCount: metaInt(r, "desiredCount"), RunningCount: metaInt(r, "runningCount"),
		LaunchType: metaStr(r, "launchType"), TaskDefinition: metaStr(r, "taskDefinition"), ResourceID: r.ResourceID,
	}
}

func (s *CloudDiscoveryService) ListAwsEksClusters(ctx context.Context, tenantID, connID, region string) ([]contracts.AwsEksCluster, error) {
	return instrument.SpanResult(ctx, spanSvcListAwsEksClusters, func(ctx context.Context) ([]contracts.AwsEksCluster, error) {
		return s.listAwsEksClusters(ctx, tenantID, connID, region)
	})
}

func (s *CloudDiscoveryService) listAwsEksClusters(ctx context.Context, tenantID, connID, region string) ([]contracts.AwsEksCluster, error) {
	items, err := s.listByProviderType(ctx, tenantID, "AWS", "EKS_CLUSTER", region)
	if err != nil {
		return nil, err
	}
	out := []contracts.AwsEksCluster{}
	for _, r := range items {
		if connID == "" || r.ConnectionID == connID {
			out = append(out, contracts.AwsEksCluster{TenantID: tenantID, ConnectionID: r.ConnectionID, Region: r.Region, ClusterName: r.Name, ClusterARN: r.ProviderResourceID, Status: r.Status, KubernetesVersion: metaStr(r, "k8sVersion"), EndpointPublicAccess: metaBool(r, "endpointPublicAccess"), NodeGroupCount: metaInt(r, "nodeGroupCount"), Tags: nonNilTags(r.Tags), ResourceID: r.ResourceID})
		}
	}
	return out, nil
}

func (s *CloudDiscoveryService) ListAwsRds(ctx context.Context, tenantID, connID, region string) ([]contracts.AwsRdsInstance, error) {
	return instrument.SpanResult(ctx, spanSvcListAwsRds, func(ctx context.Context) ([]contracts.AwsRdsInstance, error) {
		return s.listAwsRds(ctx, tenantID, connID, region)
	})
}

func (s *CloudDiscoveryService) listAwsRds(ctx context.Context, tenantID, connID, region string) ([]contracts.AwsRdsInstance, error) {
	items, err := s.listByProviderType(ctx, tenantID, "AWS", "RDS_INSTANCE", region)
	if err != nil {
		return nil, err
	}
	out := []contracts.AwsRdsInstance{}
	for _, r := range items {
		if connID == "" || r.ConnectionID == connID {
			out = append(out, mapAwsRds(tenantID, r))
		}
	}
	return out, nil
}

func mapAwsRds(tenantID string, r contracts.CloudResource) contracts.AwsRdsInstance {
	return contracts.AwsRdsInstance{
		TenantID: tenantID, ConnectionID: r.ConnectionID, Region: r.Region, DBInstanceID: r.Name,
		Engine: metaStr(r, "engine"), EngineVersion: metaStr(r, "engineVersion"), Status: r.Status,
		InstanceClass: metaStr(r, "instanceClass"), AllocatedStorageGB: metaInt(r, "allocatedStorageGb"),
		MultiAZ: metaBool(r, "multiAz"), DeletionProtection: metaBool(r, "deletionProtection"),
		StorageEncrypted: metaBool(r, "storageEncrypted"), PubliclyAccessible: metaBool(r, "publiclyAccessible"),
		Endpoint: metaStr(r, "endpoint"), Tags: nonNilTags(r.Tags), ResourceID: r.ResourceID,
	}
}

func (s *CloudDiscoveryService) ListAwsS3(ctx context.Context, tenantID, connID, region string) ([]contracts.AwsS3Bucket, error) {
	return instrument.SpanResult(ctx, spanSvcListAwsS3, func(ctx context.Context) ([]contracts.AwsS3Bucket, error) {
		return s.listAwsS3(ctx, tenantID, connID, region)
	})
}

func (s *CloudDiscoveryService) listAwsS3(ctx context.Context, tenantID, connID, region string) ([]contracts.AwsS3Bucket, error) {
	items, err := s.listByProviderType(ctx, tenantID, "AWS", "S3_BUCKET", region)
	if err != nil {
		return nil, err
	}
	out := []contracts.AwsS3Bucket{}
	for _, r := range items {
		if connID == "" || r.ConnectionID == connID {
			out = append(out, contracts.AwsS3Bucket{TenantID: tenantID, ConnectionID: r.ConnectionID, Region: r.Region, BucketName: r.Name, CreatedAt: r.DiscoveredAt, VersioningEnabled: metaBool(r, "versioningEnabled"), PublicAccessBlocked: metaBool(r, "publicAccessBlocked"), EncryptionEnabled: metaBool(r, "encryptionEnabled"), Tags: nonNilTags(r.Tags), ResourceID: r.ResourceID})
		}
	}
	return out, nil
}

func (s *CloudDiscoveryService) ListAwsEcr(ctx context.Context, tenantID, connID, region string) ([]contracts.AwsEcrRepository, error) {
	return instrument.SpanResult(ctx, spanSvcListAwsEcr, func(ctx context.Context) ([]contracts.AwsEcrRepository, error) {
		return s.listAwsEcr(ctx, tenantID, connID, region)
	})
}

func (s *CloudDiscoveryService) listAwsEcr(ctx context.Context, tenantID, connID, region string) ([]contracts.AwsEcrRepository, error) {
	items, err := s.listByProviderType(ctx, tenantID, "AWS", "ECR_REPOSITORY", region)
	if err != nil {
		return nil, err
	}
	out := []contracts.AwsEcrRepository{}
	for _, r := range items {
		if connID == "" || r.ConnectionID == connID {
			out = append(out, contracts.AwsEcrRepository{TenantID: tenantID, ConnectionID: r.ConnectionID, Region: r.Region, RepositoryName: r.Name, RepositoryURI: r.ProviderResourceID, ImageTagMutability: metaStr(r, "imageTagMutability"), ScanOnPush: metaBool(r, "scanOnPush"), CreatedAt: r.DiscoveredAt, ResourceID: r.ResourceID})
		}
	}
	return out, nil
}

func (s *CloudDiscoveryService) ListAwsVpcs(ctx context.Context, tenantID, connID, region string) ([]contracts.AwsVpc, error) {
	return instrument.SpanResult(ctx, spanSvcListAwsVpcs, func(ctx context.Context) ([]contracts.AwsVpc, error) {
		return s.listAwsVpcs(ctx, tenantID, connID, region)
	})
}

func (s *CloudDiscoveryService) listAwsVpcs(ctx context.Context, tenantID, connID, region string) ([]contracts.AwsVpc, error) {
	items, err := s.listByProviderType(ctx, tenantID, "AWS", "VPC", region)
	if err != nil {
		return nil, err
	}
	out := []contracts.AwsVpc{}
	for _, r := range items {
		if connID == "" || r.ConnectionID == connID {
			out = append(out, contracts.AwsVpc{TenantID: tenantID, ConnectionID: r.ConnectionID, Region: r.Region, VpcID: r.ProviderResourceID, Name: r.Name, CidrBlock: metaStr(r, "cidr"), IsDefault: metaBool(r, "isDefault"), State: r.Status, SubnetCount: metaInt(r, "subnetCount"), Tags: nonNilTags(r.Tags), ResourceID: r.ResourceID})
		}
	}
	return out, nil
}

func (s *CloudDiscoveryService) ListAwsLoadBalancers(ctx context.Context, tenantID, connID, region string) ([]contracts.AwsLoadBalancer, error) {
	return instrument.SpanResult(ctx, spanSvcListAwsLoadBalancers, func(ctx context.Context) ([]contracts.AwsLoadBalancer, error) {
		return s.listAwsLoadBalancers(ctx, tenantID, connID, region)
	})
}

func (s *CloudDiscoveryService) listAwsLoadBalancers(ctx context.Context, tenantID, connID, region string) ([]contracts.AwsLoadBalancer, error) {
	items, err := s.listByProviderType(ctx, tenantID, "AWS", "LOAD_BALANCER", region)
	if err != nil {
		return nil, err
	}
	out := []contracts.AwsLoadBalancer{}
	for _, r := range items {
		if connID == "" || r.ConnectionID == connID {
			out = append(out, contracts.AwsLoadBalancer{TenantID: tenantID, ConnectionID: r.ConnectionID, Region: r.Region, LoadBalancerARN: r.ProviderResourceID, Name: r.Name, Type: metaStr(r, "lbType"), Scheme: metaStr(r, "scheme"), State: r.Status, DnsName: metaStr(r, "dnsName"), VpcID: metaStr(r, "vpcId"), Tags: nonNilTags(r.Tags), ResourceID: r.ResourceID})
		}
	}
	return out, nil
}

func (s *CloudDiscoveryService) ListGcpProjects(ctx context.Context, tenantID, connID string) ([]contracts.GcpProject, error) {
	return instrument.SpanResult(ctx, spanSvcListGcpProjects, func(ctx context.Context) ([]contracts.GcpProject, error) {
		return s.listGcpProjects(ctx, tenantID, connID)
	})
}

func (s *CloudDiscoveryService) listGcpProjects(ctx context.Context, tenantID, connID string) ([]contracts.GcpProject, error) {
	items, err := s.listByProviderType(ctx, tenantID, "GCP", "", "")
	if err != nil {
		return nil, err
	}
	seen, out := map[string]bool{}, []contracts.GcpProject{}
	for _, r := range items {
		pid := r.ProjectID
		if pid == "" {
			pid = r.ConnectionID
		}
		if (connID != "" && r.ConnectionID != connID) || seen[pid] {
			continue
		}
		seen[pid] = true
		out = append(out, contracts.GcpProject{TenantID: tenantID, ProjectID: pid, ProjectNumber: metaStr(r, "projectNumber"), DisplayName: metaStr(r, "displayName"), ConnectionID: r.ConnectionID, State: r.Status})
	}
	return out, nil
}

func (s *CloudDiscoveryService) ListGcpCompute(ctx context.Context, tenantID, connID, region, status string) ([]contracts.GcpComputeInstance, error) {
	return instrument.SpanResult(ctx, spanSvcListGcpCompute, func(ctx context.Context) ([]contracts.GcpComputeInstance, error) {
		return s.listGcpCompute(ctx, tenantID, connID, region, status)
	})
}

func (s *CloudDiscoveryService) listGcpCompute(ctx context.Context, tenantID, connID, region, status string) ([]contracts.GcpComputeInstance, error) {
	items, err := s.listByProviderType(ctx, tenantID, "GCP", "COMPUTE_INSTANCE", region)
	if err != nil {
		return nil, err
	}
	out := []contracts.GcpComputeInstance{}
	for _, r := range items {
		if (connID != "" && r.ConnectionID != connID) || (status != "" && r.Status != status) {
			continue
		}
		out = append(out, contracts.GcpComputeInstance{TenantID: tenantID, ConnectionID: r.ConnectionID, InstanceID: r.ProviderResourceID, Name: r.Name, Zone: metaStr(r, "zone"), Region: r.Region, MachineType: metaStr(r, "machineType"), Status: r.Status, Network: metaStr(r, "network"), CreatedAt: r.DiscoveredAt, ManagedBy: r.ManagedBy, Labels: nonNilTags(r.Tags), ResourceID: r.ResourceID})
	}
	return out, nil
}

func (s *CloudDiscoveryService) GetGcpCompute(ctx context.Context, tenantID, instanceID string) (contracts.GcpComputeInstance, error) {
	return instrument.SpanResult(ctx, spanSvcGetGcpCompute, func(ctx context.Context) (contracts.GcpComputeInstance, error) {
		return s.getGcpCompute(ctx, tenantID, instanceID)
	})
}

func (s *CloudDiscoveryService) getGcpCompute(ctx context.Context, tenantID, instanceID string) (contracts.GcpComputeInstance, error) {
	if err := ruleSpan(ctx, "self_service.rules.cloud_i_d", func() error { return rules.ValidateCloudID(instanceID, "instanceId") }); err != nil {
		return contracts.GcpComputeInstance{}, err
	}
	items, err := s.ListGcpCompute(ctx, tenantID, "", "", "")
	if err != nil {
		return contracts.GcpComputeInstance{}, err
	}
	for _, it := range items {
		if it.InstanceID == instanceID || it.ResourceID == instanceID {
			return it, nil
		}
	}
	return contracts.GcpComputeInstance{}, sharederrors.NewNotFoundError("GCP Compute instance not found")
}

func (s *CloudDiscoveryService) ListGcpGke(ctx context.Context, tenantID, connID, region string) ([]contracts.GcpGkeCluster, error) {
	return instrument.SpanResult(ctx, spanSvcListGcpGke, func(ctx context.Context) ([]contracts.GcpGkeCluster, error) {
		return s.listGcpGke(ctx, tenantID, connID, region)
	})
}

func (s *CloudDiscoveryService) listGcpGke(ctx context.Context, tenantID, connID, region string) ([]contracts.GcpGkeCluster, error) {
	items, err := s.listByProviderType(ctx, tenantID, "GCP", "GKE_CLUSTER", region)
	if err != nil {
		return nil, err
	}
	out := []contracts.GcpGkeCluster{}
	for _, r := range items {
		if connID == "" || r.ConnectionID == connID {
			out = append(out, contracts.GcpGkeCluster{TenantID: tenantID, ConnectionID: r.ConnectionID, Name: r.Name, Location: metaStr(r, "location"), Region: r.Region, Status: r.Status, Mode: metaStr(r, "mode"), MasterVersion: metaStr(r, "masterVersion"), NodeCount: metaInt(r, "nodeCount"), Network: metaStr(r, "network"), PrivateCluster: metaBool(r, "privateCluster"), Labels: nonNilTags(r.Tags), ResourceID: r.ResourceID})
		}
	}
	return out, nil
}

func (s *CloudDiscoveryService) ListGcpCloudRun(ctx context.Context, tenantID, connID, region string) ([]contracts.GcpCloudRunService, error) {
	return instrument.SpanResult(ctx, spanSvcListGcpCloudRun, func(ctx context.Context) ([]contracts.GcpCloudRunService, error) {
		return s.listGcpCloudRun(ctx, tenantID, connID, region)
	})
}

func (s *CloudDiscoveryService) listGcpCloudRun(ctx context.Context, tenantID, connID, region string) ([]contracts.GcpCloudRunService, error) {
	items, err := s.listByProviderType(ctx, tenantID, "GCP", "CLOUD_RUN_SERVICE", region)
	if err != nil {
		return nil, err
	}
	out := []contracts.GcpCloudRunService{}
	for _, r := range items {
		if connID == "" || r.ConnectionID == connID {
			out = append(out, contracts.GcpCloudRunService{TenantID: tenantID, ConnectionID: r.ConnectionID, Name: r.Name, Region: r.Region, URI: metaStr(r, "uri"), LatestReadyRevision: metaStr(r, "latestReadyRevision"), Ready: metaBool(r, "ready"), Ingress: metaStr(r, "ingress"), Labels: nonNilTags(r.Tags), ResourceID: r.ResourceID})
		}
	}
	return out, nil
}

func (s *CloudDiscoveryService) ListGcpCloudSql(ctx context.Context, tenantID, connID, region string) ([]contracts.GcpCloudSqlInstance, error) {
	return instrument.SpanResult(ctx, spanSvcListGcpCloudSql, func(ctx context.Context) ([]contracts.GcpCloudSqlInstance, error) {
		return s.listGcpCloudSql(ctx, tenantID, connID, region)
	})
}

func (s *CloudDiscoveryService) listGcpCloudSql(ctx context.Context, tenantID, connID, region string) ([]contracts.GcpCloudSqlInstance, error) {
	items, err := s.listByProviderType(ctx, tenantID, "GCP", "CLOUD_SQL_INSTANCE", region)
	if err != nil {
		return nil, err
	}
	out := []contracts.GcpCloudSqlInstance{}
	for _, r := range items {
		if connID == "" || r.ConnectionID == connID {
			out = append(out, mapGcpCloudSql(tenantID, r))
		}
	}
	return out, nil
}

func mapGcpCloudSql(tenantID string, r contracts.CloudResource) contracts.GcpCloudSqlInstance {
	return contracts.GcpCloudSqlInstance{
		TenantID: tenantID, ConnectionID: r.ConnectionID, Name: r.Name, Region: r.Region,
		DatabaseEngine: metaStr(r, "databaseEngine"), DatabaseVersion: metaStr(r, "databaseVersion"),
		Tier: metaStr(r, "tier"), State: r.Status, AvailabilityType: metaStr(r, "availabilityType"),
		StorageGB: metaInt(r, "storageGb"), DeletionProtection: metaBool(r, "deletionProtection"),
		PublicIPEnabled: metaBool(r, "publicIpEnabled"), Labels: nonNilTags(r.Tags), ResourceID: r.ResourceID,
	}
}

func (s *CloudDiscoveryService) ListGcpStorage(ctx context.Context, tenantID, connID, region string) ([]contracts.GcpStorageBucket, error) {
	return instrument.SpanResult(ctx, spanSvcListGcpStorage, func(ctx context.Context) ([]contracts.GcpStorageBucket, error) {
		return s.listGcpStorage(ctx, tenantID, connID, region)
	})
}

func (s *CloudDiscoveryService) listGcpStorage(ctx context.Context, tenantID, connID, region string) ([]contracts.GcpStorageBucket, error) {
	items, err := s.listByProviderType(ctx, tenantID, "GCP", "STORAGE_BUCKET", region)
	if err != nil {
		return nil, err
	}
	out := []contracts.GcpStorageBucket{}
	for _, r := range items {
		if connID == "" || r.ConnectionID == connID {
			out = append(out, contracts.GcpStorageBucket{TenantID: tenantID, ConnectionID: r.ConnectionID, Name: r.Name, Location: r.Region, StorageClass: metaStr(r, "storageClass"), UniformBucketLevelAccess: metaBool(r, "uniformBucketLevelAccess"), PublicAccessPrevented: metaBool(r, "publicAccessPrevented"), CreatedAt: r.DiscoveredAt, Labels: nonNilTags(r.Tags), ResourceID: r.ResourceID})
		}
	}
	return out, nil
}

func (s *CloudDiscoveryService) ListGcpArtifactRepos(ctx context.Context, tenantID, connID, region string) ([]contracts.GcpArtifactRegistryRepository, error) {
	return instrument.SpanResult(ctx, spanSvcListGcpArtifactRepos, func(ctx context.Context) ([]contracts.GcpArtifactRegistryRepository, error) {
		return s.listGcpArtifactRepos(ctx, tenantID, connID, region)
	})
}

func (s *CloudDiscoveryService) listGcpArtifactRepos(ctx context.Context, tenantID, connID, region string) ([]contracts.GcpArtifactRegistryRepository, error) {
	items, err := s.listByProviderType(ctx, tenantID, "GCP", "ARTIFACT_REGISTRY_REPOSITORY", region)
	if err != nil {
		return nil, err
	}
	out := []contracts.GcpArtifactRegistryRepository{}
	for _, r := range items {
		if connID == "" || r.ConnectionID == connID {
			out = append(out, contracts.GcpArtifactRegistryRepository{TenantID: tenantID, ConnectionID: r.ConnectionID, Name: r.Name, Location: r.Region, Format: metaStr(r, "format"), CreatedAt: r.DiscoveredAt, Labels: nonNilTags(r.Tags), ResourceID: r.ResourceID})
		}
	}
	return out, nil
}

func (s *CloudDiscoveryService) ListGcpNetworks(ctx context.Context, tenantID, connID, region string) ([]contracts.GcpNetwork, error) {
	return instrument.SpanResult(ctx, spanSvcListGcpNetworks, func(ctx context.Context) ([]contracts.GcpNetwork, error) {
		return s.listGcpNetworks(ctx, tenantID, connID, region)
	})
}

func (s *CloudDiscoveryService) listGcpNetworks(ctx context.Context, tenantID, connID, region string) ([]contracts.GcpNetwork, error) {
	items, err := s.listByProviderType(ctx, tenantID, "GCP", "NETWORK", region)
	if err != nil {
		return nil, err
	}
	out := []contracts.GcpNetwork{}
	for _, r := range items {
		if connID == "" || r.ConnectionID == connID {
			out = append(out, contracts.GcpNetwork{TenantID: tenantID, ConnectionID: r.ConnectionID, Name: r.Name, RoutingMode: metaStr(r, "routingMode"), ResourceID: r.ResourceID})
		}
	}
	return out, nil
}

func (s *CloudDiscoveryService) ListGcpLoadBalancers(ctx context.Context, tenantID, connID, region string) ([]contracts.GcpLoadBalancer, error) {
	return instrument.SpanResult(ctx, spanSvcListGcpLoadBalancers, func(ctx context.Context) ([]contracts.GcpLoadBalancer, error) {
		return s.listGcpLoadBalancers(ctx, tenantID, connID, region)
	})
}

func (s *CloudDiscoveryService) listGcpLoadBalancers(ctx context.Context, tenantID, connID, region string) ([]contracts.GcpLoadBalancer, error) {
	items, err := s.listByProviderType(ctx, tenantID, "GCP", "LOAD_BALANCER", region)
	if err != nil {
		return nil, err
	}
	out := []contracts.GcpLoadBalancer{}
	for _, r := range items {
		if connID == "" || r.ConnectionID == connID {
			out = append(out, contracts.GcpLoadBalancer{TenantID: tenantID, ConnectionID: r.ConnectionID, Name: r.Name, Scheme: metaStr(r, "scheme"), Type: metaStr(r, "lbType"), Protocol: metaStr(r, "protocol"), Region: r.Region, ResourceID: r.ResourceID})
		}
	}
	return out, nil
}

func nonNilTags(in []contracts.CloudTag) []contracts.CloudTag {
	if in == nil {
		return []contracts.CloudTag{}
	}
	return in
}

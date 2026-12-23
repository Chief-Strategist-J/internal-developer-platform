/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SSP AWS AND GCP INVENTORY CONTRACTS (SSP-11)

 1. Role:
    - Strongly typed structs matching aws-inventory.json, gcp-inventory.json, and CloudRegion schemas.
 2. Invariants:
    - Exact JSON tag fidelity with additionalProperties: false contracts; zero inline comments below header.
*/
package contracts

type CloudRegion struct {
	Provider    string `json:"provider"`
	RegionCode  string `json:"regionCode"`
	DisplayName string `json:"displayName"`
	Enabled     bool   `json:"enabled"`
}

type AwsAccount struct {
	TenantID      string `json:"tenantId"`
	AccountID     string `json:"accountId"`
	ConnectionID  string `json:"connectionId"`
	Alias         string `json:"alias,omitempty"`
	Status        string `json:"status"`
	DefaultRegion string `json:"defaultRegion"`
}

type AwsEc2Instance struct {
	TenantID         string     `json:"tenantId"`
	ConnectionID     string     `json:"connectionId"`
	Region           string     `json:"region"`
	InstanceID       string     `json:"instanceId"`
	Name             string     `json:"name,omitempty"`
	InstanceType     string     `json:"instanceType"`
	State            string     `json:"state"`
	AvailabilityZone string     `json:"availabilityZone"`
	VpcID            string     `json:"vpcId,omitempty"`
	SubnetID         string     `json:"subnetId,omitempty"`
	PrivateIPAddress string     `json:"privateIpAddress,omitempty"`
	PublicIPAddress  string     `json:"publicIpAddress,omitempty"`
	ImageID          string     `json:"imageId"`
	LaunchTime       string     `json:"launchTime"`
	ManagedBy        string     `json:"managedBy"`
	Tags             []CloudTag `json:"tags"`
	ResourceID       string     `json:"resourceId,omitempty"`
}

type AwsEcsCluster struct {
	TenantID            string     `json:"tenantId"`
	ConnectionID        string     `json:"connectionId"`
	Region              string     `json:"region"`
	ClusterName         string     `json:"clusterName"`
	ClusterARN          string     `json:"clusterArn"`
	Status              string     `json:"status"`
	RunningTasksCount   int        `json:"runningTasksCount"`
	ActiveServicesCount int        `json:"activeServicesCount"`
	Tags                []CloudTag `json:"tags"`
	ResourceID          string     `json:"resourceId,omitempty"`
}

type AwsEcsService struct {
	TenantID       string `json:"tenantId"`
	ConnectionID   string `json:"connectionId"`
	Region         string `json:"region"`
	ServiceName    string `json:"serviceName"`
	ServiceARN     string `json:"serviceArn"`
	ClusterName    string `json:"clusterName"`
	Status         string `json:"status"`
	DesiredCount   int    `json:"desiredCount"`
	RunningCount   int    `json:"runningCount"`
	LaunchType     string `json:"launchType"`
	TaskDefinition string `json:"taskDefinition"`
	ResourceID     string `json:"resourceId,omitempty"`
}

type AwsEksCluster struct {
	TenantID             string     `json:"tenantId"`
	ConnectionID         string     `json:"connectionId"`
	Region               string     `json:"region"`
	ClusterName          string     `json:"clusterName"`
	ClusterARN           string     `json:"clusterArn"`
	Status               string     `json:"status"`
	KubernetesVersion    string     `json:"kubernetesVersion"`
	EndpointPublicAccess bool       `json:"endpointPublicAccess"`
	NodeGroupCount       int        `json:"nodeGroupCount"`
	Tags                 []CloudTag `json:"tags"`
	ResourceID           string     `json:"resourceId,omitempty"`
}

type AwsRdsInstance struct {
	TenantID           string     `json:"tenantId"`
	ConnectionID       string     `json:"connectionId"`
	Region             string     `json:"region"`
	DBInstanceID       string     `json:"dbInstanceId"`
	Engine             string     `json:"engine"`
	EngineVersion      string     `json:"engineVersion"`
	Status             string     `json:"status"`
	InstanceClass      string     `json:"instanceClass"`
	AllocatedStorageGB int        `json:"allocatedStorageGb"`
	MultiAZ            bool       `json:"multiAz"`
	DeletionProtection bool       `json:"deletionProtection"`
	StorageEncrypted   bool       `json:"storageEncrypted"`
	PubliclyAccessible bool       `json:"publiclyAccessible"`
	Endpoint           string     `json:"endpoint,omitempty"`
	Tags               []CloudTag `json:"tags"`
	ResourceID         string     `json:"resourceId,omitempty"`
}

type AwsS3Bucket struct {
	TenantID            string     `json:"tenantId"`
	ConnectionID        string     `json:"connectionId"`
	Region              string     `json:"region"`
	BucketName          string     `json:"bucketName"`
	CreatedAt           string     `json:"createdAt"`
	VersioningEnabled   bool       `json:"versioningEnabled"`
	PublicAccessBlocked bool       `json:"publicAccessBlocked"`
	EncryptionEnabled   bool       `json:"encryptionEnabled"`
	Tags                []CloudTag `json:"tags"`
	ResourceID          string     `json:"resourceId,omitempty"`
}

type AwsEcrRepository struct {
	TenantID           string `json:"tenantId"`
	ConnectionID       string `json:"connectionId"`
	Region             string `json:"region"`
	RepositoryName     string `json:"repositoryName"`
	RepositoryURI      string `json:"repositoryUri"`
	ImageTagMutability string `json:"imageTagMutability"`
	ScanOnPush         bool   `json:"scanOnPush"`
	CreatedAt          string `json:"createdAt"`
	ResourceID         string `json:"resourceId,omitempty"`
}

type AwsVpc struct {
	TenantID     string     `json:"tenantId"`
	ConnectionID string     `json:"connectionId"`
	Region       string     `json:"region"`
	VpcID        string     `json:"vpcId"`
	Name         string     `json:"name,omitempty"`
	CidrBlock    string     `json:"cidrBlock"`
	IsDefault    bool       `json:"isDefault"`
	State        string     `json:"state"`
	SubnetCount  int        `json:"subnetCount"`
	Tags         []CloudTag `json:"tags"`
	ResourceID   string     `json:"resourceId,omitempty"`
}

type AwsLoadBalancer struct {
	TenantID        string     `json:"tenantId"`
	ConnectionID    string     `json:"connectionId"`
	Region          string     `json:"region"`
	LoadBalancerARN string     `json:"loadBalancerArn"`
	Name            string     `json:"name"`
	Type            string     `json:"type"`
	Scheme          string     `json:"scheme"`
	State           string     `json:"state"`
	DnsName         string     `json:"dnsName"`
	VpcID           string     `json:"vpcId"`
	Tags            []CloudTag `json:"tags"`
	ResourceID      string     `json:"resourceId,omitempty"`
}

type GcpProject struct {
	TenantID      string `json:"tenantId"`
	ProjectID     string `json:"projectId"`
	ProjectNumber string `json:"projectNumber"`
	DisplayName   string `json:"displayName"`
	ConnectionID  string `json:"connectionId"`
	State         string `json:"state"`
}

type GcpComputeInstance struct {
	TenantID     string     `json:"tenantId"`
	ConnectionID string     `json:"connectionId"`
	InstanceID   string     `json:"instanceId"`
	Name         string     `json:"name"`
	Zone         string     `json:"zone"`
	Region       string     `json:"region"`
	MachineType  string     `json:"machineType"`
	Status       string     `json:"status"`
	Network      string     `json:"network"`
	InternalIP   string     `json:"internalIp,omitempty"`
	ExternalIP   string     `json:"externalIp,omitempty"`
	CreatedAt    string     `json:"createdAt"`
	ManagedBy    string     `json:"managedBy"`
	Labels       []CloudTag `json:"labels"`
	ResourceID   string     `json:"resourceId,omitempty"`
}

type GcpGkeCluster struct {
	TenantID       string     `json:"tenantId"`
	ConnectionID   string     `json:"connectionId"`
	Name           string     `json:"name"`
	Location       string     `json:"location"`
	Region         string     `json:"region"`
	Status         string     `json:"status"`
	Mode           string     `json:"mode"`
	MasterVersion  string     `json:"masterVersion"`
	NodeCount      int        `json:"nodeCount"`
	Network        string     `json:"network"`
	PrivateCluster bool       `json:"privateCluster"`
	Labels         []CloudTag `json:"labels"`
	ResourceID     string     `json:"resourceId,omitempty"`
}

type GcpCloudRunService struct {
	TenantID            string     `json:"tenantId"`
	ConnectionID        string     `json:"connectionId"`
	Name                string     `json:"name"`
	Region              string     `json:"region"`
	URI                 string     `json:"uri"`
	LatestReadyRevision string     `json:"latestReadyRevision,omitempty"`
	Ready               bool       `json:"ready"`
	Ingress             string     `json:"ingress"`
	Labels              []CloudTag `json:"labels"`
	ResourceID          string     `json:"resourceId,omitempty"`
}

type GcpCloudSqlInstance struct {
	TenantID           string     `json:"tenantId"`
	ConnectionID       string     `json:"connectionId"`
	Name               string     `json:"name"`
	Region             string     `json:"region"`
	DatabaseEngine     string     `json:"databaseEngine"`
	DatabaseVersion    string     `json:"databaseVersion"`
	Tier               string     `json:"tier"`
	State              string     `json:"state"`
	AvailabilityType   string     `json:"availabilityType"`
	StorageGB          int        `json:"storageGb"`
	DeletionProtection bool       `json:"deletionProtection"`
	PublicIPEnabled    bool       `json:"publicIpEnabled"`
	Labels             []CloudTag `json:"labels"`
	ResourceID         string     `json:"resourceId,omitempty"`
}

type GcpStorageBucket struct {
	TenantID                 string     `json:"tenantId"`
	ConnectionID             string     `json:"connectionId"`
	Name                     string     `json:"name"`
	Location                 string     `json:"location"`
	StorageClass             string     `json:"storageClass"`
	VersioningEnabled        bool       `json:"versioningEnabled"`
	UniformBucketLevelAccess bool       `json:"uniformBucketLevelAccess"`
	PublicAccessPrevented    bool       `json:"publicAccessPrevented"`
	CreatedAt                string     `json:"createdAt"`
	Labels                   []CloudTag `json:"labels"`
	ResourceID               string     `json:"resourceId,omitempty"`
}

type GcpArtifactRegistryRepository struct {
	TenantID     string     `json:"tenantId"`
	ConnectionID string     `json:"connectionId"`
	Name         string     `json:"name"`
	Location     string     `json:"location"`
	Format       string     `json:"format"`
	CreatedAt    string     `json:"createdAt"`
	Labels       []CloudTag `json:"labels"`
	ResourceID   string     `json:"resourceId,omitempty"`
}

type GcpNetwork struct {
	TenantID              string `json:"tenantId"`
	ConnectionID          string `json:"connectionId"`
	Name                  string `json:"name"`
	AutoCreateSubnetworks bool   `json:"autoCreateSubnetworks"`
	RoutingMode           string `json:"routingMode"`
	SubnetCount           int    `json:"subnetCount"`
	ResourceID            string `json:"resourceId,omitempty"`
}

type GcpLoadBalancer struct {
	TenantID     string `json:"tenantId"`
	ConnectionID string `json:"connectionId"`
	Name         string `json:"name"`
	Scheme       string `json:"scheme"`
	Type         string `json:"type"`
	IPAddress    string `json:"ipAddress,omitempty"`
	Protocol     string `json:"protocol"`
	Region       string `json:"region,omitempty"`
	ResourceID   string `json:"resourceId,omitempty"`
}

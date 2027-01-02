/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CLOUD MONITORING TYPES (V.3 role 04)

 1. Role:
    - A short-lived cloud session from a tenant's approved cloud connection, one read query and its answer.
 2. Invariants:
    - The session is never serialised, logged or stored. Zero inline comments below this header.
*/
package contracts

const (
	RouteMonitoringCloud = RouteMonitoring + "/cloud/{connectionId}/{kind}"

	CloudProviderAWS = "AWS"
	CloudProviderGCP = "GCP"

	CloudMetrics      = "metrics"
	CloudLogs         = "logs"
	CloudAlarms       = "alarms"
	CloudInstances    = "instances"
	CloudTargetHealth = "target-health"
	CloudDatabases    = "databases"
	CloudNetworks     = "networks"
	CloudDashboards   = "dashboards"

	RuleCloudProvider = "CLOUD_PROVIDER_UNSUPPORTED"

	MsgCloudProvider = "this cloud connection's provider has no monitoring adapter"
	MsgCloudKind     = "this provider does not offer this kind of data"
	MsgCloudMissing  = "cloud connections are not available"
	MsgCloudFailed   = "the cloud provider could not be read"
)

type CloudCredential struct {
	Provider  string
	ProjectID string
	Token     string
	AccessKey string
	SecretKey string
}

func (c CloudCredential) String() string {
	return "CloudCredential(" + c.Provider + " " + c.ProjectID + " redacted)"
}

func (c CloudCredential) GoString() string { return c.String() }

type CloudQuery struct {
	Kind        string
	Region      string
	Namespace   string
	Metric      string
	Dimensions  []string
	Filter      string
	LogGroup    string
	TargetGroup string
	PageToken   string
	Window      MetricWindow
}

type CloudResult struct {
	Provider      string `json:"provider"`
	Kind          string `json:"kind"`
	Items         any    `json:"items"`
	NextPageToken string `json:"nextPageToken,omitempty"`
}

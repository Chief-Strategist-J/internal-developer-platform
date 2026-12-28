package servicecatalog

const (
	PathDNSSettings   = "/api/v1/dns-settings"
	RolePlatformAdmin = "PlatformAdmin"
)

type DNSSettings struct {
	RequestsPerSecond     int    `json:"requestsPerSecond"`
	Route53SigningRegion  string `json:"route53SigningRegion"`
	ReconcileAfterSeconds int    `json:"reconcileAfterSeconds"`
	ReconcileBatchSize    int    `json:"reconcileBatchSize"`
	Version               int64  `json:"version,omitempty"`
}

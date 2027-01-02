/*
ALGORITHM & ARCHITECTURE BLUEPRINT: TENANT SETTINGS TYPES

  - Telemetry server addresses and health-check timings a tenant typed; nothing has a default, version 0 means unset.
*/
package contracts

const (
	RouteTelemetryAddresses = "/api/v1/observability/telemetry-addresses"
	RouteCheckDefaults      = "/api/v1/observability/check-defaults"

	MsgTelemetryAddress   = "address must be an https URL that resolves to a public address, or an address inside a range listed in CENTRALIZED_OBSERVABILITY_ALLOWED_PRIVATE_CIDRS"
	MsgTelemetryAdminOnly = "only a tenant admin can change telemetry addresses"
	MsgCheckDefaults      = "every value is required and positive, the timeout not above the period and the port at most 65535"
)

type TelemetryAddresses struct {
	LokiURL       *string `json:"lokiUrl"`
	TempoURL      *string `json:"tempoUrl"`
	PrometheusURL *string `json:"prometheusUrl"`
	Version       int64   `json:"version"`
}

type TelemetryAddressesInput struct {
	LokiURL       *string `json:"lokiUrl"`
	TempoURL      *string `json:"tempoUrl"`
	PrometheusURL *string `json:"prometheusUrl"`
}

type CheckDefaultsInput struct {
	PeriodSeconds    int `json:"periodSeconds"`
	TimeoutSeconds   int `json:"timeoutSeconds"`
	FailureThreshold int `json:"failureThreshold"`
	SuccessThreshold int `json:"successThreshold"`
	TCPPort          int `json:"tcpPort"`
}

type CheckDefaults struct {
	TenantID string `json:"-"`
	CheckDefaultsInput
	Version int64 `json:"version"`
}

// AuditEntry is the audit record written to the outbox in the transaction of the change it names.
type AuditEntry struct {
	ActorID, Verb, TargetType, TargetID string
}

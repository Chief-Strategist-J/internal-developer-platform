/*
ALGORITHM & ARCHITECTURE BLUEPRINT: Mesh TELEMETRY PORT

  - Request rates between workloads and services; Collected false means no data, not zero.
*/
package ports

import "context"

type FlowFilter struct {
	DestinationNamespace string
	DestinationService   string
	SourceNamespace      string
	SourceWorkloads      []string
	WindowSeconds        int
}

type Flow struct {
	SourceNamespace      string
	SourceWorkload       string
	DestinationNamespace string
	DestinationService   string
	ResponseCode         string
	RequestsPerSecond    float64
}

type MeshTelemetryPort interface {
	Availability(ctx context.Context) (bool, string, error)
	Flows(ctx context.Context, filter FlowFilter) ([]Flow, error)
}

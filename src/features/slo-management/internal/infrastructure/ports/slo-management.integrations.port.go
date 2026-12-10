/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SLO MANAGEMENT INTEGRATION PORTS

 1. Role:
    - Isolates Prometheus PromQL querying, PagerDuty/Jira incident dispatching, Sloth/Pyrra CRD
      YAML exporting, system clock, and UUID generation behind strictly typed Go interfaces.
 2. Invariants:
    - Strictly typed Go structs only; zero untyped maps or interface{}.
    - Zero comments below package declaration.
*/
package ports

import (
	"context"
	"time"

	"internal-developer-platform/src/features/slo-management/internal/contracts"
)

type PromQLSampleInput struct {
	TenantID string
	SLO      contracts.SLODefinition
	Config   contracts.SLOPolicyConfig
	Now      time.Time
}

type PrometheusQueryPort interface {
	QuerySLIMetrics(ctx context.Context, in PromQLSampleInput) (contracts.SLIMetricSample, error)
}

type DispatchAlertInput struct {
	TenantID       string
	SLO            contracts.SLODefinition
	Dispatch       contracts.AlertDispatch
	Summary        string
	IdempotencyKey string
}

type DispatchAlertResult struct {
	Status      contracts.DispatchStatus
	ExternalRef string
	ErrorDetail string
}

type IncidentNotifierPort interface {
	DispatchAlert(ctx context.Context, in DispatchAlertInput) (DispatchAlertResult, error)
}

type CRDExportResult struct {
	CRDFamily contracts.CRDFamily
	Manifest  string
}

type SLOCRDExporterPort interface {
	ExportCRD(ctx context.Context, slo contracts.SLODefinition, cfg contracts.SLOPolicyConfig) (CRDExportResult, error)
}

type ClockPort interface {
	NowUTC() time.Time
}

type IDGeneratorPort interface {
	NewUUID() string
	NewPublicID(prefix string) string
	NewOpaqueToken() string
}

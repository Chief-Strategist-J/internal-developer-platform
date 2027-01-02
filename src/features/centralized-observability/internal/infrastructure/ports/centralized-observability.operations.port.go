/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY OPERATIONS PORTS (V.3 role 10)

 1. Role:
    - Store of tenant monitoring resources and check results, and the data this feature asks other features for.
 2. Invariants:
    - Every method is tenant scoped except ClaimDue and Known, which run as the worker role; a stale version is a failed precondition. ServerDirectory, ChangeHistory and RetentionPlanner speak this feature's types so a bridge can satisfy them. Zero inline comments below this header.
*/
package ports

import (
	"context"
	"time"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
)

type LatencyThresholdSource interface {
	// LatencyThresholdMs returns 0 when the service has no SLO latency threshold.
	LatencyThresholdMs(ctx context.Context, tenantID, serviceName string) (int, error)
}

type OperationsStore interface {
	TenantSettingsStore
	RegionStore
	StatusPageStore
	Settings(ctx context.Context, tenantID string) (contracts.OverviewSettings, error)
	SaveSettings(ctx context.Context, tenantID string, settings contracts.OverviewSettings) error
	// CheckedServices returns the (tenant, service) pairs with results since the time; runs as the worker role.
	CheckedServices(ctx context.Context, since time.Time) ([]contracts.SLOThreshold, error)
	RollupUptime(ctx context.Context, since time.Time, slo []contracts.SLOThreshold) error
	Uptime(ctx context.Context, tenantID string, from time.Time) ([]contracts.UptimeRow, error)
	ListViews(ctx context.Context, tenantID, actorID, afterID string, limit int) ([]contracts.SavedView, error)
	GetView(ctx context.Context, tenantID, actorID, id string) (contracts.SavedView, error)
	InsertView(ctx context.Context, tenantID string, view contracts.SavedView) error
	UpdateView(ctx context.Context, tenantID string, view contracts.SavedView, expected int64) error
	DeleteView(ctx context.Context, tenantID, id string, expected int64) error
	ServiceSamples(ctx context.Context, tenantID string, since time.Time) ([]contracts.ServiceSample, error)
	List(ctx context.Context, tenantID string, q contracts.ResourceQuery) ([]contracts.Resource, error)
	Get(ctx context.Context, tenantID, kind, id string) (contracts.Resource, error)
	Insert(ctx context.Context, res contracts.Resource, runAt *time.Time) error
	// Known returns which of the (tenantIDs[i], ids[i]) resources already exist, deleted ones included; runs as the worker role.
	Known(ctx context.Context, tenantIDs, ids []string) (map[string]bool, error)
	Update(ctx context.Context, res contracts.Resource, expected int64) error
	Delete(ctx context.Context, tenantID, kind, id string, expected int64) error
	SetStatus(ctx context.Context, tenantID, id string, status []byte, done bool) error
	ClaimDue(ctx context.Context, now time.Time, lease time.Duration, limit int) ([]contracts.Resource, error)
	AddResult(ctx context.Context, tenantID, checkID string, result contracts.CheckResult, keepAfter time.Time) error
	Results(ctx context.Context, tenantID, checkID, beforeID string, limit int) ([]contracts.CheckResult, error)
}

// ApplicationCheckSource reads the application health checks another feature owns.
type ApplicationCheckSource interface {
	// Checks returns up to limit checks of all tenants ordered by key "tenantID/id", after the given key.
	Checks(ctx context.Context, afterKey string, limit int) ([]contracts.ApplicationCheck, error)
	Check(ctx context.Context, tenantID, id string) (check contracts.ApplicationCheck, found bool, err error)
}

type ServerDirectory interface {
	// Hosts returns the tenant's registered servers ordered by id, after the given id.
	Hosts(ctx context.Context, tenantID, afterID string, limit int) ([]contracts.RegisteredHost, error)
	// Server returns found=false when the tenant has no such server.
	Server(ctx context.Context, tenantID, serverID string) (info contracts.ServerInfo, found bool, err error)
}

type ChangeHistory interface {
	Changes(ctx context.Context, tenantID, serviceName string, from, to time.Time) ([]contracts.Change, error)
}

type RetentionPlanner interface {
	// PlanRetention creates a plan that needs approval and returns its id.
	PlanRetention(ctx context.Context, tenantID, actorID, componentID, retentionTime string) (planID string, err error)
}

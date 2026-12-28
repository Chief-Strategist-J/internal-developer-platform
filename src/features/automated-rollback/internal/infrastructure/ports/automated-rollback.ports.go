/*
ALGORITHM & ARCHITECTURE BLUEPRINT: AUTOMATED ROLLBACK CONSUMER PORTS (V.3 role 10, X-03, DM-14)

1. Purpose:
   - Defines narrow feature-owned interfaces for Rollout abort, GitOps convergence,
     Git revert PR creation, Prometheus drain/signal verification, and transactional ledger storage.
2. Invariants:
   - Ports depend only on feature contracts and standard context.
   - Zero inline comments below this header.
*/

package ports

import (
	"context"
	"time"

	"internal-developer-platform/src/features/automated-rollback/internal/contracts"
)

type RolloutPort interface {
	SetCanaryWeightZero(ctx context.Context, tenantID, serviceName, rolloutID string) error
	VerifyStableCapacity(ctx context.Context, tenantID, serviceName, rolloutID string) error
	ScaleDownCanary(ctx context.Context, tenantID, serviceName, rolloutID string) error
	IsolateQuarantinedPod(ctx context.Context, tenantID, serviceName, rolloutID string) (string, error)
}

type GitOpsPort interface {
	VerifyRevisionSynced(ctx context.Context, tenantID, serviceName, targetSHA string) (bool, error)
}

type GitRevertPort interface {
	OpenSignedRevertPR(ctx context.Context, input contracts.TriggerRollbackInput) (string, error)
}

type SignalsPort interface {
	VerifyCanaryRPSZero(ctx context.Context, tenantID, serviceName, rolloutID string) (bool, error)
}

type ForensicPodPort interface {
	ListCanaryPods(ctx context.Context, tenantID, serviceName, rolloutID string) ([]contracts.CanaryPod, error)
	CollectPodLogs(ctx context.Context, podName string) ([]byte, error)
	IsolateCanaryPod(ctx context.Context, tenantID, rolloutID, podName string, ttl time.Duration) error
	WatchQuarantinedPods(ctx context.Context) error
	ListQuarantinedPods(ctx context.Context) ([]contracts.QuarantinedPod, error)
	DeleteQuarantinedPod(ctx context.Context, podName string) error
	DeleteCanaryPod(ctx context.Context, podName string) error
}

type ForensicTelemetryPort interface {
	CollectTraces(ctx context.Context, serviceName string) ([]byte, error)
	CollectProfile(ctx context.Context, podIP string, artifact contracts.ForensicArtifact) ([]byte, error)
}

type ForensicStorePort interface {
	PutObject(ctx context.Context, tenantID, key string, body []byte) (string, error)
}

type PeerSignalsPort interface {
	PeerErrorSamples(ctx context.Context, tenantID, dependency, excludeService string) ([]contracts.PeerSample, error)
}

type FeatureFlagPort interface {
	DisableFlags(ctx context.Context, tenantID, serviceName string, flags []string) error
}

type ProbePort interface {
	RunProbes(ctx context.Context, tenantID, serviceName, rolloutID string) (contracts.ProbeResult, error)
}

type NotifierPort interface {
	Notify(ctx context.Context, n contracts.Notification) error
}

type RepositoryPort interface {
	AppendOutboxEvent(ctx context.Context, tenantID, aggregateID, eventType string, payload any) error
	GetServiceFreeze(ctx context.Context, tenantID, serviceName string) (*contracts.ServiceFreeze, error)
	SaveRollbackAndFreeze(ctx context.Context, event contracts.RollbackEvent, freeze contracts.ServiceFreeze, eventType string) error
	GetRollbackByPublicID(ctx context.Context, tenantID, publicID string) (*contracts.RollbackEvent, error)
	ListRollbacks(ctx context.Context, tenantID string) ([]contracts.RollbackEvent, error)
	PageRollbacks(ctx context.Context, tenantID, lastID string, limit int) ([]contracts.RollbackEvent, error)
	UpdateRollbackStatus(ctx context.Context, event contracts.RollbackEvent, eventType string) error
	ResetServiceBreaker(ctx context.Context, freeze contracts.ServiceFreeze, eventType string) error
}

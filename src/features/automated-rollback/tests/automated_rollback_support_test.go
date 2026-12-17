/*
ALGORITHM & ARCHITECTURE BLUEPRINT: AUTOMATED ROLLBACK TEST SUPPORT (V.3 role 13)

1. Purpose:
   - Gives every test a real Postgres repository and a unique tenant per test, and provides a test-only double for
     the external control plane (Argo Rollouts, Argo CD, Git host, Prometheus, forensic and flag systems).
2. Invariants:
   - Storage is never doubled: the repository is always the Postgres adapter, skipped when DATABASE_URL is unset.
   - The control-plane double lives only in test code and never touches storage.
   - Zero inline comments below this header.
*/

package tests

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"

	"internal-developer-platform/src/features/automated-rollback/internal/contracts"
	"internal-developer-platform/src/features/automated-rollback/internal/infrastructure/adapters"
)

func newRepo(t *testing.T) *adapters.PostgresRepositoryAdapter {
	t.Helper()
	return adapters.NewPostgresRepositoryAdapter(openRollbackDB(t))
}

func newTenant() string {
	return "rb-" + uuid.NewString()[:12]
}

type controlPlaneDouble struct{}

func newControlPlaneDouble() *controlPlaneDouble {
	return &controlPlaneDouble{}
}

func (f *controlPlaneDouble) SetCanaryWeightZero(context.Context, string, string, string) error {
	return nil
}

func (f *controlPlaneDouble) VerifyStableCapacity(context.Context, string, string, string) error {
	return nil
}

func (f *controlPlaneDouble) ScaleDownCanary(context.Context, string, string, string) error {
	return nil
}

func (f *controlPlaneDouble) IsolateQuarantinedPod(_ context.Context, tenantID, serviceName, rolloutID string) (string, error) {
	return fmt.Sprintf("pod-%s-%s-%s-quarantined", tenantID, serviceName, rolloutID), nil
}

func (f *controlPlaneDouble) VerifyRevisionSynced(_ context.Context, _, _, targetSHA string) (bool, error) {
	return targetSHA != "", nil
}

func (f *controlPlaneDouble) OpenSignedRevertPR(_ context.Context, in contracts.TriggerRollbackInput) (string, error) {
	return fmt.Sprintf("https://git.internal/org/%s/pulls/revert-%s", in.ServiceName, in.AbortedSHA), nil
}

func (f *controlPlaneDouble) VerifyCanaryRPSZero(context.Context, string, string, string) (bool, error) {
	return true, nil
}

func (f *controlPlaneDouble) ListCanaryPods(context.Context, string, string, string) ([]contracts.CanaryPod, error) {
	return []contracts.CanaryPod{{Name: "canary-0", IP: "10.0.0.1"}}, nil
}

func (f *controlPlaneDouble) CollectPodLogs(_ context.Context, podName string) ([]byte, error) {
	return []byte(podName), nil
}

func (f *controlPlaneDouble) WatchQuarantinedPods(context.Context) error {
	return nil
}

func (f *controlPlaneDouble) IsolateCanaryPod(context.Context, string, string, string, time.Duration) error {
	return nil
}

func (f *controlPlaneDouble) ListQuarantinedPods(context.Context) ([]contracts.QuarantinedPod, error) {
	return nil, nil
}

func (f *controlPlaneDouble) DeleteQuarantinedPod(context.Context, string) error {
	return nil
}

func (f *controlPlaneDouble) DeleteCanaryPod(context.Context, string) error {
	return nil
}

func (f *controlPlaneDouble) CollectTraces(_ context.Context, serviceName string) ([]byte, error) {
	return []byte(serviceName), nil
}

func (f *controlPlaneDouble) CollectProfile(_ context.Context, podIP string, _ contracts.ForensicArtifact) ([]byte, error) {
	return []byte(podIP), nil
}

func (f *controlPlaneDouble) PutObject(_ context.Context, _, key string, _ []byte) (string, error) {
	return "double://" + key, nil
}

func (f *controlPlaneDouble) PeerErrorSamples(context.Context, string, string, string) ([]contracts.PeerSample, error) {
	return nil, nil
}

func (f *controlPlaneDouble) DisableFlags(context.Context, string, string, []string) error {
	return nil
}

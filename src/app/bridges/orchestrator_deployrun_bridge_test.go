/*
TEST: DEPLOY RUN BRIDGES (X-03, I-06): unresolved provider fails closed; cross-tenant run is never returned.
*/
package bridges

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	deploymentorchestrator "internal-developer-platform/src/features/deployment-orchestrator"
)

type fakeRunProvider struct {
	runs map[string]deploymentorchestrator.DeployRunSummary
	prev map[string]deploymentorchestrator.DeployRunSummary
}

func (f fakeRunProvider) GetRunSummary(_ context.Context, tenantID, runID string) (deploymentorchestrator.DeployRunSummary, bool, error) {
	r, ok := f.runs[tenantID+"/"+runID]
	return r, ok, nil
}

func (f fakeRunProvider) PreviousReadyRun(_ context.Context, tenantID, runID string) (deploymentorchestrator.DeployRunSummary, bool, error) {
	r, ok := f.prev[tenantID+"/"+runID]
	return r, ok, nil
}

func TestDeployRunBridge_NilProviderFailsClosed(t *testing.T) {
	b := NewStrategiesDeployRunBridge(func() deploymentorchestrator.DeployRunProvider { return nil })
	_, found, err := b.GetRun(context.Background(), "t1", "drun_x")
	require.Error(t, err)
	require.False(t, found)
}

func TestDeployRunBridge_CrossTenantNotFound(t *testing.T) {
	p := fakeRunProvider{runs: map[string]deploymentorchestrator.DeployRunSummary{"t1/drun_a": {RunID: "drun_a", ServiceName: "svc"}}}
	b := NewStrategiesDeployRunBridge(func() deploymentorchestrator.DeployRunProvider { return p })
	_, found, err := b.GetRun(context.Background(), "t2", "drun_a")
	require.NoError(t, err)
	require.False(t, found)
	run, found, err := b.GetRun(context.Background(), "t1", "drun_a")
	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, "svc", run.ServiceName)
}

func TestRollbackHistoryBridge_RejectsPreviousInOtherEnvironment(t *testing.T) {
	p := fakeRunProvider{
		runs: map[string]deploymentorchestrator.DeployRunSummary{"t1/drun_b": {RunID: "drun_b", ServiceName: "svc", Environment: "prod"}},
		prev: map[string]deploymentorchestrator.DeployRunSummary{"t1/drun_b": {RunID: "drun_a", ServiceName: "svc", Environment: "staging"}},
	}
	b := NewRollbackDeployHistoryBridge(func() deploymentorchestrator.DeployRunProvider { return p })
	_, found, err := b.PreviousGoodRun(context.Background(), "t1", "drun_b")
	require.NoError(t, err)
	require.False(t, found)
}

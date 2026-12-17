/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DISASTER RECOVERY UNCONFIGURED CLOUD ADAPTER (FAIL CLOSED) (V.3 role 11, G-07)

1. Purpose:
   - Stand-in for the cloud DR ports when no cloud project is configured; every call answers a typed downstream-unavailable error.
2. Invariants:
   - No call ever succeeds and no probe ever reports healthy through this adapter.
   - Zero inline comments below this header.
*/

package adapters

import (
	"context"

	"internal-developer-platform/src/features/disaster-recovery/internal/contracts"
	"internal-developer-platform/src/features/disaster-recovery/internal/infrastructure/ports"
	"internal-developer-platform/src/shared/constants"
	"internal-developer-platform/src/shared/errors"
)

type CloudDRProvider interface {
	ports.DatabaseFailoverPort
	ports.TrafficRoutingPort
	ports.ClusterFailoverPort
	ports.SecretReplicationPort
	ports.DependencyProbePort
}

type UnconfiguredCloudDRAdapter struct{}

func NewUnconfiguredCloudDRAdapter() *UnconfiguredCloudDRAdapter {
	return &UnconfiguredCloudDRAdapter{}
}

func (a *UnconfiguredCloudDRAdapter) fail() error {
	return errors.NewDownstreamUnavailableError(constants.ErrDRProjectNotConfigured)
}

func (a *UnconfiguredCloudDRAdapter) GetReplicationLag(context.Context, contracts.DRDataStoreType, string, string, string) (int, error) {
	return 0, a.fail()
}

func (a *UnconfiguredCloudDRAdapter) InitiateSwitchover(context.Context, contracts.DRDataStoreType, string, string) error {
	return a.fail()
}

func (a *UnconfiguredCloudDRAdapter) InitiateReplicaFailover(context.Context, contracts.DRDataStoreType, string, string) error {
	return a.fail()
}

func (a *UnconfiguredCloudDRAdapter) FenceOldPrimary(context.Context, contracts.DRDataStoreType, string, string) error {
	return a.fail()
}

func (a *UnconfiguredCloudDRAdapter) InitiateFailbackSwitchover(context.Context, contracts.DRDataStoreType, string, string) error {
	return a.fail()
}

func (a *UnconfiguredCloudDRAdapter) GetRoutingPolicy(context.Context, string) (string, error) {
	return "", a.fail()
}

func (a *UnconfiguredCloudDRAdapter) SwitchTrafficToDR(context.Context, string, string) error {
	return a.fail()
}

func (a *UnconfiguredCloudDRAdapter) LockRoutingPolicy(context.Context, string) error {
	return a.fail()
}

func (a *UnconfiguredCloudDRAdapter) FailbackTrafficToPrimary(context.Context, string, string) error {
	return a.fail()
}

func (a *UnconfiguredCloudDRAdapter) VerifyClusterReadiness(context.Context, string) (bool, error) {
	return false, a.fail()
}

func (a *UnconfiguredCloudDRAdapter) ScaleWorkloads(context.Context, string, contracts.DRTopology) error {
	return a.fail()
}

func (a *UnconfiguredCloudDRAdapter) ExecuteRestorePlan(context.Context, string, string, string) error {
	return a.fail()
}

func (a *UnconfiguredCloudDRAdapter) VerifySecretParity(context.Context, contracts.DRSecretSyncSource, string, string) (bool, error) {
	return false, a.fail()
}

func (a *UnconfiguredCloudDRAdapter) SyncSecretsToDR(context.Context, contracts.DRSecretSyncSource, string, string) error {
	return a.fail()
}

func (a *UnconfiguredCloudDRAdapter) CheckCapacityReservation(context.Context, string, string) (bool, string, int64, error) {
	return false, "", 0, a.fail()
}

func (a *UnconfiguredCloudDRAdapter) CheckRegistryReachability(context.Context, string) (bool, string, int64, error) {
	return false, "", 0, a.fail()
}

func (a *UnconfiguredCloudDRAdapter) CheckBinaryAuthorization(context.Context, string) (bool, string, int64, error) {
	return false, "", 0, a.fail()
}

func (a *UnconfiguredCloudDRAdapter) CheckKMSKeyAvailability(context.Context, string) (bool, string, int64, error) {
	return false, "", 0, a.fail()
}

func (a *UnconfiguredCloudDRAdapter) CheckGitOpsHealth(context.Context, string) (bool, string, int64, error) {
	return false, "", 0, a.fail()
}

func (a *UnconfiguredCloudDRAdapter) CheckDNSRoutingPrecreated(context.Context, string) (bool, string, int64, error) {
	return false, "", 0, a.fail()
}

func (a *UnconfiguredCloudDRAdapter) CheckCertificateValidity(context.Context, string, string) (bool, string, int64, error) {
	return false, "", 0, a.fail()
}

func (a *UnconfiguredCloudDRAdapter) CheckObservabilitySink(context.Context, string) (bool, string, int64, error) {
	return false, "", 0, a.fail()
}

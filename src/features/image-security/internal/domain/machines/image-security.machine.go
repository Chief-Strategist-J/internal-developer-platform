package machines

import (
	"fmt"

	"internal-developer-platform/src/features/image-security/internal/contracts"
	"internal-developer-platform/src/shared/errors"
)

type ImageScanEvent string

const (
	EventStartScan    ImageScanEvent = "START_SCAN"
	EventScanPass     ImageScanEvent = "SCAN_PASS"
	EventScanFail     ImageScanEvent = "SCAN_FAIL"
	EventGrantWaiver  ImageScanEvent = "GRANT_WAIVER"
	EventRevokeWaiver ImageScanEvent = "REVOKE_WAIVER"
)

var scanTransitionTable = map[contracts.ScanStatus]map[ImageScanEvent]contracts.ScanStatus{
	contracts.ScanStatusPending:   {EventStartScan: contracts.ScanStatusScanning},
	contracts.ScanStatusScanning:  {EventScanPass: contracts.ScanStatusPassed, EventScanFail: contracts.ScanStatusBlocked, EventGrantWaiver: contracts.ScanStatusException},
	contracts.ScanStatusBlocked:   {EventGrantWaiver: contracts.ScanStatusException, EventStartScan: contracts.ScanStatusScanning},
	contracts.ScanStatusException: {EventRevokeWaiver: contracts.ScanStatusBlocked, EventStartScan: contracts.ScanStatusScanning},
	contracts.ScanStatusPassed:    {EventStartScan: contracts.ScanStatusScanning},
}

func TransitionScanState(current contracts.ScanStatus, event ImageScanEvent) (contracts.ScanStatus, error) {
	if next, ok := scanTransitionTable[current][event]; ok {
		return next, nil
	}
	return current, errors.NewConflictError(fmt.Sprintf("illegal scan state transition from %s via %s", current, event))
}

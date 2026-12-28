/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CLOUD CONNECTION STATE MACHINE (V.3 role 08, DM-60 to DM-62)

 1. Role:
    - Next status for each (status, command) pair. Total over the four statuses; a disconnected connection may be verified again.
*/
package machines

import "internal-developer-platform/src/features/infrastructure-as-code/internal/contracts"

type ConnectionCommand string

const (
	ConnectionVerified   ConnectionCommand = "verified"
	ConnectionRefused    ConnectionCommand = "refused"
	ConnectionDisconnect ConnectionCommand = "disconnect"
)

var connectionTargets = map[ConnectionCommand]string{
	ConnectionVerified:   contracts.ConnectionConnected,
	ConnectionRefused:    contracts.ConnectionInvalid,
	ConnectionDisconnect: contracts.ConnectionDisconnected,
}

func NextConnectionStatus(command ConnectionCommand) string {
	return connectionTargets[command]
}

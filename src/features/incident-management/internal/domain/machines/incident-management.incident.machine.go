/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INCIDENT MACHINE (V.3 role 08, DM-91)

 1. Role:
    - Pure transition table of state x command; resolved is terminal.
 2. Invariants:
    - Mirrors trigger incidents_guard_update. Zero inline comments below this header.
*/
package machines

import "internal-developer-platform/src/features/incident-management/internal/contracts"

var transitions = map[string]map[string]string{
	contracts.StateDeclared: {
		contracts.CommandPage:        contracts.StatePaged,
		contracts.CommandAcknowledge: contracts.StateAcknowledged,
		contracts.CommandResolve:     contracts.StateResolved,
	},
	contracts.StatePaged: {
		contracts.CommandPage:        contracts.StatePaged,
		contracts.CommandAcknowledge: contracts.StateAcknowledged,
		contracts.CommandResolve:     contracts.StateResolved,
	},
	contracts.StateAcknowledged: {
		contracts.CommandResolve: contracts.StateResolved,
		contracts.CommandMonitor: contracts.StateMonitoring,
	},
	contracts.StateMonitoring: {
		contracts.CommandResolve:     contracts.StateResolved,
		contracts.CommandAcknowledge: contracts.StateAcknowledged,
	},
}

func Transition(from, command string) (string, error) {
	to, ok := transitions[from][command]
	if !ok {
		return from, contracts.ErrTransition
	}
	return to, nil
}

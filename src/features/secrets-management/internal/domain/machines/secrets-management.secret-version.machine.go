/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SECRET VERSION MACHINE (V.3 role 08)

 1. Role:
    - Pure transition table committed -> active -> deprecated -> revoked; revoked is terminal.
 2. Invariants:
    - Mirrors trigger secret_versions_immutable_trg.
    - Zero inline comments below this header.
*/
package machines

import (
	"slices"

	"internal-developer-platform/src/features/secrets-management/internal/contracts"
)

const (
	VersionCommitted  = "committed"
	VersionActive     = contracts.StateActive
	VersionDeprecated = "deprecated"
	VersionRevoked    = contracts.StateRevoked
)

var versionTransitions = map[string][]string{
	VersionCommitted:  {VersionActive, VersionRevoked},
	VersionActive:     {VersionDeprecated, VersionRevoked},
	VersionDeprecated: {VersionRevoked},
}

func Transition(from, to string) (string, error) {
	if !slices.Contains(versionTransitions[from], to) {
		return from, contracts.ErrRevoked
	}
	return to, nil
}

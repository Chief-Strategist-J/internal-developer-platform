/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY KILL SWITCH (I-15, I-172)

 1. Role:
    - Process-local runtime switch read on every request; the startup value comes from configuration.
 2. Invariants:
    - Reads never block and never depend on a remote flag service, so the switch works when that service is down.
    - Zero inline comments below this header.
*/
package contracts

import "sync/atomic"

type KillSwitch struct {
	on atomic.Bool
}

func NewKillSwitch(enabled bool) *KillSwitch {
	k := &KillSwitch{}
	k.on.Store(enabled)
	return k
}

func (k *KillSwitch) Enabled() bool { return k != nil && k.on.Load() }

func (k *KillSwitch) Set(enabled bool) { k.on.Store(enabled) }

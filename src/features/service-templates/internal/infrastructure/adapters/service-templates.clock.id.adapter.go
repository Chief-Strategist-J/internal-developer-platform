/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SYSTEM CLOCK & UUID GENERATOR ADAPTERS

 1. Role:
    - Isolates time.Now() and uuid.New() behind ports.ClockPort and ports.IDGeneratorPort
      so domain and service packages remain pure of direct wall-clock and randomness calls.
 2. Invariants:
    - Zero comments below package declaration; <= 30 lines and <= 5 params per function.
*/
package adapters

import (
	"time"

	"github.com/google/uuid"

	"internal-developer-platform/src/features/service-templates/internal/infrastructure/ports"
)

type SystemClockAdapter struct{}

var _ ports.ClockPort = (*SystemClockAdapter)(nil)

func NewSystemClockAdapter() *SystemClockAdapter {
	return &SystemClockAdapter{}
}

func (a *SystemClockAdapter) NowUTC() time.Time {
	return time.Now().UTC()
}

type UUIDGeneratorAdapter struct{}

var _ ports.IDGeneratorPort = (*UUIDGeneratorAdapter)(nil)

func NewUUIDGeneratorAdapter() *UUIDGeneratorAdapter {
	return &UUIDGeneratorAdapter{}
}

func (a *UUIDGeneratorAdapter) NewUUID() string {
	return uuid.New().String()
}

func (a *UUIDGeneratorAdapter) NewPublicID(prefix string) string {
	return prefix + "_" + uuid.New().String()[:12]
}

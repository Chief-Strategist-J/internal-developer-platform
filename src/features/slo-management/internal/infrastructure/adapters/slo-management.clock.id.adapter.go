/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SYSTEM CLOCK, UUID & OPAQUE TOKEN GENERATOR ADAPTERS

 1. Role:
    - Isolates time.Now(), uuid.New(), and crypto/rand opaque token generation behind
      ports.ClockPort and ports.IDGeneratorPort.
 2. Invariants:
    - Zero comments below package declaration; <= 30 non-blank lines and <= 5 params per function.
*/
package adapters

import (
	"crypto/rand"
	"encoding/hex"
	"time"

	"github.com/google/uuid"

	"internal-developer-platform/src/features/slo-management/internal/infrastructure/ports"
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

func (a *UUIDGeneratorAdapter) NewOpaqueToken() string {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return uuid.NewString() + uuid.NewString()
	}
	return "slo_ovr_" + hex.EncodeToString(buf)
}

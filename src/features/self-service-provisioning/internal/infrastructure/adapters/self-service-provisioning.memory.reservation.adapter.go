/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SELF-SERVICE PROVISIONING ADAPTER (V.3 role 11, Invariant A)

 1. Role:
    - Concrete adapter implementation separated per V.4 Invariant A.
 2. Invariants:
    - Zero inline comments below this header.
*/
package adapters

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sync"
	"time"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/self-service-provisioning/internal/contracts"
	"internal-developer-platform/src/features/self-service-provisioning/internal/domain/rules"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/shared/errors"
)

type memoryReservationEntry struct {
	record    contracts.ReservationRecord
	expiresAt time.Time
}

type MemoryProvisioningReservationAdapter struct {
	mu           sync.Mutex
	reservations map[string]memoryReservationEntry
	ceilings     map[string]contracts.TenantCapacityCeiling
}

func NewMemoryProvisioningReservationAdapter() *MemoryProvisioningReservationAdapter {
	return &MemoryProvisioningReservationAdapter{
		reservations: make(map[string]memoryReservationEntry),
		ceilings:     make(map[string]contracts.TenantCapacityCeiling),
	}
}

func (a *MemoryProvisioningReservationAdapter) Reserve(ctx context.Context, req contracts.ReservationRequest) (*contracts.ReservationRecord, error) {
	return observability.RunTracedClient(ctx, "self_service.reservation.memory.reserve", func(ctx context.Context) (*contracts.ReservationRecord, error) {
		a.mu.Lock()
		defer a.mu.Unlock()
		return a.reserveLocked(req, time.Now())
	}, attribute.String("db.system", "memory"), attribute.String("tenant.id", req.TenantID))
}

func (a *MemoryProvisioningReservationAdapter) reserveLocked(req contracts.ReservationRequest, now time.Time) (*contracts.ReservationRecord, error) {
	req, ttl := normalizeReservationReq(req)
	ceiling, ok := a.ceilings[req.TenantID]
	if !ok {
		ceiling = rules.DefaultTenantCapacityCeiling(req.TenantID)
	}
	quotaUsed, ipUsed, err := a.collectUsageAndCheckConflict(req, now)
	if err != nil {
		return nil, err
	}
	if err := rules.ValidateCapacityReservation(quotaUsed, ipUsed, req, ceiling); err != nil {
		return nil, err
	}
	rec := buildReservationRecord(req, now)
	a.reservations[rec.ID] = memoryReservationEntry{record: rec, expiresAt: now.Add(time.Duration(ttl) * time.Second)}
	return &rec, nil
}

func normalizeReservationReq(req contracts.ReservationRequest) (contracts.ReservationRequest, int) {
	if req.NormalizedName == "" {
		req.NormalizedName = rules.NormalizeResourceName(req.RawName)
	}
	ttl := req.TTLSeconds
	if ttl <= 0 {
		ttl = 900
	}
	return req, ttl
}

func (a *MemoryProvisioningReservationAdapter) collectUsageAndCheckConflict(req contracts.ReservationRequest, now time.Time) (int, int, error) {
	quotaUsed, ipUsed := 0, 0
	for id, entry := range a.reservations {
		if entry.record.Status == "RESERVED" && !entry.expiresAt.After(now) {
			entry.record.Status = "EXPIRED"
			a.reservations[id] = entry
			continue
		}
		if entry.record.Status != "RESERVED" && entry.record.Status != "COMMITTED" {
			continue
		}
		if entry.record.ResourceKind == req.ResourceKind && entry.record.NormalizedName == req.NormalizedName {
			return 0, 0, errors.NewConflictError(fmt.Sprintf("resource name %q is already reserved", req.NormalizedName))
		}
		if entry.record.TenantID == req.TenantID {
			quotaUsed += entry.record.QuotaUnits
			ipUsed += entry.record.IPCIDRBlocks
		}
	}
	return quotaUsed, ipUsed, nil
}

func buildReservationRecord(req contracts.ReservationRequest, now time.Time) contracts.ReservationRecord {
	resID := fmt.Sprintf("ssp-res-%d", now.UnixNano())
	sum := sha256.Sum256([]byte(resID + ":" + req.TenantID + ":" + req.NormalizedName))
	return contracts.ReservationRecord{
		ID: resID, PublicID: "sspr_" + hex.EncodeToString(sum[:13]),
		TenantID: req.TenantID, ResourceKind: req.ResourceKind, NormalizedName: req.NormalizedName,
		QuotaUnits: req.QuotaUnits, IPCIDRBlocks: req.IPCIDRBlocks, Status: "RESERVED",
	}
}

func (a *MemoryProvisioningReservationAdapter) Commit(ctx context.Context, reservationID string) error {
	return observability.WithClientSpan(ctx, "self_service.reservation.memory.commit", func(ctx context.Context) error {
		a.mu.Lock()
		defer a.mu.Unlock()
		entry, ok := a.reservations[reservationID]
		if ok && entry.record.Status == "RESERVED" {
			entry.record.Status = "COMMITTED"
			a.reservations[reservationID] = entry
		}
		return nil
	}, attribute.String("db.system", "memory"), attribute.String("reservation.id", reservationID))
}

func (a *MemoryProvisioningReservationAdapter) Release(ctx context.Context, reservationID string) error {
	return observability.WithClientSpan(ctx, "self_service.reservation.memory.release", func(ctx context.Context) error {
		a.mu.Lock()
		defer a.mu.Unlock()
		entry, ok := a.reservations[reservationID]
		if ok && entry.record.Status == "RESERVED" {
			entry.record.Status = "RELEASED"
			a.reservations[reservationID] = entry
		}
		return nil
	}, attribute.String("db.system", "memory"), attribute.String("reservation.id", reservationID))
}

func (a *MemoryProvisioningReservationAdapter) SetTenantCeiling(ctx context.Context, ceiling contracts.TenantCapacityCeiling) error {
	return observability.WithClientSpan(ctx, "self_service.reservation.memory.set_ceiling", func(ctx context.Context) error {
		a.mu.Lock()
		defer a.mu.Unlock()
		a.ceilings[ceiling.TenantID] = ceiling
		return nil
	}, attribute.String("db.system", "memory"), attribute.String("tenant.id", ceiling.TenantID))
}

/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ENVIRONMENT MANAGEMENT DOMAIN RULES (V.3 role 05)

 1. Role:
    - Pure, stateless invariant enforcement for EM-01 through EM-18:
      region subset validation, opaque project ID generation, cross-env flow validation,
      ephemeral TTL clamping, promotion gate checks, and PAM access bounds.
 2. Invariants:
    - Zero I/O, zero side effects, zero inline comments below this header.
*/
package rules

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"internal-developer-platform/src/features/environment-management/internal/contracts"
)

var (
	ErrRegionNotAllowed     = errors.New("region not allowed for environment class")
	ErrInvalidFlowKind      = errors.New("cross-environment flow kind forbidden between classes")
	ErrFlowExpiryRequired   = errors.New("cross-environment flow requires positive TTL")
	ErrFlowScopeRequired    = errors.New("cross-environment flow requires services, methods, and identities")
	ErrTTLBeyondMax         = errors.New("preview TTL exceeds class ttl_max")
	ErrPromotionSourceDeny  = errors.New("source environment type not in target promotion_from")
	ErrPromotionDigestOnly  = errors.New("promotion requires immutable sha256 digest")
	ErrApproverSameAsReq    = errors.New("approver cannot be the same as requester")
	ErrPlanHashMismatch     = errors.New("approval plan_hash does not match promotion plan_hash")
	ErrAccessDurationBounds = errors.New("access request duration must be positive and bounded")
)

func ValidateRegionsSubset(requested []string, allowed []string) error {
	if len(requested) == 0 {
		return ErrRegionNotAllowed
	}
	for _, r := range requested {
		if !slices.Contains(allowed, r) {
			return fmt.Errorf("%w: %s", ErrRegionNotAllowed, r)
		}
	}
	return nil
}

func GenerateOpaqueProjectID(prefix string) (string, error) {
	buf := make([]byte, 6)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	cleanPrefix := strings.ToLower(strings.TrimSpace(prefix))
	if cleanPrefix == "" {
		cleanPrefix = "env"
	}
	if len(cleanPrefix) > 12 {
		cleanPrefix = cleanPrefix[:12]
	}
	id := fmt.Sprintf("%s-%s", cleanPrefix, hex.EncodeToString(buf))
	if len(id) > 30 {
		id = id[:30]
	}
	return id, nil
}

func ValidateFlowCreation(sourceClass, targetClass string, req contracts.CreateFlowRequest) error {
	if req.TTLSeconds <= 0 {
		return ErrFlowExpiryRequired
	}
	if len(req.Services) == 0 || len(req.Methods) == 0 || len(req.Identities) == 0 {
		return ErrFlowScopeRequired
	}
	if strings.EqualFold(sourceClass, "nonprod") && strings.EqualFold(targetClass, "prod") && req.Kind != contracts.FlowKindPromotion {
		return fmt.Errorf("%w: nonprod to prod only allows promotion", ErrInvalidFlowKind)
	}
	if strings.EqualFold(sourceClass, "prod") && strings.EqualFold(targetClass, "nonprod") && req.Kind == contracts.FlowKindReadOnlyData {
		return fmt.Errorf("%w: prod to nonprod data flow forbidden", ErrInvalidFlowKind)
	}
	return nil
}

func ClampPreviewTTL(requestedSeconds int64, classTTLMax *int64) (int64, error) {
	if requestedSeconds <= 0 {
		return 0, ErrTTLBeyondMax
	}
	if classTTLMax != nil && requestedSeconds > *classTTLMax {
		return *classTTLMax, nil
	}
	return requestedSeconds, nil
}

func ValidatePreviewExtension(preview contracts.EphemeralPreview, additionalSeconds int64, classTTLMax *int64) (time.Time, error) {
	if additionalSeconds <= 0 {
		return time.Time{}, ErrTTLBeyondMax
	}
	nextReap := preview.ReapAt.Add(time.Duration(additionalSeconds) * time.Second)
	if classTTLMax != nil {
		maxReap := preview.CreatedAt.Add(time.Duration(*classTTLMax) * time.Second)
		if nextReap.After(maxReap) {
			return time.Time{}, ErrTTLBeyondMax
		}
	}
	return nextReap, nil
}

func ValidatePromotionCreation(sourceType string, targetType contracts.EnvironmentType, req contracts.CreatePromotionRequest) error {
	if !strings.HasPrefix(req.Digest, "sha256:") || len(req.Digest) < 16 {
		return ErrPromotionDigestOnly
	}
	if !slices.Contains(targetType.PromotionFrom, sourceType) {
		return fmt.Errorf("%w: %s", ErrPromotionSourceDeny, sourceType)
	}
	return nil
}

func ValidatePromotionApproval(promo contracts.Promotion, req contracts.ApprovePromotionRequest) error {
	if strings.EqualFold(promo.Requester, req.Approver) {
		return ErrApproverSameAsReq
	}
	if promo.PlanHash != req.PlanHash {
		return ErrPlanHashMismatch
	}
	return nil
}

func ValidateAccessRequest(req contracts.CreateAccessRequest, maxSeconds int64) error {
	if req.DurationSeconds <= 0 || (maxSeconds > 0 && req.DurationSeconds > maxSeconds) {
		return ErrAccessDurationBounds
	}
	return nil
}

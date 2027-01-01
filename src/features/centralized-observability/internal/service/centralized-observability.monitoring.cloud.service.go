/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CLOUD MONITORING SERVICE (V.3 role 06, G-11)

 1. Role:
    - Opens a session on the tenant's cloud connection and lets the adapter of its provider answer.
 2. Invariants:
    - The region is a plain name, so it cannot change which host is called. Zero inline comments below this header.
*/
package service

import (
	"context"
	"regexp"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	"internal-developer-platform/src/features/centralized-observability/internal/domain/rules"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

var cloudRegion = regexp.MustCompile(`^[a-z0-9-]*$`)

func (s *MonitoringService) Cloud(ctx context.Context, tenantID, connectionID string, q contracts.CloudQuery) (contracts.CloudResult, error) {
	if !cloudRegion.MatchString(q.Region) {
		return contracts.CloudResult{}, sharedErrors.NewValidationError("region is not a valid name").AtQuery("region")
	}
	if err := rules.ValidateMetricWindow(q.Window.From, q.Window.To, q.Window.StepSeconds, s.limits.MaxStepSeconds); err != nil {
		return contracts.CloudResult{}, err
	}
	if s.credentials == nil {
		return contracts.CloudResult{}, sharedErrors.NewDownstreamUnavailableError(contracts.MsgCloudMissing)
	}
	credential, err := s.credentials.CloudCredential(ctx, tenantID, connectionID)
	if err != nil {
		return contracts.CloudResult{}, err
	}
	adapter, ok := s.clouds[credential.Provider]
	if !ok {
		return contracts.CloudResult{}, sharedErrors.NewRuleViolationError(contracts.RuleCloudProvider, contracts.MsgCloudProvider)
	}
	return adapter.Read(ctx, credential, q)
}

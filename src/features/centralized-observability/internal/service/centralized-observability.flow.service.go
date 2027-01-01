package service

import (
	"context"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
)

func (s *MonitoringService) NetworkFlows(ctx context.Context, tenantID string, limit int) ([]KeyedItem, error) {
	endpoint, err := s.resolver.Resolve(ctx, tenantID, contracts.SourceHubble)
	if err != nil {
		return nil, err
	}
	flows, err := s.flows.Flows(ctx, endpoint, limit)
	if err != nil {
		return nil, err
	}
	items := make([]KeyedItem, 0, len(flows))
	for _, flow := range flows {
		items = append(items, KeyedItem{Key: flow.Key, Value: flow.Value})
	}
	return items, nil
}

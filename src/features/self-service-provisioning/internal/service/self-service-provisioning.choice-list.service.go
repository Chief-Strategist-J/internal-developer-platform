/*
ALGORITHM & ARCHITECTURE BLUEPRINT: TENANT CHOICE LIST SERVICE

 1. Role:
    - Validates and stores user-managed choice lists; the tenant owns every value.
 2. Invariants:
    - Zero inline comments below this header.
*/
package service

import (
	"context"

	"internal-developer-platform/src/features/self-service-provisioning/internal/contracts"
	"internal-developer-platform/src/features/self-service-provisioning/internal/domain/rules"
	"internal-developer-platform/src/features/self-service-provisioning/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability/instrument"
)

const (
	spanSvcListChoiceLists = "self_service.service.list_choice_lists"
	spanSvcPutChoiceList   = "self_service.service.put_choice_list"
)

type ChoiceListService struct {
	repo ports.ChoiceListPort
}

func NewChoiceListService(repo ports.ChoiceListPort) *ChoiceListService {
	return &ChoiceListService{repo: repo}
}

func (s *ChoiceListService) List(ctx context.Context, tenantID string) ([]contracts.ChoiceList, error) {
	return instrument.SpanResult(ctx, spanSvcListChoiceLists, func(ctx context.Context) ([]contracts.ChoiceList, error) {
		return s.repo.ListChoiceLists(ctx, tenantID)
	})
}

func (s *ChoiceListService) Put(ctx context.Context, tenantID string, list contracts.ChoiceList) (contracts.ChoiceList, error) {
	return instrument.SpanResult(ctx, spanSvcPutChoiceList, func(ctx context.Context) (contracts.ChoiceList, error) {
		if err := rules.ValidateCloudID(list.Key, "key"); err != nil {
			return contracts.ChoiceList{}, err
		}
		if err := rules.ValidateChoiceValues(list.Values); err != nil {
			return contracts.ChoiceList{}, err
		}
		return s.repo.SaveChoiceList(ctx, tenantID, list)
	})
}

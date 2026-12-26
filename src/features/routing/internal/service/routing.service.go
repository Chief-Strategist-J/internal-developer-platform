/*
ALGORITHM & ARCHITECTURE BLUEPRINT: Routing SERVICE

  - Orchestrates rules and ports; no IO of its own.
*/
package service

import "internal-developer-platform/src/features/routing/internal/infrastructure/ports"

type RoutingService struct {
	repo ports.RoutingRepositoryPort
}

func NewRoutingService(repo ports.RoutingRepositoryPort) *RoutingService {
	return &RoutingService{repo: repo}
}

/*
ALGORITHM & ARCHITECTURE BLUEPRINT: Routing REST HANDLER

  - Parses input, opens the ingress span, maps results to envelopes.
*/
package restv1

import "internal-developer-platform/src/features/routing/internal/service"

type RoutingHandler struct {
	service *service.RoutingService
}

func NewRoutingHandler(s *service.RoutingService) *RoutingHandler {
	return &RoutingHandler{service: s}
}

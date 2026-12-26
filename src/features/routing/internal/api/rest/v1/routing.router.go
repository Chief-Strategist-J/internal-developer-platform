/*
ALGORITHM & ARCHITECTURE BLUEPRINT: Routing REST ROUTER

  - Mounts the feature's endpoints; none are declared yet.
*/
package restv1

import "net/http"

type RoutingRouter struct {
	handler *RoutingHandler
}

func NewRoutingRouter(h *RoutingHandler) *RoutingRouter {
	return &RoutingRouter{handler: h}
}

func (r *RoutingRouter) RegisterRoutes(_ *http.ServeMux) {}

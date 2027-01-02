/*
ALGORITHM & ARCHITECTURE BLUEPRINT: Routing CHILD RESOURCE HANDLERS

  - Listeners, routes, subsets, endpoints and gateway runtime reads; route and policy edits.
*/
package restv1

import (
	"net/http"
	"slices"
	"strconv"

	"internal-developer-platform/src/features/routing/internal/contracts"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

func listeners(_ *http.Request, resource contracts.Resource) ([]contracts.GatewayServer, error) {
	return resource.(*contracts.Gateway).Servers, nil
}

func listenerID(s contracts.GatewayServer) string { return strconv.Itoa(s.Port) + "/" + s.Protocol }

func routes(_ *http.Request, resource contracts.Resource) ([]contracts.Route, error) {
	return resource.(*contracts.VirtualService).Routes, nil
}

func routeKey(r contracts.Route) string { return r.ID }

func subsets(_ *http.Request, resource contracts.Resource) ([]contracts.Subset, error) {
	return resource.(*contracts.DestinationRule).Subsets, nil
}

func subsetID(s contracts.Subset) string { return s.Name }

func endpoints(_ *http.Request, resource contracts.Resource) ([]contracts.ServiceEndpoint, error) {
	return resource.(*contracts.ServiceEntry).Endpoints, nil
}

func endpointID(e contracts.ServiceEndpoint) string { return e.Address + ":" + strconv.Itoa(e.Port) }

func addressID(a contracts.GatewayAddress) string { return a.Type + "/" + a.Value }

func (h *RoutingHandler) gatewayRoutes(r *http.Request, resource contracts.Resource) ([]contracts.Resource, error) {
	return h.service.GatewayRoutes(r.Context(), scopeOf(r), resource.Base())
}

func (h *RoutingHandler) gatewayStatus(r *http.Request, resource contracts.Resource) (any, error) {
	runtime, err := h.service.Runtime()
	if err != nil {
		return nil, err
	}
	return runtime.Status(r.Context(), resource.Base().Namespace, resource.Base().Name)
}

func (h *RoutingHandler) gatewayAddresses(r *http.Request, _ contracts.Resource) ([]contracts.GatewayAddress, error) {
	runtime, err := h.service.Runtime()
	if err != nil {
		return nil, err
	}
	return runtime.Addresses(r.Context())
}

func routeIndex(v *contracts.VirtualService, id string) (int, error) {
	i := slices.IndexFunc(v.Routes, func(route contracts.Route) bool { return route.ID == id })
	if i < 0 {
		return 0, sharedErrors.NewNotFoundError("route not found")
	}
	return i, nil
}

func (h *RoutingHandler) editRoutes(body func() any, edit func(*http.Request, *contracts.VirtualService, any) error) http.HandlerFunc {
	return h.conditional(contracts.ResourceKindVirtualService, func(w http.ResponseWriter, r *http.Request) (action, bool) {
		request := body()
		if request != nil && !decode(w, r, request) {
			return nil, false
		}
		return h.mutation(func(resource contracts.Resource) error {
			return edit(r, resource.(*contracts.VirtualService), request)
		}), true
	})
}

func newRoute() any { return &contracts.RouteRequest{} }

func addRoute(_ *http.Request, v *contracts.VirtualService, request any) error {
	route := contracts.Route{}
	err := merge(request, &route)
	v.Routes = append(v.Routes, route)
	return err
}

func patchRoute(r *http.Request, v *contracts.VirtualService, request any) error {
	i, err := routeIndex(v, r.PathValue(pathRoute))
	if err != nil {
		return err
	}
	return merge(request, &v.Routes[i])
}

func deleteRoute(r *http.Request, v *contracts.VirtualService, _ any) error {
	i, err := routeIndex(v, r.PathValue(pathRoute))
	if err != nil {
		return err
	}
	v.Routes = slices.Delete(v.Routes, i, i+1)
	return nil
}

func orderRoutes(_ *http.Request, v *contracts.VirtualService, request any) error {
	order := request.(*contracts.ReorderRoutesRequest).RouteIds
	out, seen := []contracts.Route{}, map[string]bool{}
	for _, id := range order {
		i, err := routeIndex(v, id)
		if err != nil || seen[id] {
			return sharedErrors.NewValidationError("routeIds must list every route exactly once").At("routeIds")
		}
		seen[id], out = true, append(out, v.Routes[i])
	}
	if len(out) != len(v.Routes) {
		return sharedErrors.NewValidationError("routeIds must list every route exactly once").At("routeIds")
	}
	v.Routes = out
	return nil
}

func (h *RoutingHandler) putSubsets() http.HandlerFunc {
	return h.conditional(contracts.ResourceKindDestinationRule, func(w http.ResponseWriter, r *http.Request) (action, bool) {
		request := &contracts.PutSubsetsRequest{}
		ok := decode(w, r, request)
		return h.mutation(func(resource contracts.Resource) error {
			resource.(*contracts.DestinationRule).Subsets = request.Subsets
			return nil
		}), ok
	})
}

func (h *RoutingHandler) putConnectionPolicy() http.HandlerFunc {
	return h.conditional(contracts.ResourceKindDestinationRule, func(w http.ResponseWriter, r *http.Request) (action, bool) {
		request := &contracts.ConnectionPolicy{}
		ok := decode(w, r, request)
		return h.mutation(func(resource contracts.Resource) error {
			resource.(*contracts.DestinationRule).TrafficPolicy = request
			return nil
		}), ok
	})
}

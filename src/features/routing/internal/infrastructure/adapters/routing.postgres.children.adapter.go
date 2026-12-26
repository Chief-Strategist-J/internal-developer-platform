/*
ALGORITHM & ARCHITECTURE BLUEPRINT: Routing POSTGRES CHILD ROWS

  - Ordered child rows are replaced as a whole with their parent; no arrays or jsonb.
*/
package adapters

import (
	"context"
	"database/sql"
	"maps"
	"slices"

	"internal-developer-platform/src/features/routing/internal/contracts"
	"internal-developer-platform/src/features/routing/internal/infrastructure/queries"
)

type writer struct {
	ctx    context.Context
	tx     *sql.Tx
	tenant string
	err    error
}

func (w *writer) exec(query string, args ...any) {
	if w.err == nil {
		_, w.err = w.tx.ExecContext(w.ctx, query, append([]any{w.tenant}, args...)...)
	}
}

func (w *writer) child(prefix string) (string, string) {
	id, err := newRowID()
	if w.err == nil {
		w.err = err
	}
	return id.String(), NewPublicID(prefix)
}

func (w *writer) hosts(query, parent string, hosts []string) {
	for i, host := range hosts {
		w.exec(query, parent, i, host)
	}
}

func writeChildren(ctx context.Context, tx *sql.Tx, tenantID string, resource contracts.Resource) error {
	parent, err := rowID(ctx, tx, resource)
	if err != nil {
		return err
	}
	w := &writer{ctx: ctx, tx: tx, tenant: tenantID}
	switch r := resource.(type) {
	case *contracts.Gateway:
		w.err = execAll(ctx, tx, parent, queries.DeleteGatewayHosts, queries.DeleteGatewayServers)
		w.gateway(parent, r)
	case *contracts.VirtualService:
		w.err = execAll(ctx, tx, parent, queries.DeleteRouteMatches, queries.DeleteRouteTargets, queries.DeleteRoutes,
			queries.DeleteVSHosts, queries.DeleteVSGateways)
		w.virtualService(parent, r)
	case *contracts.DestinationRule:
		w.err = execAll(ctx, tx, parent, queries.DeleteSubsetLabels, queries.DeleteSubsets)
		w.destinationRule(parent, r)
	case *contracts.ServiceEntry:
		w.err = execAll(ctx, tx, parent, queries.DeleteSEHosts, queries.DeleteSEPorts, queries.DeleteSEEndpoints)
		w.serviceEntry(parent, r)
	case *contracts.EgressGateway:
		w.err = execAll(ctx, tx, parent, queries.DeleteEgressServers, queries.DeleteEgressHosts)
		w.egress(parent, r)
	}
	return w.err
}

func (w *writer) gateway(parent string, g *contracts.Gateway) {
	for i, s := range g.Servers {
		id, public := w.child("gsrv")
		w.exec(queries.InsertGatewayServer, id, public, parent, i, s.Port, s.Protocol, s.TlsMode, s.TlsSecretName)
		w.hosts(queries.InsertGatewayHost, id, s.Hosts)
	}
}

func (w *writer) virtualService(parent string, v *contracts.VirtualService) {
	w.hosts(queries.InsertVSHost, parent, v.Hosts)
	for i, gateway := range v.GatewayIds {
		w.exec(queries.InsertVSGateway, parent, i, gateway)
	}
	for i, route := range v.Routes {
		id, _ := w.child("rte")
		w.exec(queries.InsertRoute, id, route.ID, parent, i, route.Name)
		for j, m := range route.Matches {
			w.exec(queries.InsertRouteMatch, id, j, m.Kind, m.Key, m.Value)
		}
		for j, d := range route.Destinations {
			w.exec(queries.InsertRouteTarget, id, j, d.Host, d.Port, d.Subset, d.Weight)
		}
	}
}

func (w *writer) destinationRule(parent string, d *contracts.DestinationRule) {
	for i, subset := range d.Subsets {
		id, public := w.child("dsub")
		w.exec(queries.InsertSubset, id, public, parent, i, subset.Name)
		for j, key := range slices.Sorted(maps.Keys(subset.Labels)) {
			w.exec(queries.InsertSubsetLabel, id, j, key, subset.Labels[key])
		}
	}
}

func (w *writer) serviceEntry(parent string, s *contracts.ServiceEntry) {
	w.hosts(queries.InsertSEHost, parent, s.Hosts)
	for i, p := range s.Ports {
		w.exec(queries.InsertSEPort, parent, i, p.Number, p.Name, p.Protocol)
	}
	for i, e := range s.Endpoints {
		w.exec(queries.InsertSEEndpoint, parent, i, e.Address, e.Port)
	}
}

func (w *writer) egress(parent string, e *contracts.EgressGateway) {
	for i, s := range e.Servers {
		w.exec(queries.InsertEgressServer, parent, i, s.Port, s.Protocol)
	}
	w.hosts(queries.InsertEgressHost, parent, e.Hosts)
}

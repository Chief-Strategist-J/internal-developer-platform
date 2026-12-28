/*
ALGORITHM & ARCHITECTURE BLUEPRINT: Routing POSTGRES CHILD READS

  - Rebuilds the ordered aggregate under the caller's tenant transaction.
*/
package adapters

import (
	"context"
	"database/sql"

	"internal-developer-platform/src/features/routing/internal/contracts"
	"internal-developer-platform/src/features/routing/internal/infrastructure/queries"
)

type reader struct {
	ctx context.Context
	tx  *sql.Tx
	err error
}

func (r *reader) each(query, parent string, scan func(*sql.Rows) error) {
	if r.err == nil {
		r.err = each(r.ctx, r.tx, query, scan, parent)
	}
}

func (r *reader) strings(query, parent string) []string {
	out := []string{}
	r.each(query, parent, func(rows *sql.Rows) error {
		var value string
		err := rows.Scan(&value)
		out = append(out, value)
		return err
	})
	return out
}

func readChildren(ctx context.Context, tx *sql.Tx, resource contracts.Resource) error {
	parent, err := rowID(ctx, tx, resource)
	if err != nil {
		return err
	}
	r := &reader{ctx: ctx, tx: tx}
	switch item := resource.(type) {
	case *contracts.Gateway:
		r.gateway(parent, item)
	case *contracts.VirtualService:
		item.Hosts = r.strings(queries.SelectVSHosts, parent)
		item.GatewayIds = r.strings(queries.SelectVSGateways, parent)
		r.routes(parent, item)
	case *contracts.DestinationRule:
		r.destinationRule(parent, item)
	case *contracts.ServiceEntry:
		r.serviceEntry(parent, item)
	case *contracts.EgressGateway:
		r.egress(parent, item)
	}
	return r.err
}

func (r *reader) gateway(parent string, g *contracts.Gateway) {
	serverIDs := []string{}
	r.each(queries.SelectGatewayServers, parent, func(rows *sql.Rows) error {
		var id string
		s := contracts.GatewayServer{}
		err := rows.Scan(&id, &s.Port, &s.Protocol, &s.TlsMode, &s.TlsSecretName)
		serverIDs, g.Servers = append(serverIDs, id), append(g.Servers, s)
		return err
	})
	for i, id := range serverIDs {
		g.Servers[i].Hosts = r.strings(queries.SelectGatewayHosts, id)
	}
}

func (r *reader) routes(parent string, v *contracts.VirtualService) {
	rowIDs := []string{}
	r.each(queries.SelectRoutes, parent, func(rows *sql.Rows) error {
		var id string
		route := contracts.Route{}
		err := rows.Scan(&id, &route.ID, &route.Position, &route.Name)
		rowIDs, v.Routes = append(rowIDs, id), append(v.Routes, route)
		return err
	})
	for i, id := range rowIDs {
		r.route(id, &v.Routes[i])
	}
}

func (r *reader) route(id string, route *contracts.Route) {
	r.each(queries.SelectRouteMatches, id, func(rows *sql.Rows) error {
		m := contracts.RouteMatch{}
		err := rows.Scan(&m.Kind, &m.Key, &m.Value)
		route.Matches = append(route.Matches, m)
		return err
	})
	r.each(queries.SelectRouteTargets, id, func(rows *sql.Rows) error {
		d := contracts.RouteDestination{}
		err := rows.Scan(&d.Host, &d.Port, &d.Subset, &d.Weight)
		route.Destinations = append(route.Destinations, d)
		return err
	})
}

func (r *reader) destinationRule(parent string, d *contracts.DestinationRule) {
	p, o := contracts.ConnectionPolicy{}, contracts.Outlier{}
	if r.err == nil {
		r.err = r.tx.QueryRowContext(r.ctx, queries.SelectDR, parent).Scan(&d.Host, &p.LbAlgorithm, &p.MaxConnections,
			&o.ConsecutiveErrors, &o.IntervalMs, &o.BaseEjectionMs, &o.MaxEjectionPercent)
	}
	if o != (contracts.Outlier{}) {
		p.Outlier = &o
	}
	if p != (contracts.ConnectionPolicy{}) {
		d.TrafficPolicy = &p
	}
	subsetIDs := []string{}
	r.each(queries.SelectSubsets, parent, func(rows *sql.Rows) error {
		var id string
		s := contracts.Subset{Labels: map[string]string{}}
		err := rows.Scan(&id, &s.Name)
		subsetIDs, d.Subsets = append(subsetIDs, id), append(d.Subsets, s)
		return err
	})
	for i, id := range subsetIDs {
		r.labels(id, d.Subsets[i].Labels)
	}
}

func (r *reader) labels(subsetID string, labels map[string]string) {
	r.each(queries.SelectSubsetLabels, subsetID, func(rows *sql.Rows) error {
		var key, value string
		err := rows.Scan(&key, &value)
		labels[key] = value
		return err
	})
}

func (r *reader) serviceEntry(parent string, s *contracts.ServiceEntry) {
	if r.err == nil {
		r.err = r.tx.QueryRowContext(r.ctx, queries.SelectSE, parent).Scan(&s.Location, &s.Resolution)
	}
	s.Hosts = r.strings(queries.SelectSEHosts, parent)
	r.each(queries.SelectSEPorts, parent, func(rows *sql.Rows) error {
		p := contracts.ServicePort{}
		err := rows.Scan(&p.Number, &p.Name, &p.Protocol)
		s.Ports = append(s.Ports, p)
		return err
	})
	r.each(queries.SelectSEEndpoints, parent, func(rows *sql.Rows) error {
		e := contracts.ServiceEndpoint{}
		err := rows.Scan(&e.Address, &e.Port)
		s.Endpoints = append(s.Endpoints, e)
		return err
	})
}

func (r *reader) egress(parent string, e *contracts.EgressGateway) {
	e.Hosts = r.strings(queries.SelectEgressHosts, parent)
	r.each(queries.SelectEgressServers, parent, func(rows *sql.Rows) error {
		s := contracts.EgressServer{}
		err := rows.Scan(&s.Port, &s.Protocol)
		e.Servers = append(e.Servers, s)
		return err
	})
}

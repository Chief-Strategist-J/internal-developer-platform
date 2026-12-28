/*
ALGORITHM & ARCHITECTURE BLUEPRINT: Routing MANIFEST RULES

  - Renders Istio objects through a YAML encoder; the resource is embedded so a rollback restores it exactly.
  - Retries are always written, zero attempts included, so the mesh default never adds a retry layer.
*/
package rules

import (
	"bytes"
	"encoding/json"
	"errors"
	"strconv"
	"strings"

	"sigs.k8s.io/yaml"

	"internal-developer-platform/src/features/routing/internal/contracts"
)

const (
	apiVersion     = "networking.istio.io/v1"
	specAnnotation = "idp.platform/resource"
	documentBreak  = "---\n"
)

type object = map[string]any

type Selectors struct {
	Ingress      string
	Egress       string
	GatewayNames map[string]string
}

func document(kind, name string, resource contracts.Resource, spec object) ([]byte, error) {
	raw, err := json.Marshal(resource)
	if err != nil {
		return nil, err
	}
	return yaml.Marshal(object{
		"apiVersion": apiVersion, "kind": kind,
		"metadata": object{"name": name, "namespace": resource.Base().Namespace, "annotations": object{specAnnotation: string(raw)}},
		"spec":     spec,
	})
}

func Render(resource contracts.Resource, selectors Selectors) ([]byte, error) {
	name := resource.Base().Name
	switch r := resource.(type) {
	case *contracts.Gateway:
		return document("Gateway", name, r, object{"selector": selector(selectors.Ingress), "servers": gatewayServers(r.Servers)})
	case *contracts.VirtualService:
		return document("VirtualService", name, r, virtualServiceSpec(r, selectors.GatewayNames))
	case *contracts.DestinationRule:
		return document("DestinationRule", name, r, destinationRuleSpec(r))
	case *contracts.ServiceEntry:
		return document("ServiceEntry", name, r, serviceEntrySpec(r))
	case *contracts.EgressGateway:
		return document("Gateway", name, r, object{"selector": selector(selectors.Egress), "servers": egressServers(r)})
	case *contracts.AppTrafficPolicy:
		return policyDocuments(r)
	}
	return nil, errors.New("unsupported resource kind")
}

func Restore(manifest, kind string) (contracts.Resource, bool, error) {
	first, _, _ := bytes.Cut([]byte(manifest), []byte(documentBreak))
	var doc struct {
		Metadata struct {
			Annotations map[string]string `json:"annotations"`
		} `json:"metadata"`
	}
	if manifest == "" {
		return nil, false, nil
	}
	if err := yaml.Unmarshal(first, &doc); err != nil {
		return nil, false, err
	}
	resource := contracts.NewResource(kind)
	err := json.Unmarshal([]byte(doc.Metadata.Annotations[specAnnotation]), resource)
	return resource, err == nil, err
}

func selector(pair string) object {
	key, value, _ := strings.Cut(pair, "=")
	return object{key: value}
}

func gatewayServers(servers []contracts.GatewayServer) []object {
	out := []object{}
	for i, s := range servers {
		server := object{"port": object{"number": s.Port, "name": portName(s.Protocol, i), "protocol": s.Protocol}, "hosts": s.Hosts}
		if s.TlsMode != "" {
			tls := object{"mode": s.TlsMode}
			if s.TlsSecretName != "" {
				tls["credentialName"] = s.TlsSecretName
			}
			server["tls"] = tls
		}
		out = append(out, server)
	}
	return out
}

func egressServers(e *contracts.EgressGateway) []object {
	out := []object{}
	for i, s := range e.Servers {
		out = append(out, object{"port": object{"number": s.Port, "name": portName(s.Protocol, i), "protocol": s.Protocol}, "hosts": e.Hosts})
	}
	return out
}

func portName(protocol string, index int) string {
	return strings.ToLower(protocol) + "-" + strconv.Itoa(index)
}

func virtualServiceSpec(v *contracts.VirtualService, gateways map[string]string) object {
	routes := []object{}
	for _, r := range v.Routes {
		route := object{"route": destinations(r.Destinations), "retries": object{"attempts": 0}}
		if r.Name != "" {
			route["name"] = r.Name
		}
		if match := matchOf(r.Matches); len(match) > 0 {
			route["match"] = []object{match}
		}
		routes = append(routes, route)
	}
	spec := object{"hosts": v.Hosts, "http": routes}
	if len(v.GatewayIds) > 0 {
		names := []string{}
		for _, id := range v.GatewayIds {
			names = append(names, gateways[id])
		}
		spec["gateways"] = names
	}
	return spec
}

func matchOf(matches []contracts.RouteMatch) object {
	match, headers := object{}, object{}
	for _, m := range matches {
		switch m.Kind {
		case "URI_PREFIX":
			match["uri"] = object{"prefix": m.Value}
		case "HOST":
			match["authority"] = object{"exact": m.Value}
		case "METHOD":
			match["method"] = object{"exact": m.Value}
		case "HEADER":
			headers[strings.ToLower(m.Key)] = object{"exact": m.Value}
		}
	}
	if len(headers) > 0 {
		match["headers"] = headers
	}
	return match
}

func destinations(list []contracts.RouteDestination) []object {
	out := []object{}
	for _, d := range list {
		destination := object{"host": d.Host}
		if d.Subset != "" {
			destination["subset"] = d.Subset
		}
		if d.Port > 0 {
			destination["port"] = object{"number": d.Port}
		}
		out = append(out, object{"destination": destination, "weight": d.Weight})
	}
	return out
}

func duration(ms int) string { return strconv.FormatFloat(float64(ms)/msPerSecond, 'f', -1, 64) + "s" }

const msPerSecond = 1000

func set(target object, key string, value int) {
	if value > 0 {
		target[key] = value
	}
}

func trafficPolicy(algorithm string, pool object, outlier *contracts.Outlier) object {
	policy := object{}
	if algorithm != "" {
		policy["loadBalancer"] = object{"simple": algorithm}
	}
	if len(pool) > 0 {
		policy["connectionPool"] = pool
	}
	if outlier != nil {
		detection := object{}
		set(detection, "consecutive5xxErrors", outlier.ConsecutiveErrors)
		set(detection, "maxEjectionPercent", outlier.MaxEjectionPercent)
		if outlier.IntervalMs > 0 {
			detection["interval"] = duration(outlier.IntervalMs)
		}
		if outlier.BaseEjectionMs > 0 {
			detection["baseEjectionTime"] = duration(outlier.BaseEjectionMs)
		}
		policy["outlierDetection"] = detection
	}
	return policy
}

func connectionPool(maxConnections, pending, perConnection int) object {
	pool, tcp, http := object{}, object{}, object{}
	set(tcp, "maxConnections", maxConnections)
	set(http, "http1MaxPendingRequests", pending)
	set(http, "maxRequestsPerConnection", perConnection)
	if len(tcp) > 0 {
		pool["tcp"] = tcp
	}
	if len(http) > 0 {
		pool["http"] = http
	}
	return pool
}

func destinationRuleSpec(d *contracts.DestinationRule) object {
	spec := object{"host": d.Host}
	subsets := []object{}
	for _, s := range d.Subsets {
		subsets = append(subsets, object{"name": s.Name, "labels": s.Labels})
	}
	if len(subsets) > 0 {
		spec["subsets"] = subsets
	}
	if p := d.TrafficPolicy; p != nil {
		spec["trafficPolicy"] = trafficPolicy(p.LbAlgorithm, connectionPool(p.MaxConnections, 0, 0), p.Outlier)
	}
	return spec
}

func serviceEntrySpec(s *contracts.ServiceEntry) object {
	ports, endpoints := []object{}, []object{}
	for _, p := range s.Ports {
		ports = append(ports, object{"number": p.Number, "name": p.Name, "protocol": p.Protocol})
	}
	for _, e := range s.Endpoints {
		endpoint := object{"address": e.Address}
		if e.Port > 0 && len(s.Ports) > 0 {
			endpoint["ports"] = object{s.Ports[0].Name: e.Port}
		}
		endpoints = append(endpoints, endpoint)
	}
	spec := object{"hosts": s.Hosts, "location": s.Location, "resolution": s.Resolution, "ports": ports}
	if len(endpoints) > 0 {
		spec["endpoints"] = endpoints
	}
	return spec
}

func policyDocuments(p *contracts.AppTrafficPolicy) ([]byte, error) {
	retries := object{"attempts": 0}
	if r := p.Retries; r != nil && r.Attempts > 0 {
		retries = object{"attempts": r.Attempts, "retryOn": strings.Join(r.RetryOn, ",")}
		if r.PerTryTimeoutMs > 0 {
			retries["perTryTimeout"] = duration(r.PerTryTimeoutMs)
		}
	}
	route := object{"route": []object{{"destination": object{"host": p.Host}}}, "retries": retries}
	if p.TimeoutMs > 0 {
		route["timeout"] = duration(p.TimeoutMs)
	}
	service, err := document("VirtualService", p.Name, p, object{"hosts": []string{p.Host}, "http": []object{route}})
	if err != nil {
		return nil, err
	}
	pool, outlier := object{}, (*contracts.Outlier)(nil)
	if c := p.CircuitBreaker; c != nil {
		pool, outlier = connectionPool(c.MaxConnections, c.MaxPendingRequests, c.MaxRequestsPerConnection), c.Outlier
	}
	rule, err := document("DestinationRule", p.Name, p, object{"host": p.Host, "trafficPolicy": trafficPolicy(p.LbAlgorithm, pool, outlier)})
	return append(append(service, documentBreak...), rule...), err
}

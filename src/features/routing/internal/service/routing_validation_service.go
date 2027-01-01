/*
ALGORITHM & ARCHITECTURE BLUEPRINT: Routing VALIDATION SERVICE

  - Static rules first, then the mesh and rollout asks; a missing provider fails closed.
*/
package service

import (
	"context"
	"strings"

	"internal-developer-platform/src/features/routing/internal/contracts"
	"internal-developer-platform/src/features/routing/internal/domain/rules"
	"internal-developer-platform/src/features/routing/internal/infrastructure/ports"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

func serviceRef(scope contracts.Scope, head *contracts.Head, host, subset string) ports.ServiceRef {
	name, rest, _ := strings.Cut(host, ".")
	namespace := head.Namespace
	if rest != "" {
		namespace, _, _ = strings.Cut(rest, ".")
	}
	return ports.ServiceRef{TenantID: scope.TenantID, ClusterID: head.ClusterID, Namespace: namespace, Host: name, Subset: subset}
}

func targets(resource contracts.Resource) (hosts []string, destinations []contracts.RouteDestination) {
	switch r := resource.(type) {
	case *contracts.VirtualService:
		for _, route := range r.Routes {
			destinations = append(destinations, route.Destinations...)
		}
		return r.Hosts, destinations
	case *contracts.DestinationRule:
		return []string{r.Host}, []contracts.RouteDestination{{Host: r.Host}}
	case *contracts.AppTrafficPolicy:
		return []string{r.Host}, []contracts.RouteDestination{{Host: r.Host}}
	}
	return nil, nil
}

func (s *RoutingService) guardRollouts(ctx context.Context, scope contracts.Scope, resource contracts.Resource) error {
	hosts, _ := targets(resource)
	if len(hosts) == 0 {
		return nil
	}
	if s.ports.Rollouts == nil {
		return sharedErrors.NewDownstreamUnavailableError("rollout ownership cannot be checked")
	}
	for _, host := range hosts {
		owned, err := s.ports.Rollouts.HostOwnedByRollout(ctx, serviceRef(scope, resource.Base(), host, ""))
		if err != nil {
			return err
		}
		if owned {
			return sharedErrors.NewConflictError("host " + host + " is owned by an active rollout")
		}
	}
	return nil
}

func (s *RoutingService) guardEndpoints(ctx context.Context, scope contracts.Scope, resource contracts.Resource) error {
	_, destinations := targets(resource)
	if len(destinations) == 0 {
		return nil
	}
	if s.ports.Mesh == nil {
		return sharedErrors.NewDownstreamUnavailableError("mesh service readiness cannot be checked")
	}
	for _, d := range destinations {
		ready, err := s.ports.Mesh.ReadyEndpoints(ctx, serviceRef(scope, resource.Base(), d.Host, d.Subset))
		if err != nil {
			return err
		}
		if ready == 0 {
			return sharedErrors.NewRuleViolationError(contracts.RuleInvalid, "destination "+d.Host+" has no ready endpoints")
		}
	}
	return nil
}

func (s *RoutingService) guardNamespaces(ctx context.Context, scope contracts.Scope, resource contracts.Resource) error {
	if scope.Platform {
		return nil
	}
	if s.ports.Mesh == nil {
		return sharedErrors.NewDownstreamUnavailableError("namespace ownership cannot be checked")
	}
	for _, ref := range namespaceRefs(scope, resource) {
		if err := s.ports.Mesh.NamespaceAccess(ctx, ref); err != nil {
			return err
		}
	}
	return nil
}

func namespaceRefs(scope contracts.Scope, resource contracts.Resource) []ports.ServiceRef {
	head := resource.Base()
	hosts, destinations := targets(resource)
	for _, d := range destinations {
		hosts = append(hosts, d.Host)
	}
	out := []ports.ServiceRef{serviceRef(scope, head, "", "")}
	for _, host := range hosts {
		if strings.HasSuffix(host, ".svc") || strings.Contains(host, ".svc.") {
			out = append(out, serviceRef(scope, head, host, ""))
		}
	}
	return out
}

func (s *RoutingService) check(ctx context.Context, scope contracts.Scope, resource contracts.Resource) error {
	if findings := rules.Validate(resource); len(findings) > 0 {
		return sharedErrors.NewRuleViolationError(contracts.RuleInvalid, findings[0].Field+": "+findings[0].Detail).At(findings[0].Field)
	}
	if err := s.guardNamespaces(ctx, scope, resource); err != nil {
		return err
	}
	if err := s.guardRollouts(ctx, scope, resource); err != nil {
		return err
	}
	return s.guardEndpoints(ctx, scope, resource)
}

func (s *RoutingService) Validate(ctx context.Context, scope contracts.Scope, resource contracts.Resource) contracts.ValidationResult {
	findings := rules.Validate(resource)
	for _, guard := range []func(context.Context, contracts.Scope, contracts.Resource) error{s.guardNamespaces, s.guardRollouts, s.guardEndpoints} {
		if err := guard(ctx, scope, resource); err != nil {
			findings = append(findings, contracts.Finding{Code: contracts.RuleInvalid, Severity: contracts.SeverityError, Detail: err.Error()})
		}
	}
	return contracts.ValidationResult{Valid: len(findings) == 0, Findings: findings}
}

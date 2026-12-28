/*
ALGORITHM & ARCHITECTURE BLUEPRINT: Routing DOMAIN ATTACHMENT SERVICE

  - Attaching a domain adds its host to every server of the gateway through the change flow.
*/
package service

import (
	"context"
	"slices"

	"internal-developer-platform/src/features/routing/internal/contracts"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

type HostAttachment struct {
	Hostname  string
	GatewayID string
	Attach    bool
}

func (s *RoutingService) SetGatewayHost(ctx context.Context, scope contracts.Scope, in HostAttachment) (string, error) {
	gateway, err := s.Get(ctx, query(scope, "", contracts.ResourceKindGateway, in.GatewayID))
	if err != nil {
		return "", err
	}
	accepted, err := s.Mutate(ctx, scope, gateway, func(resource contracts.Resource) error {
		return setHost(resource.(*contracts.Gateway), in)
	})
	return accepted.ChangeID, err
}

func setHost(gateway *contracts.Gateway, in HostAttachment) error {
	changed := false
	for i := range gateway.Servers {
		server := &gateway.Servers[i]
		if slices.Contains(server.Hosts, in.Hostname) == in.Attach {
			continue
		}
		changed = true
		if in.Attach {
			server.Hosts = append(server.Hosts, in.Hostname)
		} else {
			server.Hosts = slices.DeleteFunc(server.Hosts, func(h string) bool { return h == in.Hostname })
		}
	}
	if !changed {
		return sharedErrors.NewConflictError("the gateway hosts already match")
	}
	return nil
}

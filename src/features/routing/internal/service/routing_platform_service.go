/*
ALGORITHM & ARCHITECTURE BLUEPRINT: Routing PLATFORM SETTINGS SERVICE

  - PlatformAdmin owns the lease, egress selector and GitOps hosts; unset values name the field.
*/
package service

import (
	"context"
	"strings"

	"internal-developer-platform/src/features/routing/internal/contracts"
	"internal-developer-platform/src/features/routing/internal/domain/rules"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

func platformOnly(scope contracts.Scope) error {
	if !scope.Platform {
		return sharedErrors.NewForbiddenError("only a PlatformAdmin can use routing platform settings")
	}
	return nil
}

func unset(field string) error {
	return sharedErrors.NewRuleViolationError(contracts.RuleNotConfigured, "set "+field+" in the routing platform settings")
}

func (s *RoutingService) Platform(ctx context.Context, scope contracts.Scope) (contracts.PlatformSettings, error) {
	if err := platformOnly(scope); err != nil {
		return contracts.PlatformSettings{}, err
	}
	return s.ports.Repository.Platform(ctx)
}

func (s *RoutingService) SavePlatform(ctx context.Context, scope contracts.Scope, next contracts.PlatformSettings) (contracts.PlatformSettings, error) {
	if err := platformOnly(scope); err != nil {
		return next, err
	}
	if findings := rules.ValidPlatform(next); len(findings) > 0 {
		return next, sharedErrors.NewValidationError(findings[0].Field + ": " + findings[0].Detail).At(findings[0].Field)
	}
	next.Version++
	return next, s.ports.Repository.SavePlatform(ctx, scope, next)
}

func (s *RoutingService) GitHosts(ctx context.Context, scope contracts.Scope) ([]contracts.GitHost, error) {
	if err := platformOnly(scope); err != nil {
		return nil, err
	}
	return s.ports.Repository.Hosts(ctx)
}

func (s *RoutingService) AddGitHost(ctx context.Context, scope contracts.Scope, raw string) (contracts.GitHostRequest, error) {
	out := contracts.GitHostRequest{Host: strings.ToLower(strings.TrimSpace(raw))}
	if err := platformOnly(scope); err != nil {
		return out, err
	}
	if !rules.ValidGitHost(out.Host) {
		return out, sharedErrors.NewValidationError("host: a bare host name is required").At("host")
	}
	return out, s.ports.Repository.AddHost(ctx, scope, out.Host)
}

func (s *RoutingService) RemoveGitHost(ctx context.Context, scope contracts.Scope, host string) error {
	if err := platformOnly(scope); err != nil {
		return err
	}
	return s.ports.Repository.RemoveHost(ctx, scope, strings.ToLower(host))
}

func (s *RoutingService) allowedHosts(ctx context.Context) ([]string, error) {
	hosts, err := s.ports.Repository.Hosts(ctx)
	out := make([]string, 0, len(hosts))
	for _, host := range hosts {
		out = append(out, host.Host)
	}
	return out, err
}

func (s *RoutingService) applyReady(ctx context.Context) error {
	platform, err := s.ports.Repository.Platform(ctx)
	if err != nil {
		return err
	}
	if platform.ApplyLeaseSeconds == nil {
		return unset("applyLeaseSeconds")
	}
	hosts, err := s.allowedHosts(ctx)
	if err == nil && len(hosts) == 0 {
		return unset("a GitOps allowed host")
	}
	return err
}

/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR BUILD OPTIONS SERVICE (V.3 role 03)

 1. Role:
    - Reports which build modes are usable right now, using the same switches the admission rules use, so the answer cannot disagree with a deploy.
 2. Invariants:
    - Read only; no side effects. Zero inline comments below this header.
*/
package service

import (
	"context"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	"internal-developer-platform/src/infra/observability/instrument"
)

func (s *DeploymentOrchestratorService) BuildOptions(ctx context.Context, tenantID string) contracts.BuildOptions {
	var out contracts.BuildOptions
	_ = instrument.Span(ctx, "deployment-orchestrator.build_options.service", func(ctx context.Context) error {
		out = s.buildOptions(ctx, tenantID)
		return nil
	})
	return out
}

func (s *DeploymentOrchestratorService) buildOptions(ctx context.Context, tenantID string) contracts.BuildOptions {
	out := contracts.BuildOptions{Options: []contracts.BuildOption{s.serverBuildOption(), s.ciBuildOption(ctx, tenantID)}}
	for _, o := range out.Options {
		if o.Available {
			out.DefaultMode = o.Mode
			break
		}
	}
	return out
}

func (s *DeploymentOrchestratorService) serverBuildOption() contracts.BuildOption {
	opt := contracts.BuildOption{Mode: contracts.BuildModeServer}
	switch {
	case !s.build.settings.ServerEnabled:
		opt.Reason = contracts.MsgOptionServerOff
	case s.build.builder == nil:
		opt.Reason = contracts.MsgOptionServerNoBuild
	default:
		opt.Available, opt.Target = true, contracts.BuildTargetPlatform
		if s.build.settings.ServerExecutor == contracts.BuildExecutorHost {
			opt.Target = contracts.BuildTargetLocalHost
		}
	}
	return opt
}

func (s *DeploymentOrchestratorService) ciBuildOption(ctx context.Context, tenantID string) contracts.BuildOption {
	opt := contracts.BuildOption{Mode: contracts.BuildModeCI, Target: contracts.BuildTargetPlatform}
	if s.buildPolicy(ctx, tenantID, contracts.BuildModeCI).CIAllowed {
		opt.Available = true
		return opt
	}
	opt.Reason = contracts.MsgOptionCIOff
	return opt
}

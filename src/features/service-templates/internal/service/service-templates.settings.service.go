/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SERVICE TEMPLATES POLICY SETTINGS SERVICE

  - Actions that need policy load the tenant's saved values once and carry them on the context.
  - Saves need the version read (428 when missing, 412 when stale) and are audited first.
*/
package service

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"k8s.io/apimachinery/pkg/api/resource"

	"internal-developer-platform/src/features/service-templates/internal/contracts"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/kernel"
)

type policyCtxKey struct{}

type SavePolicyInput struct {
	TenantID string
	ActorID  string
	IfMatch  string
	Settings contracts.PolicySettings
}

func (s *ServiceTemplatesService) PolicySettings(ctx context.Context, tenantID string) (contracts.PolicySettingsView, error) {
	view, err := s.deps.Policies.PolicySettings(ctx, tenantID)
	return view, mapPortErr(ctx, err)
}

func (s *ServiceTemplatesService) withPolicy(ctx context.Context, tenantID string) (context.Context, error) {
	view, err := s.PolicySettings(ctx, tenantID)
	if err != nil {
		return ctx, err
	}
	if view.Settings == nil {
		return ctx, instrument.FromExternal(contracts.NewDomainError(contracts.DomainErrRuleViolated, "ST-CFG-00", contracts.MsgPolicyNotConfigured))
	}
	cfg := view.Settings.Config(s.deps.MaxPageLimit)
	if err := cfg.Validate(); err != nil {
		return ctx, instrument.FromExternal(err)
	}
	return context.WithValue(ctx, policyCtxKey{}, cfg), nil
}

func (s *ServiceTemplatesService) pol(ctx context.Context) contracts.ServiceTemplatesPolicyConfig {
	cfg, _ := ctx.Value(policyCtxKey{}).(contracts.ServiceTemplatesPolicyConfig)
	return cfg
}

func (s *ServiceTemplatesService) SavePolicySettings(ctx context.Context, in SavePolicyInput) (contracts.PolicySettingsView, error) {
	current, err := s.PolicySettings(ctx, in.TenantID)
	if err != nil {
		return current, err
	}
	if err := checkPolicyIfMatch(current.Version, in.IfMatch); err != nil {
		return current, err
	}
	if err := validatePolicy(in.Settings, s.deps.MaxPageLimit); err != nil {
		return current, err
	}
	if err := s.deps.Audit.Record(ctx, in.TenantID, in.ActorID, "template_policy_saved", "template_policy", in.TenantID); err != nil {
		return current, instrument.FromExternal(sharedErrors.NewDownstreamUnavailableError(contracts.MsgPolicyAudit))
	}
	version, err := s.deps.Policies.SavePolicySettings(ctx, in.TenantID, in.Settings, current.Version)
	var portErr *kernel.PortError
	if errors.As(err, &portErr) && portErr.Kind == kernel.PortErrorConflict {
		return current, instrument.FromExternal(sharedErrors.NewPreconditionFailedError(contracts.MsgPolicyStale))
	}
	if err != nil {
		return current, mapPortErr(ctx, err)
	}
	return contracts.PolicySettingsView{Configured: true, Version: version, Settings: &in.Settings}, nil
}

func checkPolicyIfMatch(version int64, ifMatch string) error {
	switch tag := strings.Trim(strings.TrimSpace(ifMatch), `"`); {
	case version > 0 && tag == "":
		return instrument.FromExternal(sharedErrors.NewPreconditionRequiredError(contracts.MsgPolicyIfMatch))
	case tag != "" && tag != strconv.FormatInt(version, 10):
		return instrument.FromExternal(sharedErrors.NewPreconditionFailedError(contracts.MsgPolicyStale))
	}
	return nil
}

func validatePolicy(in contracts.PolicySettings, maxPageLimit int) error {
	var domErr *contracts.DomainError
	if err := in.Config(maxPageLimit).Validate(); errors.As(err, &domErr) {
		return instrument.FromExternal(contracts.NewDomainFieldError(domErr.Message, domErr.Fields))
	}
	quantities := map[string]string{
		"defaultCpuRequest": in.DefaultCPURequest, "defaultCpuLimit": in.DefaultCPULimit,
		"defaultMemoryRequest": in.DefaultMemoryRequest, "defaultMemoryLimit": in.DefaultMemoryLimit,
	}
	var bad []contracts.DomainFieldViolation
	for field, value := range quantities {
		if q, err := resource.ParseQuantity(value); err != nil || q.Sign() <= 0 {
			bad = append(bad, contracts.DomainFieldViolation{Pointer: "/" + field, Detail: "must be a Kubernetes resource quantity above zero", RuleID: "ST-CFG-07"})
		}
	}
	if len(bad) > 0 {
		return instrument.FromExternal(contracts.NewDomainFieldError(contracts.MsgPolicyInvalid, bad))
	}
	return nil
}

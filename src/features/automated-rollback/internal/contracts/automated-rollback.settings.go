/*
ALGORITHM & ARCHITECTURE BLUEPRINT: AUTOMATED ROLLBACK TENANT SETTINGS (V.3 role 04, DM-07, API v2.0)

1. Purpose:
   - Defines the per-tenant override layer merged over the ConfigMap platform defaults at read time.
   - One key table drives GET (effective value + source), PATCH/PUT validation and the merge.
2. Invariants:
   - The merged policy is validated by the same RollbackPolicyConfig.Validate path used at startup.
   - Overrides can never loosen past SettingsBounds (platform floors); unset bounds fail closed (503).
   - Zero inline comments below this header.
*/

package contracts

import (
	"fmt"
	"math"
	"sort"
	"time"

	sharederrors "internal-developer-platform/src/shared/errors"
)

type SettingSource string

const (
	SettingSourcePlatform SettingSource = "platform"
	SettingSourceTenant   SettingSource = "tenant"
)

type TenantSettings struct {
	TenantID  string         `json:"-"`
	Overrides map[string]any `json:"overrides"`
	Version   int64          `json:"version"`
	UpdatedBy string         `json:"updatedBy,omitempty"`
	UpdatedAt time.Time      `json:"updatedAt"`
}

type SettingValue struct {
	Value  any           `json:"value"`
	Source SettingSource `json:"source"`
}

type EffectiveSettings struct {
	Settings map[string]SettingValue `json:"settings"`
	Version  int64                   `json:"version"`
}

type UpdateSettingsInput struct {
	TenantID  string
	ActorID   string
	Settings  map[string]any
	Replace   bool
	IfVersion int64
}

type settingSpec struct {
	name   string
	access func(p *RollbackPolicyConfig) any
}

var settingSpecs = []settingSpec{
	{"err_delta", func(p *RollbackPolicyConfig) any { return &p.ErrDelta }},
	{"lat_ratio", func(p *RollbackPolicyConfig) any { return &p.LatRatio }},
	{"min_sample", func(p *RollbackPolicyConfig) any { return &p.MinSample }},
	{"saturation_max", func(p *RollbackPolicyConfig) any { return &p.SaturationMax }},
	{"slo_target", func(p *RollbackPolicyConfig) any { return &p.SLOTarget }},
	{"slo_short_window_seconds", func(p *RollbackPolicyConfig) any { return &p.SLOShortWindow }},
	{"slo_long_window_seconds", func(p *RollbackPolicyConfig) any { return &p.SLOLongWindow }},
	{"slo_fast_burn", func(p *RollbackPolicyConfig) any { return &p.SLOFastBurn }},
	{"slo_slow_burn", func(p *RollbackPolicyConfig) any { return &p.SLOSlowBurn }},
	{"slo_segments", func(p *RollbackPolicyConfig) any { return &p.SLOSegments }},
	{"soak_seconds", func(p *RollbackPolicyConfig) any { return &p.Soak }},
	{"probe_success_threshold", func(p *RollbackPolicyConfig) any { return &p.ProbeThreshold }},
	{"first_deploy_approver_role", func(p *RollbackPolicyConfig) any { return &p.FirstDeployRole }},
	{"first_deploy_approval_timeout_seconds", func(p *RollbackPolicyConfig) any { return &p.FirstDeployWait }},
	{"correlation_window_seconds", func(p *RollbackPolicyConfig) any { return &p.CorrelationWindow }},
	{"correlation_min_services", func(p *RollbackPolicyConfig) any { return &p.CorrelationMin }},
	{"max_per_window", func(p *RollbackPolicyConfig) any { return &p.MaxPerWindow }},
	{"breaker_window_seconds", func(p *RollbackPolicyConfig) any { return &p.BreakerWindow }},
	{"drain_seconds", func(p *RollbackPolicyConfig) any { return &p.DrainDuration }},
	{"quarantine_seconds", func(p *RollbackPolicyConfig) any { return &p.QuarantineTTL }},
	{"git_sync_seconds", func(p *RollbackPolicyConfig) any { return &p.GitSyncWindow }},
	{"inconclusive_max_seconds", func(p *RollbackPolicyConfig) any { return &p.InconclusiveMax }},
	{"abort_scale_down_delay_seconds", func(p *RollbackPolicyConfig) any { return &p.ScaleDownDelay }},
}

func SettingKeys() []string {
	keys := make([]string, 0, len(settingSpecs))
	for _, s := range settingSpecs {
		keys = append(keys, s.name)
	}
	sort.Strings(keys)
	return keys
}

func readSettingValue(ptr any) any {
	switch v := ptr.(type) {
	case *float64:
		return *v
	case *int:
		return *v
	case *string:
		return *v
	case *time.Duration:
		return int(v.Seconds())
	case *[]string:
		return append([]string(nil), *v...)
	}
	return nil
}

func assignSettingValue(ptr, raw any) error {
	switch v := ptr.(type) {
	case *float64:
		f, ok := raw.(float64)
		return assignIf(ok && !math.IsNaN(f) && !math.IsInf(f, 0), "must be a number", func() { *v = f })
	case *int:
		f, ok := raw.(float64)
		return assignIf(ok && f == math.Trunc(f), "must be an integer", func() { *v = int(f) })
	case *string:
		s, ok := raw.(string)
		return assignIf(ok, "must be a string", func() { *v = s })
	case *time.Duration:
		f, ok := raw.(float64)
		return assignIf(ok && f == math.Trunc(f), "must be whole seconds", func() { *v = time.Duration(f) * time.Second })
	case *[]string:
		return assignStringList(v, raw)
	}
	return fmt.Errorf("unsupported setting type")
}

func assignIf(ok bool, detail string, set func()) error {
	if !ok {
		return fmt.Errorf("%s", detail)
	}
	set()
	return nil
}

func assignStringList(dst *[]string, raw any) error {
	items, ok := raw.([]any)
	if !ok {
		return fmt.Errorf("must be an array of strings")
	}
	out := make([]string, 0, len(items))
	for _, it := range items {
		s, isStr := it.(string)
		if !isStr {
			return fmt.Errorf("must be an array of strings")
		}
		out = append(out, s)
	}
	*dst = out
	return nil
}

func ValidateSettingKeys(overrides map[string]any) error {
	known := map[string]settingSpec{}
	for _, s := range settingSpecs {
		known[s.name] = s
	}
	var fields []sharederrors.ProblemFieldError
	for key, raw := range overrides {
		spec, ok := known[key]
		if !ok {
			fields = append(fields, sharederrors.ProblemFieldError{Pointer: "#/settings/" + key, Detail: "unknown setting", Rule: "DC-101"})
			continue
		}
		var probe RollbackPolicyConfig
		if err := assignSettingValue(spec.access(&probe), raw); err != nil {
			fields = append(fields, sharederrors.ProblemFieldError{Pointer: "#/settings/" + key, Detail: err.Error(), Rule: "DC-101"})
		}
	}
	return fieldsError(fields)
}

func fieldsError(fields []sharederrors.ProblemFieldError) error {
	if len(fields) == 0 {
		return nil
	}
	sort.Slice(fields, func(i, j int) bool { return fields[i].Pointer < fields[j].Pointer })
	return sharederrors.NewValidationError("invalid rollback settings", fields...)
}

func ApplyOverrides(base RollbackPolicyConfig, overrides map[string]any) RollbackPolicyConfig {
	out := base
	for _, s := range settingSpecs {
		if raw, ok := overrides[s.name]; ok {
			_ = assignSettingValue(s.access(&out), raw)
		}
	}
	return out
}

func DescribeEffective(base RollbackPolicyConfig, ts *TenantSettings) EffectiveSettings {
	overrides := map[string]any{}
	var version int64
	if ts != nil {
		overrides, version = ts.Overrides, ts.Version
	}
	merged := ApplyOverrides(base, overrides)
	out := EffectiveSettings{Settings: map[string]SettingValue{}, Version: version}
	for _, s := range settingSpecs {
		src := SettingSourcePlatform
		if _, ok := overrides[s.name]; ok {
			src = SettingSourceTenant
		}
		out.Settings[s.name] = SettingValue{Value: readSettingValue(s.access(&merged)), Source: src}
	}
	return out
}

type SettingsBounds struct {
	ErrDeltaMax          float64
	LatRatioMax          float64
	MinSampleMin         int
	SaturationMaxCeiling float64
	SoakMin              time.Duration
	SLOTargetMin         float64
	ProbeThresholdMin    float64
	MaxPerWindowCeiling  int
	DrainMin             time.Duration
	CorrelationMinFloor  int
}

func (b SettingsBounds) Configured() error {
	if b.ErrDeltaMax > 0 && b.LatRatioMax > 0 && b.MinSampleMin > 0 && b.SaturationMaxCeiling > 0 && b.SoakMin > 0 &&
		b.SLOTargetMin > 0 && b.ProbeThresholdMin > 0 && b.MaxPerWindowCeiling > 0 && b.DrainMin > 0 && b.CorrelationMinFloor > 0 {
		return nil
	}
	return sharederrors.NewDownstreamUnavailableError("automated-rollback settings bounds not configured: settings_bounds.*")
}

func (b SettingsBounds) Check(p RollbackPolicyConfig, touched map[string]any) error {
	type bound struct {
		key      string
		breached bool
		detail   string
	}
	checks := []bound{
		{"err_delta", p.ErrDelta > b.ErrDeltaMax, fmt.Sprintf("must be <= %v", b.ErrDeltaMax)},
		{"lat_ratio", p.LatRatio > b.LatRatioMax, fmt.Sprintf("must be <= %v", b.LatRatioMax)},
		{"min_sample", p.MinSample < b.MinSampleMin, fmt.Sprintf("must be >= %d", b.MinSampleMin)},
		{"saturation_max", p.SaturationMax > b.SaturationMaxCeiling, fmt.Sprintf("must be <= %v", b.SaturationMaxCeiling)},
		{"soak_seconds", p.Soak < b.SoakMin, fmt.Sprintf("must be >= %d", int(b.SoakMin.Seconds()))},
		{"slo_target", p.SLOTarget < b.SLOTargetMin, fmt.Sprintf("must be >= %v", b.SLOTargetMin)},
		{"probe_success_threshold", p.ProbeThreshold < b.ProbeThresholdMin, fmt.Sprintf("must be >= %v", b.ProbeThresholdMin)},
		{"max_per_window", p.MaxPerWindow > b.MaxPerWindowCeiling, fmt.Sprintf("must be <= %d", b.MaxPerWindowCeiling)},
		{"drain_seconds", p.DrainDuration < b.DrainMin, fmt.Sprintf("must be >= %d", int(b.DrainMin.Seconds()))},
		{"correlation_min_services", p.CorrelationMin < b.CorrelationMinFloor, fmt.Sprintf("must be >= %d", b.CorrelationMinFloor)},
	}
	var fields []sharederrors.ProblemFieldError
	for _, c := range checks {
		if _, set := touched[c.key]; set && c.breached {
			fields = append(fields, sharederrors.ProblemFieldError{Pointer: "#/settings/" + c.key, Detail: c.detail, Rule: "RB-13"})
		}
	}
	return fieldsError(fields)
}

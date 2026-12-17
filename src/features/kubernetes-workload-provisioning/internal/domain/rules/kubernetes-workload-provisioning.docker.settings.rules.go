/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DOCKER SETTINGS RULES (V.3 role 05)

 1. Role:
    - Resolves the effective per-tenant Docker settings (tenant override over server default) and validates tenant overrides against the server ceilings.
 2. Invariants:
    - Pure functions; only the six tenant-editable keys are resolvable, the allow-lists and engine version never enter this file.
    - Zero inline comments below this header.
*/
package rules

import (
	"regexp"
	"time"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
)

var dockerLabelKeyRe = regexp.MustCompile(contracts.DockerLabelKeyPattern)

func dockerPick[T any](def T, override *T, key string, source map[string]string) T {
	source[key] = contracts.DockerSettingSourceDefault
	if override == nil {
		return def
	}
	source[key] = contracts.DockerSettingSourceTenant
	return *override
}

func DockerResolveSettings(p contracts.DockerParams, o contracts.DockerSettingsOverrides) (contracts.DockerSettingsValues, map[string]string) {
	src := make(map[string]string, 6)
	v := contracts.DockerSettingsValues{
		RequestTimeoutSeconds: dockerPick(int(p.RequestTimeout/time.Second), o.RequestTimeoutSeconds, contracts.DockerSettingRequestTimeout, src),
		PullTimeoutSeconds:    dockerPick(int(p.PullTimeout/time.Second), o.PullTimeoutSeconds, contracts.DockerSettingPullTimeout, src),
		DefaultLogTail:        dockerPick(p.DefaultLogTail, o.DefaultLogTail, contracts.DockerSettingDefaultLogTail, src),
		MaxLogTail:            dockerPick(p.MaxLogTail, o.MaxLogTail, contracts.DockerSettingMaxLogTail, src),
		AppIDLabelKey:         dockerPick(p.AppIDLabelKey, o.AppIDLabelKey, contracts.DockerSettingAppIDLabelKey, src),
		DeploymentIDLabelKey:  dockerPick(p.DeploymentIDLabelKey, o.DeploymentIDLabelKey, contracts.DockerSettingDeploymentIDLabelKey, src),
	}
	return v, src
}

func DockerSettingsViewOf(p contracts.DockerParams, row *contracts.DockerSettingsRow) contracts.DockerSettingsView {
	var o contracts.DockerSettingsOverrides
	var version int64
	if row != nil {
		o, version = row.Overrides, row.Version
	}
	v, src := DockerResolveSettings(p, o)
	return contracts.DockerSettingsView{
		Settings: v, Source: src, Version: version,
		Ceilings: contracts.DockerSettingsCeilings{
			RequestTimeoutSecondsMax: p.RequestTimeoutMaxSec, PullTimeoutSecondsMax: p.PullTimeoutMaxSec, MaxLogTailCeiling: p.MaxLogTailCeiling,
		},
		ServerOnly: contracts.DockerServerOnlySettings{EngineAPIVersion: p.EngineAPIVersion, MaxResponseBytes: p.MaxResponseBytes},
	}
}

func dockerCheckRange(value *int, field string, max int) error {
	if value != nil && (*value < 1 || *value > max) {
		return dockerInvalid("%s must be between 1 and %d", field, max)
	}
	return nil
}

func dockerCheckLabelKey(value *string, field string) error {
	if value != nil && (len(*value) > contracts.DockerLabelKeyMaxLen || !dockerLabelKeyRe.MatchString(*value)) {
		return dockerInvalid("%s must be a lowercase reverse-DNS style label key of at most %d characters", field, contracts.DockerLabelKeyMaxLen)
	}
	return nil
}

func DockerValidateSettings(o contracts.DockerSettingsOverrides, p contracts.DockerParams) error {
	for _, err := range []error{
		dockerCheckRange(o.RequestTimeoutSeconds, contracts.DockerSettingRequestTimeout, p.RequestTimeoutMaxSec),
		dockerCheckRange(o.PullTimeoutSeconds, contracts.DockerSettingPullTimeout, p.PullTimeoutMaxSec),
		dockerCheckRange(o.DefaultLogTail, contracts.DockerSettingDefaultLogTail, p.MaxLogTailCeiling),
		dockerCheckRange(o.MaxLogTail, contracts.DockerSettingMaxLogTail, p.MaxLogTailCeiling),
		dockerCheckLabelKey(o.AppIDLabelKey, contracts.DockerSettingAppIDLabelKey),
		dockerCheckLabelKey(o.DeploymentIDLabelKey, contracts.DockerSettingDeploymentIDLabelKey),
	} {
		if err != nil {
			return err
		}
	}
	v, _ := DockerResolveSettings(p, o)
	if v.DefaultLogTail > v.MaxLogTail {
		return dockerInvalid("%s must not exceed %s", contracts.DockerSettingDefaultLogTail, contracts.DockerSettingMaxLogTail)
	}
	if v.AppIDLabelKey == v.DeploymentIDLabelKey {
		return dockerInvalid("%s and %s must differ", contracts.DockerSettingAppIDLabelKey, contracts.DockerSettingDeploymentIDLabelKey)
	}
	return nil
}

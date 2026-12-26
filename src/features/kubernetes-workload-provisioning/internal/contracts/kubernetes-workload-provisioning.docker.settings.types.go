/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DOCKER SETTINGS CONTRACTS (V.3 role 04)

 1. Role:
    - Typed DTOs of GET/PUT/DELETE /api/v1/docker/settings: tenant overrides, effective values with their source, server ceilings and server-only values.
    - Field names mirror src/api/contracts/openapi/kubernetes-workload-provisioning/v1/openapi.yaml (DockerSettings schemas).
 2. Invariants:
    - A nil override means the server default applies; engine API version, response bound and the endpoint allow-lists are never tenant-editable and the allow-lists are never returned.
    - Zero inline comments below this header.
*/
package contracts

import "time"

const (
	DockerSettingSourceDefault = "default"
	DockerSettingSourceTenant  = "tenant"

	DockerSettingRequestTimeout       = "requestTimeoutSeconds"
	DockerSettingPullTimeout          = "pullTimeoutSeconds"
	DockerSettingDefaultLogTail       = "defaultLogTail"
	DockerSettingMaxLogTail           = "maxLogTail"
	DockerSettingAppIDLabelKey        = "appIdLabelKey"
	DockerSettingDeploymentIDLabelKey = "deploymentIdLabelKey"

	DockerLabelKeyPattern  = `^[a-z0-9]([a-z0-9._-]*[a-z0-9])?$`
	DockerLabelKeyMaxLen   = 128
	DockerAPIVersionPrefix = "v"

	SpanDockerSettingsGet  = "docker_settings.adapter.store.get"
	SpanDockerSettingsSave = "docker_settings.adapter.store.save"
)

type DockerSettingsValues struct {
	RequestTimeoutSeconds int    `json:"requestTimeoutSeconds"`
	PullTimeoutSeconds    int    `json:"pullTimeoutSeconds"`
	DefaultLogTail        int    `json:"defaultLogTail"`
	MaxLogTail            int    `json:"maxLogTail"`
	AppIDLabelKey         string `json:"appIdLabelKey"`
	DeploymentIDLabelKey  string `json:"deploymentIdLabelKey"`
}

func (v DockerSettingsValues) RequestTimeout() time.Duration {
	return time.Duration(v.RequestTimeoutSeconds) * time.Second
}

func (v DockerSettingsValues) PullTimeout() time.Duration {
	return time.Duration(v.PullTimeoutSeconds) * time.Second
}

type DockerSettingsOverrides struct {
	RequestTimeoutSeconds *int    `json:"requestTimeoutSeconds,omitempty"`
	PullTimeoutSeconds    *int    `json:"pullTimeoutSeconds,omitempty"`
	DefaultLogTail        *int    `json:"defaultLogTail,omitempty"`
	MaxLogTail            *int    `json:"maxLogTail,omitempty"`
	AppIDLabelKey         *string `json:"appIdLabelKey,omitempty"`
	DeploymentIDLabelKey  *string `json:"deploymentIdLabelKey,omitempty"`
}

type UpdateDockerSettingsRequest = DockerSettingsOverrides

type DockerSettingsRow struct {
	TenantID  string
	Overrides DockerSettingsOverrides
	Version   int64
	CreatedAt time.Time
	UpdatedAt time.Time
}

type DockerSettingsCeilings struct {
	RequestTimeoutSecondsMax int `json:"requestTimeoutSecondsMax"`
	PullTimeoutSecondsMax    int `json:"pullTimeoutSecondsMax"`
	MaxLogTailCeiling        int `json:"maxLogTailCeiling"`
}

type DockerServerOnlySettings struct {
	EngineAPIVersion string `json:"engineApiVersion"`
	MaxResponseBytes int64  `json:"maxResponseBytes"`
}

type DockerSettingsView struct {
	Settings   DockerSettingsValues     `json:"settings"`
	Source     map[string]string        `json:"source"`
	Ceilings   DockerSettingsCeilings   `json:"ceilings"`
	ServerOnly DockerServerOnlySettings `json:"serverOnly"`
	Version    int64                    `json:"version"`
}

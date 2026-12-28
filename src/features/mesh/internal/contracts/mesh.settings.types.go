/*
ALGORITHM & ARCHITECTURE BLUEPRINT: Mesh SETTINGS TYPES

  - Operator limits stored in the database; nothing is assumed before an admin saves them.
*/
package contracts

const (
	EndpointSettings  = "/api/v1/mesh/settings"
	EventSettingsSet  = "mesh.platform-settings.updated"
	EventVersion      = ".v1"
	AggregateSettings = "platform-settings"
	RuleSettings      = "MESH-SETTINGS"
)

type PlatformSettings struct {
	Configured            bool  `json:"configured"`
	RequestTimeoutSeconds int   `json:"requestTimeoutSeconds"`
	MaxItems              int   `json:"maxItems"`
	DefaultWindowSeconds  int   `json:"defaultWindowSeconds"`
	MaxWindowSeconds      int   `json:"maxWindowSeconds"`
	WindowChoicesMinutes  []int `json:"windowChoicesMinutes"`
	Version               int64 `json:"version"`
}

type SettingsCommand struct {
	RequestTimeoutSeconds int   `json:"requestTimeoutSeconds"`
	MaxItems              int   `json:"maxItems"`
	DefaultWindowSeconds  int   `json:"defaultWindowSeconds"`
	MaxWindowSeconds      int   `json:"maxWindowSeconds"`
	WindowChoicesMinutes  []int `json:"windowChoicesMinutes"`
	Version               int64 `json:"version"`
}

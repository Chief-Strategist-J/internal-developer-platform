/*
ALGORITHM & ARCHITECTURE BLUEPRINT: APP ENVIRONMENT VARIABLES & CONFIG CONTRACTS (V.3 role 06, AP-72)

 1. Role:
    - Closed JSON request/response types for /api/v1/apps/{appId}/environments/{environment}/variables*
    and /config endpoints.
 2. Invariants:
    - Every function <= 28 lines; zero inline comments below this header.
*/
package contracts

import "time"

type EnvActorRef struct {
	Type string `json:"type"`
	ID   string `json:"id"`
}

type EnvResourceRef struct {
	Type string `json:"type"`
	ID   string `json:"id"`
	Href string `json:"href,omitempty"`
}

type EnvVariable struct {
	Key       string       `json:"key"`
	Secret    bool         `json:"secret"`
	Value     string       `json:"value,omitempty"`
	SecretRef string       `json:"secretRef,omitempty"`
	Masked    bool         `json:"masked,omitempty"`
	Source    string       `json:"source,omitempty"`
	UpdatedAt time.Time    `json:"updatedAt"`
	UpdatedBy *EnvActorRef `json:"updatedBy,omitempty"`
}

type EnvVariableInput struct {
	Key       string `json:"key"`
	Secret    bool   `json:"secret,omitempty"`
	Value     string `json:"value,omitempty"`
	SecretRef string `json:"secretRef,omitempty"`
}

type EnvVariableList struct {
	TenantID        string        `json:"tenantId"`
	Environment     string        `json:"environment"`
	Revision        int64         `json:"revision"`
	Variables       []EnvVariable `json:"variables"`
	PendingRedeploy bool          `json:"pendingRedeploy"`
}

type PutEnvVariablesRequest struct {
	Variables []EnvVariableInput `json:"variables"`
}

type SecretGenSpec struct {
	Length   int    `json:"length,omitempty"`
	Alphabet string `json:"alphabet,omitempty"`
}

type RotateSecretsRequest struct {
	Keys     []string       `json:"keys"`
	Generate *SecretGenSpec `json:"generate,omitempty"`
	Redeploy *bool          `json:"redeploy,omitempty"`
}

type EnvRuntimeSpec struct {
	Replicas      int            `json:"replicas"`
	Ports         []any          `json:"ports,omitempty"`
	Resources     map[string]any `json:"resources,omitempty"`
	HealthCheck   map[string]any `json:"healthCheck,omitempty"`
	RestartPolicy string         `json:"restartPolicy,omitempty"`
	Command       []string       `json:"command,omitempty"`
	Args          []string       `json:"args,omitempty"`
}

type EnvironmentConfig struct {
	TenantID              string          `json:"tenantId"`
	Environment           string          `json:"environment"`
	Revision              int64           `json:"revision"`
	Runtime               *EnvRuntimeSpec `json:"runtime,omitempty"`
	RequiresApproval      bool            `json:"requiresApproval,omitempty"`
	AutoRollbackOnFailure bool            `json:"autoRollbackOnFailure,omitempty"`
	FeatureFlags          map[string]bool `json:"featureFlags,omitempty"`
	UpdatedAt             time.Time       `json:"updatedAt"`
	UpdatedBy             *EnvActorRef    `json:"updatedBy,omitempty"`
}

type PatchEnvironmentConfigRequest struct {
	Runtime               *EnvRuntimeSpec `json:"runtime,omitempty"`
	RequiresApproval      *bool           `json:"requiresApproval,omitempty"`
	AutoRollbackOnFailure *bool           `json:"autoRollbackOnFailure,omitempty"`
	FeatureFlags          map[string]bool `json:"featureFlags,omitempty"`
}

type AppEnvAsyncOperation struct {
	ID        string         `json:"id"`
	Kind      string         `json:"kind"`
	Status    string         `json:"status"`
	Resource  EnvResourceRef `json:"resource"`
	StatusURL string         `json:"statusUrl"`
	CreatedAt time.Time      `json:"createdAt"`
	UpdatedAt *time.Time     `json:"updatedAt,omitempty"`
}

type AppEnvParams struct {
	MaxVariables          int
	MaxVariableValueBytes int
	ReservedKeyPrefix     string
	MaxFeatureFlags       int
	MaxRotateKeys         int
	SecretGenMinLen       int
	SecretGenMaxLen       int
	SecretGenDefLen       int
	SecretPathPrefix      string
	AsyncOpPrefix         string
}

type AppEnvTarget struct {
	TenantID    string
	ActorID     string
	AppID       string
	Environment string
}

type DeleteEnvVarCmd struct {
	Target  AppEnvTarget
	Key     string
	IfMatch string
}

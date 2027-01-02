/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SERVICE TEMPLATES TENANT POLICY SETTINGS

  - Every value is entered by a tenant admin; nothing is defaulted or seeded.
  - Version 0 means the tenant has saved nothing yet.
*/
package contracts

const (
	RouteServiceTemplatesSettings = "/api/v1/service-templates/settings"
	MsgPolicyNotConfigured        = "service templates are not configured: a tenant admin must save the template policy under Service templates, Template policy"
	MsgPolicyInvalid              = "the template policy is incomplete or invalid"
	MsgPolicyStale                = "the template policy changed; load it again and retry"
	MsgPolicyIfMatch              = "If-Match header is required"
	MsgPolicyAdmin                = "only a tenant admin can change the template policy"
	MsgPolicyAudit                = "the change could not be recorded in the audit trail"
)

type PolicySettings struct {
	RoutineUpgradeSLADays       int      `json:"routineUpgradeSlaDays"`
	SecurityUpgradeSLADays      int      `json:"securityUpgradeSlaDays"`
	MaxServiceNameLength        int      `json:"maxServiceNameLength"`
	MaxParametersCount          int      `json:"maxParametersCount"`
	MaxRenderedFiles            int      `json:"maxRenderedFiles"`
	MaxRenderedTotalBytes       int      `json:"maxRenderedTotalBytes"`
	MaxConflictStreakForOffPath int      `json:"maxConflictStreakForOffPath"`
	DefaultGeneratorVersion     string   `json:"defaultGeneratorVersion"`
	RequiredPolicySHA           string   `json:"requiredPolicySha"`
	AllowedSigningKeyIDs        []string `json:"allowedSigningKeyIds"`
	AllowedUnsafeFeatures       []string `json:"allowedUnsafeFeatures"`
	AllowedRuntimes             []string `json:"allowedRuntimes"`
	DefaultTier                 string   `json:"defaultTier"`
	DefaultReplicas             int      `json:"defaultReplicas"`
	DefaultCPURequest           string   `json:"defaultCpuRequest"`
	DefaultCPULimit             string   `json:"defaultCpuLimit"`
	DefaultMemoryRequest        string   `json:"defaultMemoryRequest"`
	DefaultMemoryLimit          string   `json:"defaultMemoryLimit"`
}

type PolicySettingsView struct {
	Configured bool            `json:"configured"`
	Version    int64           `json:"version"`
	Settings   *PolicySettings `json:"settings"`
}

func (s PolicySettings) Config(maxPageLimit int) ServiceTemplatesPolicyConfig {
	return ServiceTemplatesPolicyConfig{
		RoutineUpgradeSLADays: s.RoutineUpgradeSLADays, SecurityUpgradeSLADays: s.SecurityUpgradeSLADays,
		MaxServiceNameLength: s.MaxServiceNameLength, MaxParametersCount: s.MaxParametersCount,
		MaxRenderedFiles: s.MaxRenderedFiles, MaxRenderedTotalBytes: s.MaxRenderedTotalBytes,
		MaxConflictStreakForOffPath: s.MaxConflictStreakForOffPath, DefaultGeneratorVersion: s.DefaultGeneratorVersion,
		RequiredPolicySHA: s.RequiredPolicySHA, AllowedSigningKeyIDs: s.AllowedSigningKeyIDs,
		AllowedUnsafeFeatures: s.AllowedUnsafeFeatures, AllowedRuntimes: s.AllowedRuntimes,
		DefaultTier: s.DefaultTier, DefaultReplicas: s.DefaultReplicas, MaxPageLimit: maxPageLimit,
		DefaultCPURequest: s.DefaultCPURequest, DefaultCPULimit: s.DefaultCPULimit,
		DefaultMemoryRequest: s.DefaultMemoryRequest, DefaultMemoryLimit: s.DefaultMemoryLimit,
	}
}

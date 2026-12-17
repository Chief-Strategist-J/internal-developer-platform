package config

type CostAllocationConfig struct {
	OperatorTenantID string `yaml:"operator_tenant_id"`
}

type IaCKillSwitchConfig struct {
	Engine    bool `yaml:"engine"`
	Pricing   bool `yaml:"pricing"`
	SCM       bool `yaml:"scm"`
	State     bool `yaml:"state"`
	Publisher bool `yaml:"publisher"`
}

type IaCRunnerConfig struct {
	URL            string `yaml:"url"`
	Token          string `yaml:"token"`
	TimeoutSeconds int    `yaml:"timeout_seconds"`
}

type IaCPlanConfig struct {
	MaxAgeSeconds          int `yaml:"max_age_seconds"`
	ApprovalTimeoutSeconds int `yaml:"approval_timeout_seconds"`
}

type IaCCostConfig struct {
	ChangeThresholdUSD float64  `yaml:"change_threshold_usd"`
	DefaultBudgetUSD   float64  `yaml:"default_budget_usd"`
	WarnRatio          float64  `yaml:"warn_ratio"`
	UnallocatedMax     float64  `yaml:"unallocated_max"`
	BlockWhenExhausted bool     `yaml:"block_when_exhausted"`
	EgressUSDPerGB     float64  `yaml:"egress_usd_per_gb"`
	SpotEnvClasses     []string `yaml:"spot_env_classes"`
}

type IaCApprovalsConfig struct {
	TenantOwnerRole     string `yaml:"tenant_owner_role"`
	BudgetRole          string `yaml:"budget_role"`
	DataOwnerRole       string `yaml:"data_owner_role"`
	SecurityRole        string `yaml:"security_role"`
	SettingsAdminRole   string `yaml:"settings_admin_role"`
	NormalSelfApprove   bool   `yaml:"normal_self_approve"`
	DataApproverMinimum int    `yaml:"data_approver_minimum"`
}

type IaCPolicyConfig struct {
	RequiredTags     []string `yaml:"required_tags"`
	EncryptedTypes   []string `yaml:"encrypted_types"`
	DataTypes        []string `yaml:"data_bearing_types"`
	PrimitiveRoles   []string `yaml:"primitive_roles"`
	AdminPolicies    []string `yaml:"admin_policies"`
	OpenCIDRs        []string `yaml:"open_cidrs"`
	ProtectedInputs  []string `yaml:"protected_inputs"`
	IAMTypes         []string `yaml:"iam_types"`
	WildcardTokens   []string `yaml:"wildcard_tokens"`
	CustomerKeyLabel string   `yaml:"customer_key_label"`
}

type IaCInputConfig struct {
	Name     string   `yaml:"name"`
	Type     string   `yaml:"type"`
	Required bool     `yaml:"required"`
	Enum     []string `yaml:"enum"`
}

type IaCSizeClassConfig struct {
	Name   string             `yaml:"name"`
	Prices map[string]float64 `yaml:"prices_usd_month"`
}

type IaCModuleConfig struct {
	Name         string               `yaml:"name"`
	Version      string               `yaml:"version"`
	Status       string               `yaml:"status"`
	StackKind    string               `yaml:"stack_kind"`
	DataBearing  bool                 `yaml:"data_bearing"`
	Tolerant     bool                 `yaml:"spot_tolerant"`
	Clouds       []string             `yaml:"clouds"`
	AllowedTypes []string             `yaml:"allowed_types"`
	Inputs       []IaCInputConfig     `yaml:"inputs"`
	SizeClasses  []IaCSizeClassConfig `yaml:"size_classes"`
	Engine       string               `yaml:"engine"`
}

type IaCRuntimeConfig struct {
	RunnerIntervalSeconds  int `yaml:"runner_interval_seconds"`
	SweeperIntervalSeconds int `yaml:"sweeper_interval_seconds"`
	BatchSize              int `yaml:"batch_size"`
	PerCloudConcurrency    int `yaml:"per_cloud_concurrency"`
	SSEPollSeconds         int `yaml:"sse_poll_seconds"`
	StepTimeoutSeconds     int `yaml:"step_timeout_seconds"`
	ActiveScanLimit        int `yaml:"active_scan_limit"`
}

type IaCOutboxConfig struct {
	IntervalSeconds  int    `yaml:"interval_seconds"`
	BatchSize        int    `yaml:"batch_size"`
	PublisherURL     string `yaml:"publisher_url"`
	TimeoutSeconds   int    `yaml:"timeout_seconds"`
	PublisherToken   string `yaml:"publisher_token"`
	RetentionSeconds int    `yaml:"retention_seconds"`
}

type IaCIdentityConfig struct {
	RoleTemplate           string `yaml:"role_template"`
	ServiceAccountTemplate string `yaml:"service_account_template"`
	AWSAudience            string `yaml:"aws_audience"`
}

type IaCDriftConfig struct {
	IntervalSeconds    int `yaml:"interval_seconds"`
	SLASeconds         int `yaml:"sla_seconds"`
	SecuritySLASeconds int `yaml:"security_sla_seconds"`
}

type IaCBackendConfig struct {
	Type    string `yaml:"type"`
	Bucket  string `yaml:"bucket"`
	KeyRoot string `yaml:"key_root"`
	KMSKey  string `yaml:"kms_key"`
	Lock    bool   `yaml:"lock"`
}

type IaCConfig struct {
	StateBackends map[string]IaCBackendConfig `yaml:"state_backends"`
	Engine        string                      `yaml:"engine"`
	KillSwitch    IaCKillSwitchConfig         `yaml:"kill_switch"`
	Runner        IaCRunnerConfig             `yaml:"runner"`
	StackRootPath string                      `yaml:"stack_root_path"`
	StackFileName string                      `yaml:"stack_file_name"`
	Plan          IaCPlanConfig               `yaml:"plan"`
	Cost          IaCCostConfig               `yaml:"cost"`
	StateMaxDrop  int                         `yaml:"state_max_drop"`
	AWSSessionMax int                         `yaml:"aws_session_max_seconds"`
	Drift         IaCDriftConfig              `yaml:"drift"`
	LockMaxAge    int                         `yaml:"lock_max_age_seconds"`
	IdleWindow    int                         `yaml:"idle_window_seconds"`
	TTLHours      map[string]int              `yaml:"ttl_hours"`
	EnvClasses    map[string]string           `yaml:"env_classes"`
	Regions       map[string][]string         `yaml:"regions"`
	Flows         []string                    `yaml:"registered_flows"`
	Approvals     IaCApprovalsConfig          `yaml:"approvals"`
	Policy        IaCPolicyConfig             `yaml:"policy"`
	Catalog       []IaCModuleConfig           `yaml:"catalog"`
	Runtime       IaCRuntimeConfig            `yaml:"runtime"`
	Outbox        IaCOutboxConfig             `yaml:"outbox"`
	Identity      IaCIdentityConfig           `yaml:"identity"`
}

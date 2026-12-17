/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INFRASTRUCTURE AS CODE TEST FIXTURES (V.3 role 14)

1. Purpose:
   - Shared policy fixture mirroring the ConfigMap defaults and principals for four roles and two tenants.
2. Invariants:
   - Zero inline comments below this header.
*/

package tests

import (
	"time"

	"internal-developer-platform/src/features/infrastructure-as-code/internal/contracts"
)

const (
	tenantA   = "tenant-a"
	tenantB   = "tenant-b"
	envDev    = "dev"
	envProd   = "prod"
	cloudGCP  = "gcp"
	modDB     = "postgres-database"
	modNet    = "private-network"
	modQueue  = "message-queue"
	modVer    = "1.0.0"
	dbType    = "google_sql_database_instance"
	netType   = "google_compute_network"
	queueType = "google_pubsub_topic"
)

func testPolicy() contracts.Policy {
	sizes := func(prices ...float64) []contracts.SizeClass {
		names := []string{"small", "medium", "large"}
		var out []contracts.SizeClass
		for i, p := range prices {
			out = append(out, contracts.SizeClass{Name: names[i], Prices: map[string]float64{"gcp": p, "aws": p + 5}})
		}
		return out
	}
	inputs := []contracts.InputSpec{
		{Name: "size_class", Type: "string", Required: true, Enum: []string{"small", "medium", "large"}},
		{Name: "justification", Type: "string"}, {Name: "schedule", Type: "string", Enum: []string{"always", "office-hours"}},
		{Name: "peer_cloud", Type: "string"}, {Name: "flow_id", Type: "string"}, {Name: "ha", Type: "bool"}, {Name: "replicas", Type: "int"},
		{Name: "backup_class", Type: "string"},
	}
	return contracts.Policy{
		Catalog: []contracts.Module{
			{Name: modDB, Version: modVer, Status: "ACTIVE", StackKind: "data", DataBearing: true, Clouds: []string{"gcp", "aws"}, AllowedTypes: []string{dbType}, Inputs: inputs, SizeClasses: sizes(25, 90, 300)},
			{Name: modNet, Version: modVer, Status: "ACTIVE", StackKind: "network", Clouds: []string{"gcp", "aws"}, AllowedTypes: []string{netType}, Inputs: inputs, SizeClasses: sizes(10)},
			{Name: modQueue, Version: modVer, Status: "ACTIVE", StackKind: "compute", SpotTolerant: true, Clouds: []string{"gcp"}, AllowedTypes: []string{queueType}, Inputs: inputs, SizeClasses: sizes(2, 20)},
			{Name: "retired", Version: modVer, Status: "DEPRECATED", StackKind: "compute", Clouds: []string{"gcp"}, Inputs: inputs, SizeClasses: sizes(1)},
		},
		EnvClasses: map[string]string{"dev": "nonprod", "prod": "prod", "preview": "preview"},
		Regions:    map[string][]string{"gcp": {"us-central1"}, "aws": {}},
		Flows:      []string{"flow-registered"}, TTLHours: map[string]int{"dev": 168},
		RequiredTags: []string{"owner", "cost-center", "env", "tenant", "request-id"}, EncryptedTypes: []string{dbType},
		DataTypes: []string{dbType}, PrimitiveRoles: []string{"roles/owner"}, AdminPolicies: []string{"AdministratorAccess"},
		OpenCIDRs: []string{"0.0.0.0/0"}, ProtectedInputs: []string{"ha", "backup_class"}, IAMTypes: []string{"google_project_iam_member"},
		WildcardTokens: []string{"*"}, CustomerKeyLabel: "customer-managed",
		TenantOwnerRole: "TenantOwner", BudgetRole: "BudgetApprover", DataOwnerRole: "DataOwner", SecurityRole: "SecurityApprover", SettingsRole: "BudgetApprover",
		NormalSelf: true, DataApprovers: 2, ChangeThreshold: 500, DefaultBudget: 5000, WarnRatio: 0.8, BlockExhausted: true, EgressPerGB: 0.09,
		SpotClasses: []string{"nonprod", "preview"}, PlanMaxAge: 4 * time.Hour, ApprovalTimeout: 24 * time.Hour, LockMaxAge: 2 * time.Hour,
		DriftInterval: 6 * time.Hour, DriftSLA: 7 * 24 * time.Hour, DriftSecuritySLA: 24 * time.Hour, StateMaxDrop: 0, SessionMax: time.Hour, PerCloudLimit: 4,
		RoleTemplate: "tf-{kind}-{envclass}", AccountTemplate: "sa-tf-{cloud}-{kind}-{envclass}", AWSAudience: "sts.amazonaws.com", Engine: "opentofu",
		Backends: map[string]contracts.Backend{"gcp": {Type: "gcs", Bucket: "state-gcp", KeyRoot: "tenants", KMSKey: "cmek", Lock: true}, "aws": {Type: "s3", Bucket: "state-aws", KeyRoot: "tenants", KMSKey: "kms", Lock: true}},
	}
}

func principal(id, tenant string, roles ...string) contracts.Principal {
	return contracts.Principal{ID: id, TenantID: tenant, Roles: roles}
}

var (
	alice   = principal("alice", tenantA, "TenantOwner")
	bob     = principal("bob", tenantA, "BudgetApprover")
	dana    = principal("dana", tenantA, "DataOwner")
	sam     = principal("sam", tenantA, "SecurityApprover")
	mallory = principal("mallory", tenantB, "TenantOwner", "BudgetApprover", "DataOwner", "SecurityApprover")
)

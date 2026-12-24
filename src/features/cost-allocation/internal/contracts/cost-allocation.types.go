/*
ALGORITHM & ARCHITECTURE BLUEPRINT: COST ALLOCATION TYPES & CONTRACTS (V.3 role 04, CA-01..CA-15)

1. Purpose:
   - Declares the value types of the allocation core: billing lines from the export, the request weights and
     ownership mappings used to split them, the versioned rule set, the statement lines produced, and the
     violations raised against the CA invariants.
   - Money is an integer in minor units plus a currency code (Integration Contract I-140); 64-bit integers are
     string-serialized on the wire (I-142); no conversion between currencies exists (D-CURRENCY).
2. Invariants:
   - Strictly typed Go structs; zero untyped containers, interface{} or any; zero floats for money.
   - Every violation carries the CA invariant it enforces; severity states the production handling.
   - Zero inline comments below this header.
*/

package contracts

import "context"

type CostType string

const (
	CostTypeNodeCompute    CostType = "NODE_COMPUTE"
	CostTypeNodeDisk       CostType = "NODE_DISK"
	CostTypeDedicated      CostType = "DEDICATED"
	CostTypeNetwork        CostType = "NETWORK"
	CostTypeLogging        CostType = "LOGGING"
	CostTypeSystemOverhead CostType = "SYSTEM_OVERHEAD"
	CostTypeIdle           CostType = "IDLE"
	CostTypeOther          CostType = "OTHER"
)

type SourceKind string

const (
	SourceKindExport   SourceKind = "EXPORT"
	SourceKindEstimate SourceKind = "ESTIMATE"
)

type LineKind string

const (
	LineKindTenant     LineKind = "TENANT"
	LineKindPlatform   LineKind = "PLATFORM"
	LineKindIdle       LineKind = "IDLE"
	LineKindUnlabelled LineKind = "UNLABELLED"
)

type AllocationBasis string

const AllocationBasisRequests AllocationBasis = "REQUESTS"

type IdleSpread string

const (
	IdleSpreadByRequestShare IdleSpread = "BY_REQUEST_SHARE"
	IdleSpreadPlatform       IdleSpread = "PLATFORM"
)

type StatementState string

const (
	StatementStateDraft       StatementState = "DRAFT"
	StatementStateReconciled  StatementState = "RECONCILED"
	StatementStateProvisional StatementState = "PROVISIONAL"
	StatementStateBlocked     StatementState = "BLOCKED"
	StatementStatePublished   StatementState = "PUBLISHED"
)

type ViolationSeverity string

const (
	ViolationSeverityBlockPublication ViolationSeverity = "BLOCK_PUBLICATION"
	ViolationSeverityPage             ViolationSeverity = "PAGE"
	ViolationSeverityTicket           ViolationSeverity = "TICKET"
)

type BillingLine struct {
	ID           string            `json:"id"`
	UsageMonth   string            `json:"usageMonth"`
	InvoiceMonth string            `json:"invoiceMonth"`
	ProjectID    string            `json:"projectId"`
	CostType     CostType          `json:"costType"`
	Namespace    string            `json:"namespace"`
	Labels       map[string]string `json:"labels"`
	CostMinor    int64             `json:"costMinor,string"`
	CreditsMinor int64             `json:"creditsMinor,string"`
	Currency     string            `json:"currency"`
}

type NamespaceRequests struct {
	Namespace  string `json:"namespace"`
	TenantID   string `json:"tenantId"`
	ServiceID  string `json:"serviceId"`
	CostCenter string `json:"costCenter"`
	Weight     int64  `json:"weight,string"`
}

type ProjectOwner struct {
	ProjectID  string `json:"projectId"`
	TenantID   string `json:"tenantId"`
	CostCenter string `json:"costCenter"`
}

type RuleSet struct {
	Version       string          `json:"version"`
	EffectiveFrom string          `json:"effectiveFrom"`
	Basis         AllocationBasis `json:"basis"`
	IdleSpread    IdleSpread      `json:"idleSpread"`
}

type InvoiceTotal struct {
	InvoiceMonth string `json:"invoiceMonth"`
	NetMinor     int64  `json:"netMinor,string"`
	Currency     string `json:"currency"`
}

type CatalogValues struct {
	Owners      []string `json:"owners"`
	CostCenters []string `json:"costCenters"`
}

type AllocationInput struct {
	RunID              string              `json:"runId"`
	InvoiceMonth       string              `json:"invoiceMonth"`
	Source             SourceKind          `json:"source"`
	Lines              []BillingLine       `json:"lines"`
	Requests           []NamespaceRequests `json:"requests"`
	Projects           []ProjectOwner      `json:"projects"`
	RuleSets           []RuleSet           `json:"ruleSets"`
	Invoice            InvoiceTotal        `json:"invoice"`
	Catalog            CatalogValues       `json:"catalog"`
	PlatformCostCenter string              `json:"platformCostCenter"`
	ExportGapDays      []string            `json:"exportGapDays"`
}

type StatementLine struct {
	Kind          LineKind `json:"kind"`
	TenantID      string   `json:"tenantId"`
	ServiceID     string   `json:"serviceId"`
	CostCenter    string   `json:"costCenter"`
	InvoiceMonth  string   `json:"invoiceMonth"`
	UsageMonth    string   `json:"usageMonth"`
	CostType      CostType `json:"costType"`
	NetMinor      int64    `json:"netMinor,string"`
	Currency      string   `json:"currency"`
	SourceLineIDs []string `json:"sourceLineIds"`
	Cursor        string   `json:"-"`
}

type Violation struct {
	Invariant string            `json:"invariant"`
	Code      string            `json:"code"`
	Severity  ViolationSeverity `json:"severity"`
	Message   string            `json:"message"`
}

type Allocation struct {
	RunID           string          `json:"runId"`
	InvoiceMonth    string          `json:"invoiceMonth"`
	RuleVersion     string          `json:"ruleVersion"`
	State           StatementState  `json:"state"`
	Lines           []StatementLine `json:"lines"`
	AllocatedMinor  int64           `json:"allocatedMinor,string"`
	InvoiceMinor    int64           `json:"invoiceMinor,string"`
	DifferenceMinor int64           `json:"differenceMinor,string"`
	Currency        string          `json:"currency"`
	Violations      []Violation     `json:"violations"`
	InputsHash      string          `json:"inputsHash"`
	ResultHash      string          `json:"resultHash"`
}

type Run struct {
	Input  AllocationInput `json:"input"`
	Result Allocation      `json:"result"`
}

type ReplayReport struct {
	RunID      string `json:"runId"`
	Reproduced bool   `json:"reproduced"`
	StoredHash string `json:"storedHash"`
	ReplayHash string `json:"replayHash"`
}

type CostAllocationServicePort interface {
	RunAllocation(ctx context.Context, input AllocationInput) (Allocation, error)
	ReplayRun(ctx context.Context, runID string) (ReplayReport, error)
	PublishStatement(ctx context.Context, runID string) (Allocation, error)
	GetRun(ctx context.Context, runID string) (Run, error)
	ListPublishedLines(ctx context.Context, tenantID string) ([]StatementLine, error)
}

type Environment string

const (
	EnvironmentProduction Environment = "PRODUCTION"
	EnvironmentNonProd    Environment = "NON_PRODUCTION"
	EnvironmentSandbox    Environment = "SANDBOX"
)

type Approval struct {
	Approver  string `json:"approver"`
	Reference string `json:"reference"`
}

type Budget struct {
	ID                  string      `json:"id"`
	TenantID            string      `json:"tenantId"`
	Environment         Environment `json:"environment"`
	SpendCap            bool        `json:"spendCap"`
	Owner               string      `json:"owner"`
	ThresholdsBasis     []int64     `json:"thresholdsBasis"`
	NotificationChannel string      `json:"notificationChannel"`
	OverrunMinor        int64       `json:"overrunMinor,string"`
	OverrunApproval     Approval    `json:"overrunApproval"`
}

type ExportDataset struct {
	Location        string `json:"location"`
	RetentionLocked bool   `json:"retentionLocked"`
}

type OptimiserActionKind string

const (
	OptimiserActionOpenPullRequest OptimiserActionKind = "OPEN_PULL_REQUEST"
	OptimiserActionDelete          OptimiserActionKind = "DELETE"
)

type OptimiserAction struct {
	Kind        OptimiserActionKind `json:"kind"`
	ResourceID  string              `json:"resourceId"`
	DataBearing bool                `json:"dataBearing"`
}

type RuleChange struct {
	Version       string   `json:"version"`
	EffectiveFrom string   `json:"effectiveFrom"`
	Approval      Approval `json:"approval"`
}

type BillingSnapshot struct {
	InvoiceMonth string        `json:"invoiceMonth"`
	Source       SourceKind    `json:"source"`
	Lines        []BillingLine `json:"lines"`
	GapDays      []string      `json:"gapDays"`
}

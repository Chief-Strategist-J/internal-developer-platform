/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CLOUD COST & BUDGET DOMAIN CONTRACTS (CA-20, I-140)

 1. Role:
    - Strongly typed domain and HTTP transfer contracts matching cost-allocation/v1/openapi.yaml,
    cloud-cost.json, and budget.json schemas (additionalProperties: false).
 2. Invariants:
    - Money values cross the storage boundary in minor integer units (cents) with explicit ISO currency codes
    and serialize as Decimal strings per common.json#/$defs/Money.
    - Zero untyped containers, zero floats for monetary storage, and zero inline comments below header.
*/
package contracts

import "context"

const (
	SpanAPIPrefix       = "cost_allocation.api."
	SpanServicePrefix   = "cost_allocation.service."
	SpanBillingFetch    = "POST aws fetch_cost_records"
	SpanDomainPrefix    = "cost_allocation.domain."
	ExportSourceAWSCUR  = "AWS_COST_AND_USAGE_REPORT"
	ExportSourceGCP     = "GCP_BILLING_EXPORT"
	ExportSourceBoth    = "BOTH"
	GranularityDaily    = "DAILY"
	GranularityMonthly  = "MONTHLY"
	ForecastLinearTrend = "LINEAR_TREND"
	BudgetStatusOK      = "OK"
	BudgetStatusWarning = "WARNING"
	BudgetStatusExceed  = "EXCEEDED"
)

type CloudMoney struct {
	Amount   string `json:"amount"`
	Currency string `json:"currency"`
}

type CostPeriod struct {
	From string `json:"from"`
	To   string `json:"to"`
}

type ProviderCost struct {
	Provider string     `json:"provider"`
	Cost     CloudMoney `json:"cost"`
}

type DataFreshness struct {
	LastBillingExportAt string `json:"lastBillingExportAt"`
	Source              string `json:"source"`
}

type CloudCostOverview struct {
	TenantID            string         `json:"tenantId"`
	Period              CostPeriod     `json:"period"`
	Currency            string         `json:"currency"`
	TotalCost           CloudMoney     `json:"totalCost"`
	PreviousPeriodCost  CloudMoney     `json:"previousPeriodCost"`
	ChangePercent       float64        `json:"changePercent"`
	ByProvider          []ProviderCost `json:"byProvider"`
	ForecastEndOfPeriod *CloudMoney    `json:"forecastEndOfPeriod,omitempty"`
	DataFreshness       DataFreshness  `json:"dataFreshness"`
}

type CloudCostByAccount struct {
	TenantID     string     `json:"tenantId"`
	Provider     string     `json:"provider"`
	AccountID    string     `json:"accountId"`
	ConnectionID string     `json:"connectionId,omitempty"`
	Cost         CloudMoney `json:"cost"`
}

type CloudCostByProject struct {
	TenantID    string     `json:"tenantId"`
	ProjectID   string     `json:"projectId"`
	ProjectName string     `json:"projectName"`
	Cost        CloudMoney `json:"cost"`
}

type CloudCostByResource struct {
	TenantID           string     `json:"tenantId"`
	ResourceID         string     `json:"resourceId,omitempty"`
	ProviderResourceID string     `json:"providerResourceId"`
	ResourceType       string     `json:"resourceType"`
	Provider           string     `json:"provider"`
	ProjectID          string     `json:"projectId,omitempty"`
	Cost               CloudMoney `json:"cost"`
}

type CloudCostByService struct {
	TenantID    string     `json:"tenantId"`
	Provider    string     `json:"provider"`
	ServiceName string     `json:"serviceName"`
	Cost        CloudMoney `json:"cost"`
}

type CloudCostTrendPoint struct {
	PeriodStart string     `json:"periodStart"`
	Cost        CloudMoney `json:"cost"`
}

type CloudCostTrend struct {
	TenantID      string                `json:"tenantId"`
	Period        CostPeriod            `json:"period"`
	Granularity   string                `json:"granularity"`
	Currency      string                `json:"currency"`
	Points        []CloudCostTrendPoint `json:"points"`
	DataFreshness DataFreshness         `json:"dataFreshness"`
}

type CloudCostForecastPoint struct {
	PeriodStart  string     `json:"periodStart"`
	ForecastCost CloudMoney `json:"forecastCost"`
	LowerBound   CloudMoney `json:"lowerBound"`
	UpperBound   CloudMoney `json:"upperBound"`
}

type CloudCostForecast struct {
	TenantID          string                   `json:"tenantId"`
	HorizonDays       int                      `json:"horizonDays"`
	Method            string                   `json:"method"`
	Currency          string                   `json:"currency"`
	ConfidencePercent int                      `json:"confidencePercent"`
	Points            []CloudCostForecastPoint `json:"points"`
	DataFreshness     DataFreshness            `json:"dataFreshness"`
}

type CloudPageEnvelope[T any] struct {
	Items     []T  `json:"items"`
	Truncated bool `json:"truncated"`
	Partial   bool `json:"partial"`
}

type BudgetScope struct {
	Type    string `json:"type"`
	ScopeID string `json:"scopeId,omitempty"`
}

type BudgetThreshold struct {
	Percent int    `json:"percent"`
	Action  string `json:"action"`
}

type BudgetNotificationChannel struct {
	Type   string `json:"type"`
	Target string `json:"target"`
}

type CloudBudget struct {
	TenantID             string                      `json:"tenantId"`
	BudgetID             string                      `json:"budgetId"`
	Name                 string                      `json:"name"`
	Scope                BudgetScope                 `json:"scope"`
	Amount               CloudMoney                  `json:"amount"`
	Period               string                      `json:"period"`
	Thresholds           []BudgetThreshold           `json:"thresholds"`
	NotificationChannels []BudgetNotificationChannel `json:"notificationChannels"`
	Status               string                      `json:"status"`
	CurrentSpend         CloudMoney                  `json:"currentSpend"`
	LastEvaluatedAt      string                      `json:"lastEvaluatedAt,omitempty"`
	Version              int64                       `json:"version"`
	CreatedAt            string                      `json:"createdAt"`
	UpdatedAt            string                      `json:"updatedAt"`
}

type CreateBudgetRequest struct {
	Name                 string                      `json:"name"`
	Scope                BudgetScope                 `json:"scope"`
	Amount               CloudMoney                  `json:"amount"`
	Period               string                      `json:"period"`
	Thresholds           []BudgetThreshold           `json:"thresholds"`
	NotificationChannels []BudgetNotificationChannel `json:"notificationChannels,omitempty"`
}

type UpdateBudgetRequest struct {
	Name                 *string                      `json:"name,omitempty"`
	Amount               *CloudMoney                  `json:"amount,omitempty"`
	Thresholds           *[]BudgetThreshold           `json:"thresholds,omitempty"`
	NotificationChannels *[]BudgetNotificationChannel `json:"notificationChannels,omitempty"`
}

type CloudCostFilter struct {
	From         string
	To           string
	Provider     string
	ProjectID    string
	ResourceType string
	Granularity  string
	HorizonDays  int
}

type CloudCostRecord struct {
	ID                  string
	TenantID            string
	UsageDate           string
	Provider            string
	AccountID           string
	ConnectionID        string
	ProjectID           string
	ProjectName         string
	ResourceID          string
	ProviderResourceID  string
	ResourceType        string
	ServiceName         string
	CostMinor           int64
	Currency            string
	ExportSource        string
	LastBillingExportAt string
}

type BudgetRecord struct {
	TenantID             string
	BudgetID             string
	Name                 string
	Scope                BudgetScope
	AmountMinor          int64
	Currency             string
	Period               string
	Thresholds           []BudgetThreshold
	NotificationChannels []BudgetNotificationChannel
	Status               string
	CurrentSpendMinor    int64
	LastEvaluatedAt      string
	Version              int64
	CreatedAt            string
	UpdatedAt            string
}

type CloudCostServicePort interface {
	GetOverview(ctx context.Context, tenantID string, filter CloudCostFilter) (CloudCostOverview, error)
	ListByAccount(ctx context.Context, tenantID string, filter CloudCostFilter) ([]CloudCostByAccount, error)
	ListByProject(ctx context.Context, tenantID string, filter CloudCostFilter) ([]CloudCostByProject, error)
	ListByResource(ctx context.Context, tenantID string, filter CloudCostFilter) ([]CloudCostByResource, error)
	ListByService(ctx context.Context, tenantID string, filter CloudCostFilter) ([]CloudCostByService, error)
	GetTrend(ctx context.Context, tenantID string, filter CloudCostFilter) (CloudCostTrend, error)
	GetForecast(ctx context.Context, tenantID string, filter CloudCostFilter) (CloudCostForecast, error)
	ListBudgets(ctx context.Context, tenantID, status string) ([]CloudBudget, error)
	CreateBudget(ctx context.Context, tenantID string, req CreateBudgetRequest) (CloudBudget, error)
	UpdateBudget(ctx context.Context, tenantID, budgetID string, expectedVersion int64, req UpdateBudgetRequest) (CloudBudget, error)
	DeleteBudget(ctx context.Context, tenantID, budgetID string, expectedVersion int64) error
}

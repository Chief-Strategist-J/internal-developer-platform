/*
ALGORITHM & ARCHITECTURE BLUEPRINT: OFFBOARDING CONTRACTS (V.3 role 03)

 1. Role:
    - Owned assets per category, handover choices and the offboarding record.
 2. Invariants:
    - A category without an ownership source is reported as not recorded; zero inline comments below header.
*/
package contracts

import "time"

const (
	CategoryApplications  = "applications"
	CategoryInfraProjects = "infraProjects"
	CategorySLOs          = "slos"
	CategoryTemplates     = "templates"
)

var OwnershipCategories = []string{"services", CategoryApplications, CategoryInfraProjects, CategorySLOs, CategoryTemplates,
	"repositories", "servers", "connectors", "secrets", "clusters"}

const (
	OffboardingScheduled     = "SCHEDULED"
	OffboardingRunning       = "RUNNING"
	OffboardingCompleted     = "COMPLETED"
	OffboardingPartialFailed = "PARTIAL_FAILED"
	OffboardingCancelled     = "CANCELLED"

	OffboardingNow = "NOW"
	OffboardingAt  = "SCHEDULED"
)

type OwnedAsset struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type OwnerTransfer struct {
	AssetID string
	From    []string
	To      string
}

type OwnershipCategory struct {
	Key      string       `json:"key"`
	Recorded bool         `json:"recorded"`
	Items    []OwnedAsset `json:"items"`
}

type OffboardingTransfer struct {
	Category   string `json:"category"`
	AssetID    string `json:"assetId"`
	ReceiverID string `json:"receiverId"`
}

type Offboarding struct {
	TenantID     string                `json:"-"`
	ID           string                `json:"id"`
	UserID       string                `json:"userId"`
	Status       string                `json:"status"`
	ExecuteAt    time.Time             `json:"executeAt"`
	Transfers    []OffboardingTransfer `json:"transfers"`
	FailedStep   string                `json:"failedStep,omitempty"`
	Failure      string                `json:"failure,omitempty"`
	CancelReason string                `json:"cancelReason,omitempty"`
	CreatedBy    string                `json:"createdBy"`
	Version      int64                 `json:"version"`
}

type OffboardingRequest struct {
	Mode      string                `json:"mode"`
	ExecuteAt *time.Time            `json:"executeAt,omitempty"`
	Transfers []OffboardingTransfer `json:"transfers"`
}

type OffboardingPreview struct {
	UserID                    string              `json:"userId"`
	DisplayName               string              `json:"displayName"`
	Email                     string              `json:"email"`
	Title                     string              `json:"title"`
	ManagerID                 string              `json:"managerId"`
	Groups                    []string            `json:"groups"`
	Roles                     []string            `json:"roles"`
	ActiveSessions            int                 `json:"activeSessions"`
	IdentityProviderConnected bool                `json:"identityProviderConnected"`
	Categories                []OwnershipCategory `json:"categories"`
	Offboarding               *Offboarding        `json:"offboarding,omitempty"`
}

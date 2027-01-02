package rbac

import "time"

const (
	RequestPending   = "PENDING"
	RequestApproved  = "APPROVED"
	RequestDeclined  = "DECLINED"
	RequestCancelled = "CANCELLED"
	RequestExpired   = "EXPIRED"

	ExtensionRenewed   = "renewed"
	ExtensionRevoked   = "revoked"
	ExtensionTooLong   = "exceeds_max_lifetime"
	ExtensionOwnGrant  = "own_grant"
	ExtensionNotActive = "not_active"
	ExtensionStale     = "skipped_stale"
)

type AccessRequest struct {
	ID              string     `json:"id"`
	RequesterID     string     `json:"requesterId"`
	CurrentRoles    string     `json:"currentRoles"`
	RoleName        RoleName   `json:"roleName"`
	Target          string     `json:"target"`
	Reason          string     `json:"reason"`
	DurationSeconds *int       `json:"durationSeconds"`
	Status          string     `json:"status"`
	DecidedBy       string     `json:"decidedBy"`
	DecidedAt       *time.Time `json:"decidedAt"`
	DecisionReason  string     `json:"decisionReason"`
	ExpiresAt       *time.Time `json:"expiresAt"`
	Version         int64      `json:"version"`
	CreatedAt       time.Time  `json:"createdAt"`
}

type FileAccessRequest struct {
	RoleName        RoleName `json:"roleName"`
	Target          string   `json:"target"`
	Reason          string   `json:"reason"`
	DurationSeconds *int     `json:"durationSeconds"`
}

type DecideAccessRequest struct {
	Reason string `json:"reason"`
}

// AccessSettings are entered by a tenant admin; a nil value is unset and has no default.
type AccessSettings struct {
	RequestExpiryDays    *int  `json:"requestExpiryDays"`
	GuestMaxLifetimeDays *int  `json:"guestMaxLifetimeDays"`
	EndingSoonDays       *int  `json:"endingSoonDays"`
	UndoWindowMinutes    *int  `json:"undoWindowMinutes"`
	Version              int64 `json:"version"`
}

type AccessSummary struct {
	Pending    int            `json:"pending"`
	Approved   int            `json:"approved"`
	Declined   int            `json:"declined"`
	CanApprove bool           `json:"canApprove"`
	Settings   AccessSettings `json:"settings"`
}

type GuestGrant struct {
	ID              string    `json:"id"`
	SubjectID       string    `json:"subjectId"`
	TargetNamespace string    `json:"targetNamespace"`
	Role            string    `json:"role"`
	Status          string    `json:"status"`
	ExpiresAt       time.Time `json:"expiresAt"`
	RevokedBy       string    `json:"revokedBy"`
	CreatedAt       time.Time `json:"createdAt"`
	UpdatedAt       time.Time `json:"updatedAt"`
	Version         int64     `json:"version"`
}

type BulkGrantsRequest struct {
	GrantIDs []string `json:"grantIds"`
	Days     int      `json:"days"`
}

type UndoExtensionRequest struct {
	BatchID string `json:"batchId"`
}

type ExtensionItem struct {
	GrantID      string     `json:"grantId"`
	Outcome      string     `json:"outcome"`
	NewExpiresAt *time.Time `json:"newExpiresAt,omitempty"`
}

type ExtensionResult struct {
	Items       []ExtensionItem `json:"items"`
	Renewed     int             `json:"renewed"`
	StillEnding int             `json:"stillEnding"`
	Revoked     int             `json:"revoked"`
	BatchID     string          `json:"batchId,omitempty"`
	UndoUntil   *time.Time      `json:"undoUntil,omitempty"`
}

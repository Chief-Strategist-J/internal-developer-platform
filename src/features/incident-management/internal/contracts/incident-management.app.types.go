/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INCIDENT MANAGEMENT APP VIEW TYPES (V.3 role 04, AP-72)

 1. Role:
    - Projection DTOs and filter structs for GET /api/v1/apps/{appId}/incidents.
 2. Invariants:
    - Zero inline comments below this header.
*/
package contracts

import "time"

type AppIncident struct {
	TenantID       string     `json:"tenantId"`
	ID             string     `json:"id"`
	AppID          string     `json:"appId"`
	Environment    string     `json:"environment,omitempty"`
	Title          string     `json:"title"`
	Severity       string     `json:"severity"`
	Status         string     `json:"status"`
	OpenedAt       time.Time  `json:"openedAt"`
	AcknowledgedAt *time.Time `json:"acknowledgedAt,omitempty"`
	ResolvedAt     *time.Time `json:"resolvedAt,omitempty"`
	Href           string     `json:"href,omitempty"`
}

type AppIncidentPage struct {
	Items     []AppIncident `json:"items"`
	Truncated bool          `json:"truncated"`
	Partial   bool          `json:"partial"`
}

type AppIncidentQuery struct {
	TenantID string
	AppID    string
	AppName  string
	Status   string
	AfterID  string
	Limit    int
}

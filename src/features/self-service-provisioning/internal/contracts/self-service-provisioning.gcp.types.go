/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SELF-SERVICE PROVISIONING GCP CONNECTION CONTRACTS (V.3 role 04)

 1. Role:
    - Defines the per-tenant GCP connection request and stored record used by real GKE provisioning.
 2. Invariants:
    - The credential exists only on the request; the stored record carries a secrets-management reference.
    - Pure typed structs without IO or comments inside bodies.
*/
package contracts

import "time"

type GCPConnectionRequest struct {
	ProjectID               string `json:"projectId"`
	APIBaseURL              string `json:"apiBaseUrl"`
	Credential              string `json:"credential"`
	PollIntervalSeconds     int    `json:"pollIntervalSeconds"`
	OperationTimeoutSeconds int    `json:"operationTimeoutSeconds"`
}

type GCPConnection struct {
	TenantID                string    `json:"tenantId"`
	ProjectID               string    `json:"projectId"`
	APIBaseURL              string    `json:"apiBaseUrl"`
	CredentialRef           string    `json:"credentialRef"`
	PollIntervalSeconds     int       `json:"pollIntervalSeconds"`
	OperationTimeoutSeconds int       `json:"operationTimeoutSeconds"`
	Version                 int64     `json:"version"`
	CreatedAt               time.Time `json:"createdAt"`
	UpdatedAt               time.Time `json:"updatedAt"`
}

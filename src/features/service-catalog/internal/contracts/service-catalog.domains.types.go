/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SERVICE CATALOG APP DOMAINS & SSL CONTRACTS (V.3 role 06, AP-72)

 1. Role:
    - Closed JSON request DTOs and OpenAPI domain models for /api/v1/apps/{appId}/domains* and SSL endpoints.
 2. Invariants:
    - Every function <= 30 non-blank lines; <= 5 parameters; zero inline comments below this header.
*/
package servicecatalog

import "time"

type DomainVerification struct {
	Method        string     `json:"method"`
	RecordType    string     `json:"recordType"`
	RecordName    string     `json:"recordName"`
	ExpectedValue string     `json:"expectedValue"`
	Status        string     `json:"status"`
	LastCheckedAt *time.Time `json:"lastCheckedAt,omitempty"`
	VerifiedAt    *time.Time `json:"verifiedAt,omitempty"`
}

type Certificate struct {
	TenantID          string     `json:"tenantId"`
	ID                string     `json:"id"`
	DomainID          string     `json:"domainId"`
	Status            string     `json:"status"`
	Issuer            string     `json:"issuer,omitempty"`
	Challenge         string     `json:"challenge,omitempty"`
	SubjectAltNames   []string   `json:"subjectAltNames,omitempty"`
	NotBefore         *time.Time `json:"notBefore,omitempty"`
	NotAfter          *time.Time `json:"notAfter,omitempty"`
	FingerprintSHA256 string     `json:"fingerprintSha256,omitempty"`
	AutoRenew         bool       `json:"autoRenew"`
	LastRenewalAt     *time.Time `json:"lastRenewalAt,omitempty"`
	FailureMessage    string     `json:"failureMessage,omitempty"`
}

type AppDomain struct {
	TenantID        string              `json:"tenantId"`
	ID              string              `json:"id"`
	AppID           string              `json:"appId"`
	Hostname        string              `json:"hostname"`
	Environment     string              `json:"environment"`
	TargetPort      int                 `json:"targetPort"`
	Status          string              `json:"status"`
	Verification    *DomainVerification `json:"verification,omitempty"`
	SSL             *Certificate        `json:"ssl,omitempty"`
	Primary         bool                `json:"primary"`
	RedirectToHTTPS bool                `json:"redirectToHttps,omitempty"`
	Version         int64               `json:"version"`
	CreatedAt       time.Time           `json:"createdAt"`
	UpdatedAt       *time.Time          `json:"updatedAt,omitempty"`
}

type CreateDomainRequest struct {
	Hostname        string `json:"hostname"`
	Environment     string `json:"environment"`
	TargetPort      int    `json:"targetPort"`
	Primary         *bool  `json:"primary,omitempty"`
	RedirectToHTTPS *bool  `json:"redirectToHttps,omitempty"`
}

type UpdateDomainRequest struct {
	TargetPort      *int  `json:"targetPort,omitempty"`
	Primary         *bool `json:"primary,omitempty"`
	RedirectToHTTPS *bool `json:"redirectToHttps,omitempty"`
}

type IssueCertificateRequest struct {
	Issuer               string `json:"issuer"`
	Challenge            string `json:"challenge,omitempty"`
	AutoRenew            *bool  `json:"autoRenew,omitempty"`
	CustomCertificateRef string `json:"customCertificateRef,omitempty"`
}

type RenewCertificateRequest struct {
	Force *bool `json:"force,omitempty"`
}

type DomainResourceRef struct {
	Type string `json:"type"`
	ID   string `json:"id"`
	Href string `json:"href,omitempty"`
}

type DomainAsyncOperation struct {
	ID          string            `json:"id"`
	Kind        string            `json:"kind"`
	Status      string            `json:"status"`
	Resource    DomainResourceRef `json:"resource"`
	StatusURL   string            `json:"statusUrl"`
	CreatedAt   time.Time         `json:"createdAt"`
	UpdatedAt   *time.Time        `json:"updatedAt,omitempty"`
	CompletedAt *time.Time        `json:"completedAt,omitempty"`
}

type AppDomainPage struct {
	Items     []AppDomain `json:"items"`
	Truncated bool        `json:"truncated"`
	Partial   bool        `json:"partial"`
}

type DomainListFilter struct {
	TenantID    string
	AppID       string
	Environment string
	Status      string
	LastID      string
	Limit       int
}

type DomainParams struct {
	DNSRecordPrefix          string
	MaxDomainsPerApp         int
	CertRenewalWindowDays    int
	AsyncOperationPathPrefix string
}

type UpdateDomainInput struct {
	TenantID string
	AppID    string
	DomainID string
	IfMatch  string
	Req      UpdateDomainRequest
}

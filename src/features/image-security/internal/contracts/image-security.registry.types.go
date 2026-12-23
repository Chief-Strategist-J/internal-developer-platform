/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IMAGE SECURITY REGISTRY CONTRACTS (V.3 role 06, AP-72)

 1. Role:
    - Strongly typed domain entities and closed JSON API DTOs for container registries and images.
 2. Invariants:
    - RegistryCredentials is write-only and never embedded in Registry response DTOs.
    - Every function <= 30 non-blank lines; zero inline comments below this header.
*/
package contracts

import "time"

type RegistryType string

const (
	RegistryTypeDockerHub        RegistryType = "DOCKER_HUB"
	RegistryTypeGHCR             RegistryType = "GHCR"
	RegistryTypeECR              RegistryType = "ECR"
	RegistryTypeArtifactRegistry RegistryType = "ARTIFACT_REGISTRY"
	RegistryTypeACR              RegistryType = "ACR"
	RegistryTypeHarbor           RegistryType = "HARBOR"
	RegistryTypeGenericV2        RegistryType = "GENERIC_V2"
)

type RegistryAuthType string

const (
	RegistryAuthAnonymous RegistryAuthType = "ANONYMOUS"
	RegistryAuthBasic     RegistryAuthType = "BASIC"
	RegistryAuthToken     RegistryAuthType = "TOKEN"
	RegistryAuthCloudIAM  RegistryAuthType = "CLOUD_IAM"
)

type RegistryStatus string

const (
	RegistryStatusUnverified RegistryStatus = "UNVERIFIED"
	RegistryStatusVerified   RegistryStatus = "VERIFIED"
	RegistryStatusFailed     RegistryStatus = "FAILED"
	RegistryStatusDisabled   RegistryStatus = "DISABLED"
)

type ImageScanSummaryStatus string

const (
	ImageSummaryNotScanned  ImageScanSummaryStatus = "NOT_SCANNED"
	ImageSummaryPending     ImageScanSummaryStatus = "PENDING"
	ImageSummaryPassed      ImageScanSummaryStatus = "PASSED"
	ImageSummaryFailed      ImageScanSummaryStatus = "FAILED"
	ImageSummaryWaived      ImageScanSummaryStatus = "WAIVED"
	ImageSummaryQuarantined ImageScanSummaryStatus = "QUARANTINED"
)

type RegistryCredentials struct {
	Username string `json:"username,omitempty"`
	Secret   string `json:"secret"`
}

type CreateRegistryRequest struct {
	Name          string               `json:"name"`
	Type          RegistryType         `json:"type"`
	URL           string               `json:"url"`
	Namespace     string               `json:"namespace,omitempty"`
	AuthType      RegistryAuthType     `json:"authType"`
	Credentials   *RegistryCredentials `json:"credentials,omitempty"`
	CredentialRef string               `json:"credentialRef,omitempty"`
	IsDefault     bool                 `json:"isDefault,omitempty"`
}

type UpdateRegistryRequest struct {
	Name          *string              `json:"name,omitempty"`
	URL           *string              `json:"url,omitempty"`
	Namespace     *string              `json:"namespace,omitempty"`
	AuthType      *RegistryAuthType    `json:"authType,omitempty"`
	Credentials   *RegistryCredentials `json:"credentials,omitempty"`
	CredentialRef *string              `json:"credentialRef,omitempty"`
	IsDefault     *bool                `json:"isDefault,omitempty"`
	Disabled      *bool                `json:"disabled,omitempty"`
}

type Registry struct {
	TenantID       string           `json:"tenantId"`
	ID             string           `json:"id"`
	Name           string           `json:"name"`
	Type           RegistryType     `json:"type"`
	URL            string           `json:"url"`
	Namespace      string           `json:"namespace,omitempty"`
	AuthType       RegistryAuthType `json:"authType"`
	CredentialRef  string           `json:"credentialRef,omitempty"`
	HasCredentials bool             `json:"hasCredentials"`
	Status         RegistryStatus   `json:"status"`
	IsDefault      bool             `json:"isDefault"`
	LastTestedAt   *time.Time       `json:"lastTestedAt,omitempty"`
	Version        int64            `json:"version"`
	CreatedAt      time.Time        `json:"createdAt"`
	UpdatedAt      *time.Time       `json:"updatedAt,omitempty"`
}

type RegistryPage struct {
	Items     []Registry `json:"items"`
	Truncated bool       `json:"truncated"`
	Partial   bool       `json:"partial"`
}

type RegistryTestError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type RegistryTestResult struct {
	RegistryID    string             `json:"registryId"`
	Reachable     bool               `json:"reachable"`
	Authenticated bool               `json:"authenticated"`
	LatencyMs     *int64             `json:"latencyMs,omitempty"`
	CheckedAt     time.Time          `json:"checkedAt"`
	Error         *RegistryTestError `json:"error,omitempty"`
}

type ImageScanSummary struct {
	Status    ImageScanSummaryStatus `json:"status"`
	Critical  *int                   `json:"critical,omitempty"`
	High      *int                   `json:"high,omitempty"`
	Medium    *int                   `json:"medium,omitempty"`
	Low       *int                   `json:"low,omitempty"`
	ScannedAt *time.Time             `json:"scannedAt,omitempty"`
}

type RegistryImage struct {
	TenantID     string            `json:"tenantId"`
	ID           string            `json:"id"`
	RegistryID   string            `json:"registryId"`
	Repository   string            `json:"repository"`
	Digest       string            `json:"digest"`
	Tags         []string          `json:"tags"`
	SizeBytes    *int64            `json:"sizeBytes,omitempty"`
	OS           string            `json:"os,omitempty"`
	Architecture string            `json:"architecture,omitempty"`
	PushedAt     *time.Time        `json:"pushedAt,omitempty"`
	AppID        string            `json:"appId,omitempty"`
	BuildID      string            `json:"buildId,omitempty"`
	Signed       *bool             `json:"signed,omitempty"`
	Scan         *ImageScanSummary `json:"scan,omitempty"`
	CreatedAt    time.Time         `json:"createdAt"`
}

type RegistryImagePage struct {
	Items     []RegistryImage `json:"items"`
	Truncated bool            `json:"truncated"`
	Partial   bool            `json:"partial"`
}

type RegistryListFilter struct {
	TenantID string
	Type     string
	LastID   string
	Limit    int
}

type ImageListFilter struct {
	TenantID   string
	RegistryID string
	Repository string
	AppID      string
	Digest     string
	LastID     string
	Limit      int
}

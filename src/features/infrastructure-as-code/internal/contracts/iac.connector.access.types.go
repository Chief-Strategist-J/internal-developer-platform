/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CONNECTOR ACCESS CONTROL VOCABULARY (V.3 role 04)

 1. Role:
    - Allowed HTTP hosts managed by platform administrators, the approval request, and the field limits shared by rules and schemas.
*/
package contracts

import "time"

const (
	ConnectionNameMin   = 3
	ConnectionNameMax   = 64
	ConnectorURLMax     = 512
	ConnectorHostMax    = 253
	ConnectorApprovals  = 200
	ConnectorHostsLimit = 500

	PathConnectionApprovals      = "/api/v1/cloud-connection-approvals"
	PathCloudConnectionApprove   = "/api/v1/cloud-connections/{connectionId}/approve"
	PathCloudConnectorHosts      = "/api/v1/cloud-connector-hosts"
	PathCloudConnectorHostByName = "/api/v1/cloud-connector-hosts/{host}"
)

type AllowedHost struct {
	Host      string    `json:"host"`
	CreatedBy string    `json:"createdBy"`
	CreatedAt time.Time `json:"createdAt"`
}

type AllowedHostRequest struct {
	Host string `json:"host"`
}

type CloudSession struct {
	Provider        string `json:"provider"`
	ProjectID       string `json:"projectId"`
	DefaultRegion   string `json:"-"`
	SessionToken    string `json:"-"`
	AccessKeyID     string `json:"-"`
	SecretAccessKey string `json:"-"`
}

func (c CloudSession) String() string {
	return "CloudSession(" + c.Provider + " " + c.ProjectID + " credentials redacted)"
}

func (c CloudSession) GoString() string { return c.String() }

type ApproveConnectionRequest struct {
	TenantID string `json:"tenantId"`
}

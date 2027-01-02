/*
ALGORITHM & ARCHITECTURE BLUEPRINT: STATUS PAGE TYPES (V.3 role 07, BR-STS-01..04)

 1. Role:
    - Status pages, their private share links and the view a reader gets.
 2. Invariants:
    - The view carries aliases only; the admin browser makes the link token and only its hash is stored, so no response ever holds it. Zero inline comments below this header.
*/
package contracts

import "time"

const (
	RouteStatusPages     = "/api/v1/observability/status-pages"
	RouteStatusPage      = RouteStatusPages + "/{id}"
	RouteStatusPageView  = RouteStatusPage + "/view"
	RouteStatusPageLinks = RouteStatusPage + "/links"
	RouteStatusPageLink  = RouteStatusPageLinks + "/{linkId}"
	RouteSharedStatus    = "/api/v1/observability/shared-status"
	HeaderShareToken     = "X-Share-Token"

	KindStatusPage = "status_page"
	KindShareLink  = "status_page_share_link"

	PagePublicIDPrefix = "osp_"
	LinkPublicIDPrefix = "osl_"

	MsgPageInvalid   = "a status page needs a name and components with a service name and a unique public alias"
	MsgPageLimit     = "the status page limit is reached"
	MsgPageAdminOnly = "only a tenant admin manages status pages"
	MsgLinkExpiry    = "expiresAt must be in the future"
	MsgLinkToken     = "token must be 32 random bytes in unpadded base64url"
	MsgLinkInvalid   = "this link is not valid; ask for a new one"
)

type StatusComponent struct {
	ServiceName string `json:"serviceName"`
	Alias       string `json:"alias"`
}

type StatusPageSpec struct {
	Name       string            `json:"name"`
	Components []StatusComponent `json:"components"`
}

type StatusPage struct {
	ID string `json:"id"`
	StatusPageSpec
	Version int64 `json:"version"`
}

type ShareLinkSpec struct {
	ExpiresAt time.Time `json:"expiresAt"`
	Token     string    `json:"token"`
}

type LinkQuery struct {
	TenantID, PageID, AfterID string
	Limit                     int
}

type ShareLink struct {
	ID        string     `json:"id"`
	PageID    string     `json:"pageId"`
	ExpiresAt time.Time  `json:"expiresAt"`
	RevokedAt *time.Time `json:"revokedAt"`
	CreatedAt time.Time  `json:"createdAt"`
}

type PublicDay struct {
	Date   string `json:"date"`
	Status string `json:"status"`
}

type PublicComponent struct {
	Alias         string      `json:"alias"`
	State         string      `json:"state"`
	UptimePercent *float64    `json:"uptimePercent"`
	Days          []PublicDay `json:"days"`
}

type StatusView struct {
	AsOf       time.Time         `json:"asOf"`
	Name       string            `json:"name"`
	Components []PublicComponent `json:"components"`
}

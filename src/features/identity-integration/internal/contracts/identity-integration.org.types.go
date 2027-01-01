/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ORGANISATION CONTRACTS (V.3 role 03)

 1. Role:
    - Keycloak admin connection, member invite and directory profile models.
 2. Invariants:
    - The client secret is write only; zero inline comments below header.
*/
package contracts

import "time"

type AdminConnection struct {
	BaseURL             string `json:"baseUrl"`
	Realm               string `json:"realm"`
	ClientID            string `json:"clientId"`
	InviteLifetimeHours *int   `json:"inviteLifetimeHours"`
	Configured          bool   `json:"configured"`
	Version             int64  `json:"version"`
	SecretRef           string `json:"-"`
}

type AdminConnectionInput struct {
	BaseURL             string `json:"baseUrl"`
	Realm               string `json:"realm"`
	ClientID            string `json:"clientId"`
	ClientSecret        string `json:"clientSecret"`
	InviteLifetimeHours *int   `json:"inviteLifetimeHours"`
	Version             int64  `json:"version"`
}

type AdminGroup struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Path string `json:"path"`
}

type Invite struct {
	ID            string     `json:"id"`
	TenantID      string     `json:"-"`
	Email         string     `json:"email"`
	Role          string     `json:"role"`
	IDPUserID     string     `json:"-"`
	InvitedBy     string     `json:"invitedBy"`
	InvitedByName string     `json:"invitedByName"`
	InvitedAt     time.Time  `json:"invitedAt"`
	SentAt        time.Time  `json:"sentAt"`
	ExpiresAt     *time.Time `json:"expiresAt,omitempty"`
	Version       int64      `json:"version"`
}

type MemberProfile struct {
	Title     string `json:"title"`
	Team      string `json:"team"`
	ManagerID string `json:"managerId"`
	Location  string `json:"location"`
	Timezone  string `json:"timezone"`
	JoinedOn  string `json:"joinedOn"`
	Version   int64  `json:"version"`
}

type OrgPerson struct {
	ID             string        `json:"id"`
	Email          string        `json:"email"`
	DisplayName    string        `json:"displayName"`
	Roles          []string      `json:"roles"`
	PhotoUpdatedAt *time.Time    `json:"photoUpdatedAt,omitempty"`
	Self           bool          `json:"self"`
	Profile        MemberProfile `json:"profile"`
}

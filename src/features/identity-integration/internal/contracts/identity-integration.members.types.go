/*
ALGORITHM & ARCHITECTURE BLUEPRINT: MEMBER DIRECTORY CONTRACTS (V.3 role 03)

 1. Role:
    - Member list, summary, tenant member settings and profile photo models.
 2. Invariants:
    - Settings stay nil until an admin sets them; zero inline comments below header.
*/
package contracts

import "time"

var PhotoContentTypes = []string{"image/png", "image/jpeg", "image/webp"}

type Member struct {
	ID             string     `json:"id"`
	Subject        string     `json:"subject"`
	Email          string     `json:"email"`
	DisplayName    string     `json:"displayName"`
	Status         UserStatus `json:"status"`
	Roles          []string   `json:"roles"`
	Version        int64      `json:"version"`
	LastActiveAt   *time.Time `json:"lastActiveAt,omitempty"`
	PhotoUpdatedAt *time.Time `json:"photoUpdatedAt,omitempty"`
	Self           bool       `json:"self"`
}

type MemberFilter struct {
	TenantID  string
	Principal string
	Status    string
	Role      string
	Search    string
	Cursor    string
	Limit     int
}

type RoleCount struct {
	Role  string `json:"role"`
	Count int    `json:"count"`
}

type MemberSettings struct {
	SeatLimit     *int   `json:"seatLimit"`
	MaxPhotoBytes *int64 `json:"maxPhotoBytes"`
	Version       int64  `json:"version"`
}

type MemberSummary struct {
	Total     int            `json:"total"`
	Active    int            `json:"active"`
	Pending   int            `json:"pending"`
	Suspended int            `json:"suspended"`
	Invited   int            `json:"invited"`
	Roles     []RoleCount    `json:"roles"`
	Settings  MemberSettings `json:"settings"`
}

type MemberPhoto struct {
	ContentType string
	Data        []byte
}

type DirectoryEntry struct {
	UserID      string `json:"userId"`
	Subject     string `json:"subject"`
	DisplayName string `json:"displayName"`
	Active      bool   `json:"active"`
	HasPhoto    bool   `json:"hasPhoto"`
}

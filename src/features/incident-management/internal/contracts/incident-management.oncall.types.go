/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ON-CALL TYPES (V.3 role 07, BR-ONC-01..05)

 1. Role:
    - Tenant on-call provider, native shifts and the current on-call answer.
 2. Invariants:
    - Unknown is null; the PagerDuty token is write-only and only its secret reference is stored. Zero inline comments below this header.
*/
package contracts

import (
	"context"
	"net/url"
	"strings"
	"time"

	"internal-developer-platform/src/shared/constants"
	"internal-developer-platform/src/shared/kernel"
)

const (
	OncallPagerDuty = "PAGERDUTY_SYNC"
	OncallNative    = "NATIVE"

	ShiftPrimary   = "primary"
	ShiftSecondary = "secondary"
	ShiftLead      = "lead"

	AggregateOncallSettings    = "oncall_settings"
	AggregateOncallShift       = "oncall_shift"
	EventOncallSettingsChanged = "incident-management.oncall_settings.changed.v1"
	EventOncallShiftChanged    = "incident-management.oncall_shift.changed.v1"
	SpanPagerDutyRead          = "GET pagerduty oncalls"
	SpanPagerDutyIncidents     = "GET pagerduty incidents"

	quietLayout         = "15:04"
	pagerDutyHostSuffix = ".pagerduty.com"

	ShiftAuditTarget       = "oncall_shift"
	VerbOncallShiftRemoved = "oncall_shift_removed"
)

type OncallSettings struct {
	TenantID              string
	Provider              string
	QuietStart            string
	QuietEnd              string
	TimeZone              string
	SecondaryDelayMinutes *int
	PagerDutyPolicyID     string
	PagerDutyTokenRef     string
	PagerDutyAPIURL       string
	Version               int
}

type SaveOncallSettings struct {
	Provider              string `json:"provider"`
	QuietStart            string `json:"quietStart"`
	QuietEnd              string `json:"quietEnd"`
	TimeZone              string `json:"timeZone"`
	SecondaryDelayMinutes *int   `json:"secondaryDelayMinutes"`
	PagerDutyPolicyID     string `json:"pagerDutyPolicyId"`
	PagerDutyToken        string `json:"pagerDutyToken"`
	PagerDutyAPIURL       string `json:"pagerDutyApiUrl"`
}

type OncallShift struct {
	ID       string    `json:"shiftId"`
	TenantID string    `json:"-"`
	UserID   string    `json:"userId"`
	Role     string    `json:"role"`
	StartsAt time.Time `json:"startsAt"`
	EndsAt   time.Time `json:"endsAt"`
}

type NewOncallShift struct {
	UserID   string    `json:"userId"`
	Role     string    `json:"role"`
	StartsAt time.Time `json:"startsAt"`
	EndsAt   time.Time `json:"endsAt"`
}

type Responder struct {
	UserID string     `json:"userId,omitempty"`
	Name   string     `json:"name,omitempty"`
	Until  *time.Time `json:"until"`
}

type OncallRoster struct {
	Primary               *Responder
	Secondary             *Responder
	Lead                  *Responder
	SecondaryDelayMinutes *int
	NextShiftStart        *time.Time
}

type PagerDutyAccount struct {
	APIURL   string
	Token    string
	PolicyID string
}

type PageStats struct {
	Total int
	Night int
}

type PageStatsQuery struct {
	TenantID   string
	Since      time.Time
	QuietStart string
	QuietEnd   string
	TimeZone   string
}

type OncallNow struct {
	AsOf                  time.Time  `json:"asOf"`
	Configured            bool       `json:"configured"`
	Provider              string     `json:"provider,omitempty"`
	Covered               bool       `json:"covered"`
	Primary               *Responder `json:"primary"`
	Secondary             *Responder `json:"secondary"`
	SecondaryDelayMinutes *int       `json:"secondaryDelayMinutes"`
	NextShiftStart        *time.Time `json:"nextShiftStart"`
	EscalationLead        *Responder `json:"escalationLead"`
	PagesLast7Days        *int       `json:"pagesLast7Days"`
	PagesAtNight          *int       `json:"pagesAtNight"`
	QuietStart            string     `json:"quietStart,omitempty"`
	QuietEnd              string     `json:"quietEnd,omitempty"`
	TimeZone              string     `json:"timeZone,omitempty"`
}

type AuditRecorder interface {
	Record(ctx context.Context, tenantID, actorID, verb, targetType, targetID string) error
}

type MemberLookup interface {
	IsActiveMember(ctx context.Context, tenantID, subject string) (bool, error)
}

type OncallSecrets interface {
	Store(ctx context.Context, tenantID, name, token string) (string, error)
	Reveal(ctx context.Context, tenantID, ref string) (string, error)
	Revoke(ctx context.Context, tenantID, ref string) error
}

func PageStatsSince(now time.Time) time.Time {
	return now.Add(-constants.OncallPageStatsHours * time.Hour)
}

func validClock(value string) bool {
	_, err := time.Parse(quietLayout, value)
	return err == nil
}

// The token is sent to this address, so only PagerDuty's own hosts are accepted; empty means the platform's address.
func validPagerDutyURL(raw string) bool {
	if raw = strings.TrimSpace(raw); raw == "" {
		return true
	}
	u, err := url.Parse(raw)
	return err == nil && len(raw) <= MaxIDLength && u.Scheme == "https" && u.User == nil && u.Port() == "" &&
		strings.HasSuffix(u.Hostname(), pagerDutyHostSuffix) && strings.Trim(u.Path, "/") == "" && u.RawQuery == "" && u.Fragment == ""
}

func NightPage(at time.Time, loc *time.Location, quietStart, quietEnd string) bool {
	clock := at.In(loc).Format(quietLayout)
	if quietStart < quietEnd {
		return clock >= quietStart && clock < quietEnd
	}
	return clock >= quietStart || clock < quietEnd
}

func CountNightPages(s OncallSettings, pages []time.Time) (night int, err error) {
	loc, err := time.LoadLocation(s.TimeZone)
	if err != nil {
		return 0, err
	}
	for _, at := range pages {
		if NightPage(at, loc, s.QuietStart, s.QuietEnd) {
			night++
		}
	}
	return night, nil
}

func InvalidOncallField(in SaveOncallSettings) string {
	switch {
	case in.Provider != OncallPagerDuty && in.Provider != OncallNative:
		return "provider"
	case !validClock(in.QuietStart):
		return "quietStart"
	case !validClock(in.QuietEnd) || in.QuietEnd == in.QuietStart:
		return "quietEnd"
	case in.TimeZone == "" || in.TimeZone == "Local" || len(in.TimeZone) > MaxIDLength:
		return "timeZone"
	case in.SecondaryDelayMinutes != nil && *in.SecondaryDelayMinutes < 1:
		return "secondaryDelayMinutes"
	case in.Provider == OncallPagerDuty && (strings.TrimSpace(in.PagerDutyPolicyID) == "" || len(in.PagerDutyPolicyID) > MaxIDLength):
		return "pagerDutyPolicyId"
	case in.Provider == OncallPagerDuty && !validPagerDutyURL(in.PagerDutyAPIURL):
		return "pagerDutyApiUrl"
	}
	if _, err := time.LoadLocation(in.TimeZone); err != nil {
		return "timeZone"
	}
	return ""
}

func InvalidShiftField(in NewOncallShift) string {
	switch {
	case strings.TrimSpace(in.UserID) == "" || len(in.UserID) > MaxIDLength:
		return "userId"
	case in.Role != ShiftPrimary && in.Role != ShiftSecondary && in.Role != ShiftLead:
		return "role"
	case in.StartsAt.IsZero():
		return "startsAt"
	case !in.EndsAt.After(in.StartsAt):
		return "endsAt"
	}
	return ""
}

func NativeRoster(shifts []OncallShift, now time.Time) (out OncallRoster) {
	for _, s := range shifts {
		if s.StartsAt.After(now) {
			if s.Role == ShiftPrimary && (out.NextShiftStart == nil || s.StartsAt.Before(*out.NextShiftStart)) {
				start := s.StartsAt
				out.NextShiftStart = &start
			}
			continue
		}
		until := s.EndsAt
		current := &Responder{UserID: s.UserID, Until: &until}
		slot := map[string]**Responder{ShiftPrimary: &out.Primary, ShiftSecondary: &out.Secondary, ShiftLead: &out.Lead}[s.Role]
		if s.EndsAt.After(now) && slot != nil && *slot == nil {
			*slot = current
		}
	}
	return out
}

type FieldError struct{ Field string }

func (e *FieldError) Error() string { return e.Field + " is not valid" }

func (e *FieldError) Unwrap() error { return ErrInvalid }

var (
	ErrUnknownMember       = domainError("INCIDENT_UNKNOWN_MEMBER", kernel.PortErrorInvalid, "user is not an active member of this tenant")
	ErrDirectoryMissing    = domainError("INCIDENT_DIRECTORY_UNAVAILABLE", kernel.PortErrorUnavailable, "member directory is not available")
	ErrSecretsMissing      = domainError("INCIDENT_SECRETS_UNAVAILABLE", kernel.PortErrorUnavailable, "secret storage is not available")
	ErrAuditMissing        = domainError("INCIDENT_AUDIT_UNAVAILABLE", kernel.PortErrorUnavailable, "audit trail is not available")
	ErrOncallSettingsStale = domainError("ONCALL_SETTINGS_STALE", kernel.PortErrorConflict, "on-call settings changed since they were read")
	ErrShiftNotFound       = domainError("ONCALL_SHIFT_NOT_FOUND", kernel.PortErrorNotFound, "shift not found")
	ErrOncallProvider      = domainError("ONCALL_PROVIDER_UNAVAILABLE", kernel.PortErrorUnavailable, "on-call provider is not available")
)

/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INCIDENT MANAGEMENT TYPES (V.3 role 04, E-01)

 1. Role:
    - Value types, commands, tunable config with defaults and domain errors.
 2. Invariants:
    - Tunables enter through Config; their defaults are named here once.
    - Zero inline comments below this header.
*/
package contracts

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"internal-developer-platform/src/shared/constants"
	sharedErrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/kernel"
)

const (
	FeatureName       = "incident-management"
	SpanServicePrefix = FeatureName + ".service."
	SpanWorkerRun     = FeatureName + ".lifecycle.worker.run"
	SpanDeliveryItem  = SpanServicePrefix + "process_delivery"
	SpanEscalateItem  = SpanServicePrefix + "escalate_incident"
	SpanPagerDuty     = "POST pagerduty enqueue"
	SpanOpsgenie      = "POST opsgenie create_alert"

	StateDeclared     = "declared"
	StatePaged        = "on_call_paged"
	StateAcknowledged = "acknowledged"
	StateMonitoring   = "monitoring"
	StateResolved     = "resolved"

	Sev1 = "sev1"
	Sev2 = "sev2"
	Sev3 = "sev3"
	Sev4 = "sev4"

	CommandPage        = "page"
	CommandAcknowledge = "acknowledge"
	CommandResolve     = "resolve"
	CommandMonitor     = "monitor"

	TargetPrimary   = "primary"
	TargetSecondary = "secondary"
	TargetManager   = "engineering_manager"

	ProviderPagerDuty = "pagerduty"
	ProviderOpsgenie  = "opsgenie"

	AlertFiring   = "firing"
	AlertResolved = "resolved"

	EntryAlert          = "alert"
	EntryPage           = "page"
	EntryPageFailed     = "page_failed"
	EntryExhausted      = "escalation_exhausted"
	EntrySeverity       = "severity_raised"
	EntryAcknowledged   = "acknowledged"
	EntryResolved       = "resolved"
	EntryCreated        = "created"
	EntryUpdated        = "updated"
	EntryNote           = "note"
	EntryOperatorUpdate = "operator_update"
	SourceManual        = "manual"

	LabelAlertName   = "alertname"
	LabelService     = "service"
	LabelCluster     = "cluster"
	LabelEnvironment = "environment"
	LabelSeverity    = "severity"

	WebhookVersion  = "4"
	MaxIDLength     = 128
	idBytes         = 16
	fieldSeparator  = "\x1f"
	targetKeyFields = 4
	tokenFields     = 2
)

const (
	defaultDedupWindow         = 300 * time.Second
	defaultWorkerInterval      = 2 * time.Second
	defaultWorkerBatch         = 50
	defaultPageRetryDelay      = 30 * time.Second
	defaultPageMaxAttempts     = 3
	defaultPageLease           = 60 * time.Second
	defaultPagerTimeout        = 5 * time.Second
	defaultSev1AckDeadline     = 5 * time.Minute
	defaultSev2AckDeadline     = 15 * time.Minute
	defaultMaxWebhookBytes     = 1 << 20
	defaultMaxAlerts           = 500
	defaultMaxLabels           = 64
	defaultMaxLabelLength      = 1024
	defaultMaxInboxAttempts    = 5
	defaultMaxListLimit        = 100
	defaultMinTokenLength      = 32
	defaultWebhookReplayWindow = 300 * time.Second
	defaultPostMortemReview    = 72 * time.Hour
	defaultPostMortemActions   = 168 * time.Hour
	defaultPagerDutyEventsURL  = "https://events.pagerduty.com/v2/enqueue"
	defaultOpsgenieAlertsURL   = "https://api.opsgenie.com/v2/alerts"
)

type Tier struct {
	Targets     []string
	AckDeadline time.Duration
}

type Config struct {
	DedupWindow         time.Duration
	WorkerInterval      time.Duration
	WorkerBatch         int
	PageRetryDelay      time.Duration
	PageMaxAttempts     int
	PageLease           time.Duration
	PagerTimeout        time.Duration
	MaxWebhookBytes     int64
	MaxAlerts           int
	MaxLabels           int
	MaxLabelLength      int
	MaxInboxAttempts    int
	MaxListLimit        int
	MinTokenLength      int
	PostMortemReview    time.Duration
	PostMortemActions   time.Duration
	PagerDutyURL        string
	OpsgenieURL         string
	PagerDutyAPIURL     string
	Policy              map[string][]Tier
	Severities          map[string]string
	WebhookTokens       string
	PagerTargets        string
	ShutdownDeadline    time.Duration
	WebhookReplayWindow time.Duration
}

func orDefault[T comparable](dst *T, def T) {
	var zero T
	if *dst == zero {
		*dst = def
	}
}

func DefaultPolicy() map[string][]Tier {
	return map[string][]Tier{
		Sev1: {
			{Targets: []string{TargetPrimary, TargetSecondary}, AckDeadline: defaultSev1AckDeadline},
			{Targets: []string{TargetSecondary, TargetManager}, AckDeadline: defaultSev1AckDeadline},
		},
		Sev2: {
			{Targets: []string{TargetPrimary}, AckDeadline: defaultSev2AckDeadline},
			{Targets: []string{TargetSecondary}, AckDeadline: defaultSev2AckDeadline},
		},
	}
}

func DefaultSeverities() map[string]string {
	return map[string]string{
		"critical": Sev1, Sev1: Sev1,
		"high": Sev2, "error": Sev2, Sev2: Sev2,
		"warning": Sev3, Sev3: Sev3,
		"info": Sev4, Sev4: Sev4,
	}
}

func (c Config) WithDefaults() Config {
	orDefault(&c.DedupWindow, defaultDedupWindow)
	orDefault(&c.WorkerInterval, defaultWorkerInterval)
	orDefault(&c.WorkerBatch, defaultWorkerBatch)
	orDefault(&c.PageRetryDelay, defaultPageRetryDelay)
	orDefault(&c.PageMaxAttempts, defaultPageMaxAttempts)
	orDefault(&c.PageLease, defaultPageLease)
	orDefault(&c.PagerTimeout, defaultPagerTimeout)
	orDefault(&c.MaxWebhookBytes, int64(defaultMaxWebhookBytes))
	orDefault(&c.MaxAlerts, defaultMaxAlerts)
	orDefault(&c.MaxLabels, defaultMaxLabels)
	orDefault(&c.MaxLabelLength, defaultMaxLabelLength)
	orDefault(&c.MaxInboxAttempts, defaultMaxInboxAttempts)
	orDefault(&c.MaxListLimit, defaultMaxListLimit)
	orDefault(&c.MinTokenLength, defaultMinTokenLength)
	orDefault(&c.WebhookReplayWindow, defaultWebhookReplayWindow)
	orDefault(&c.PostMortemReview, defaultPostMortemReview)
	orDefault(&c.PostMortemActions, defaultPostMortemActions)
	orDefault(&c.PagerDutyURL, defaultPagerDutyEventsURL)
	orDefault(&c.OpsgenieURL, defaultOpsgenieAlertsURL)
	orDefault(&c.PagerDutyAPIURL, constants.PagerDutyAPIURL)
	if c.Policy == nil {
		c.Policy = DefaultPolicy()
	}
	if c.Severities == nil {
		c.Severities = DefaultSeverities()
	}
	return c
}

func (c Config) MaxTierTargets() int {
	most := 0
	for _, tiers := range c.Policy {
		for _, tier := range tiers {
			most = max(most, len(tier.Targets))
		}
	}
	return most
}

func (c Config) ItemBudget() time.Duration {
	return time.Duration(c.MaxTierTargets()) * c.PagerTimeout
}

func (c Config) Validate() error {
	budget := c.ItemBudget()
	if c.PageLease < budget {
		return fmt.Errorf("incident-management: page_lease %s is shorter than the worst-case escalation of one incident (%d targets x pager_timeout %s = %s); a second worker could re-page it", c.PageLease, c.MaxTierTargets(), c.PagerTimeout, budget)
	}
	if c.ShutdownDeadline > 0 && c.ShutdownDeadline < budget {
		return fmt.Errorf("incident-management: shutdown deadline %s is shorter than the longest uninterruptible unit (%s, M-157)", c.ShutdownDeadline, budget)
	}
	if c.PageMaxAttempts < 1 || c.WorkerBatch < 1 {
		return fmt.Errorf("incident-management: page_max_attempts and worker_batch must be at least 1")
	}
	return nil
}

type WebhookToken struct {
	TenantID string
	Digest   [sha256.Size]byte
	Secret   []byte
}

type WebhookAuthInput struct {
	Credential string
	Signature  string
	Timestamp  string
	Body       []byte
}

type OutboxEvent struct {
	ID            string
	TenantID      string
	AggregateType string
	AggregateID   string
	EventType     string
	Payload       map[string]string
	OccurredAt    time.Time
}

func VerifyWebhookTimestamp(raw string, now time.Time, window time.Duration) bool {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || window <= 0 {
		return false
	}
	ts, ok := parseTimestamp(trimmed)
	if !ok {
		return false
	}
	skew := now.Sub(ts)
	if skew < 0 {
		skew = -skew
	}
	return skew <= window
}

func parseTimestamp(raw string) (time.Time, bool) {
	if unixSec, err := strconv.ParseInt(raw, 10, 64); err == nil {
		return time.Unix(unixSec, 0).UTC(), true
	}
	ts, err := time.Parse(time.RFC3339, raw)
	return ts, err == nil
}

type Target struct {
	Provider string
	Key      string
}

func unambiguous(tokens []WebhookToken) []WebhookToken {
	owner := map[[sha256.Size]byte]string{}
	for _, t := range tokens {
		if seen, ok := owner[t.Digest]; ok && seen != t.TenantID {
			owner[t.Digest] = ""
			continue
		}
		owner[t.Digest] = t.TenantID
	}
	return slices.DeleteFunc(tokens, func(t WebhookToken) bool { return owner[t.Digest] == "" })
}

func ParseWebhookTokens(raw string, minLength int) []WebhookToken {
	var out []WebhookToken
	for _, entry := range strings.Split(raw, ",") {
		parts := strings.SplitN(strings.TrimSpace(entry), ":", tokenFields)
		if len(parts) != tokenFields || parts[0] == "" || len(parts[1]) < minLength {
			continue
		}
		out = append(out, WebhookToken{TenantID: parts[0], Digest: sha256.Sum256([]byte(parts[1])), Secret: []byte(parts[1])})
	}
	return unambiguous(out)
}

func TargetKey(tenantID, name string) string { return tenantID + fieldSeparator + name }

func ParsePagerTargets(raw string) map[string]Target {
	out := map[string]Target{}
	for _, entry := range strings.Split(raw, ",") {
		parts := strings.SplitN(strings.TrimSpace(entry), ":", targetKeyFields)
		if len(parts) != targetKeyFields || parts[3] == "" || (parts[2] != ProviderPagerDuty && parts[2] != ProviderOpsgenie) {
			continue
		}
		out[TargetKey(parts[0], parts[1])] = Target{Provider: parts[2], Key: parts[3]}
	}
	return out
}

type Alert struct {
	Status      string            `json:"status"`
	Labels      map[string]string `json:"labels"`
	StartsAt    time.Time         `json:"startsAt"`
	Fingerprint string            `json:"fingerprint"`
}

type Webhook struct {
	Version string  `json:"version"`
	Alerts  []Alert `json:"alerts"`
}

type Delivery struct {
	TenantID   string
	ID         string
	Body       []byte
	ReceivedAt time.Time
}

type Incident struct {
	ID                     string
	TenantID               string
	Fingerprint            string
	Service                string
	Cluster                string
	Environment            string
	Title                  string
	Severity               string
	State                  string
	Tier                   int
	Attempts               int
	Version                int
	NextEscalationAt       *time.Time
	OpenedAt               time.Time
	LastAlertAt            time.Time
	AcknowledgedAt         *time.Time
	AcknowledgedBy         string
	ResolvedAt             *time.Time
	ResolvedBy             string
	PostMortemReviewDueAt  *time.Time
	PostMortemActionsDueAt *time.Time
	Source                 string
	CommanderUserID        *string
}

type CreateIncident struct {
	Title       string `json:"title"`
	Severity    string `json:"severity"`
	Service     string `json:"service"`
	Cluster     string `json:"cluster"`
	Environment string `json:"environment"`
	Note        string `json:"note"`
}

type PatchIncident struct {
	Title           *string `json:"title"`
	Severity        *string `json:"severity"`
	Status          *string `json:"status"`
	Note            *string `json:"note"`
	CommanderUserID *string `json:"commanderUserId"`
}

type OpenQuery struct {
	TenantID    string
	Fingerprint string
	Since       time.Time
	AlertKeys   []string
}

type TimelineEntry struct {
	Tie        string
	ID         string
	TenantID   string
	IncidentID string
	Kind       string
	AlertKey   string
	Detail     map[string]string
	OccurredAt time.Time
}

type Step struct {
	Tier     int
	Attempts int
	Delay    time.Duration
	Done     bool
}

type Page struct {
	DedupKey   string
	IncidentID string
	Summary    string
	Severity   string
	Source     string
}

type Command struct {
	TenantID        string
	Actor           string
	IncidentID      string
	ExpectedVersion int
}

type ListQuery struct {
	TenantID string
	AfterID  string
	Limit    int
}

type IdGenerator interface {
	NewID() (string, error)
}

type Clock interface {
	Now() time.Time
}

type Runtime struct {
	IDs   IdGenerator
	Clock Clock
}

type randomIDs struct{}

func (randomIDs) NewID() (string, error) {
	buf := make([]byte, idBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

type systemClock struct{}

func (systemClock) Now() time.Time { return time.Now().UTC() }

func DefaultRuntime() Runtime { return Runtime{IDs: randomIDs{}, Clock: systemClock{}} }

func Hash(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, fieldSeparator)))
	return hex.EncodeToString(sum[:])
}

type DomainError struct {
	Code    string
	Kind    kernel.PortErrorKind
	Message string
}

func (e *DomainError) Error() string { return e.Message }

func domainError(code string, kind kernel.PortErrorKind, message string) error {
	return &DomainError{Code: code, Kind: kind, Message: message}
}

var (
	ErrInvalid         = domainError("INCIDENT_INVALID", kernel.PortErrorInvalid, "incident request is invalid")
	ErrPayloadTooLarge = domainError("INCIDENT_PAYLOAD_TOO_LARGE", kernel.PortErrorInvalid, "webhook body exceeds the size limit")
	ErrUnauthenticated = domainError("INCIDENT_WEBHOOK_UNAUTHENTICATED", kernel.PortErrorRejected, "webhook credential is not valid")
	ErrNotFound        = domainError("INCIDENT_NOT_FOUND", kernel.PortErrorNotFound, "incident not found")
	ErrVersionConflict = domainError("INCIDENT_VERSION_CONFLICT", kernel.PortErrorConflict, "incident changed since it was read")
	ErrTransition      = domainError("INCIDENT_TRANSITION", kernel.PortErrorRejected, "incident state does not allow this")
	ErrNoTarget        = domainError("INCIDENT_PAGER_TARGET_MISSING", kernel.PortErrorRejected, "no pager target is configured")
	ErrPagerFailed     = domainError("INCIDENT_PAGER_UNAVAILABLE", kernel.PortErrorUnavailable, "paging provider unavailable")
)

func kindErrorType(kind kernel.PortErrorKind) string {
	if kind == kernel.PortErrorInvalid {
		return "validation"
	}
	return string(kind)
}

func statusErrorType(status int) string {
	switch {
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return "denied"
	case status == http.StatusNotFound:
		return string(kernel.PortErrorNotFound)
	case status == http.StatusConflict || status == http.StatusPreconditionFailed:
		return string(kernel.PortErrorConflict)
	case status >= http.StatusInternalServerError:
		return string(kernel.PortErrorInternal)
	}
	return "validation"
}

func ErrorType(err error) string {
	var port *kernel.PortError
	if errors.As(err, &port) {
		return kindErrorType(port.Kind)
	}
	var de *DomainError
	if !errors.As(err, &de) {
		if app, ok := sharedErrors.AsApplicationError(err); ok {
			return statusErrorType(app.StatusCode)
		}
		return string(kernel.PortErrorInternal)
	}
	return kindErrorType(de.Kind)
}

func ToPortError(err error) error {
	if err == nil {
		return nil
	}
	var port *kernel.PortError
	if errors.As(err, &port) {
		return port
	}
	var de *DomainError
	if errors.As(err, &de) {
		return kernel.NewPortError(de.Kind, de.Message, err)
	}
	return kernel.NewPortError(kernel.PortErrorInternal, "incident management internal failure", err)
}

/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SECRETS MANAGEMENT LEASE TYPES (V.3 role 04, Phase 1, P0-01)

 1. Role:
    - Database role definitions, leases, issue/renew/revoke commands and lease errors.
 2. Invariants:
    - A lease carries no password; the only password value is returned once in IssuedLease as a SecretValue.
    - DueAt is when the sweeper must act next; nil means nothing is pending.
    - Zero inline comments below this header.
*/
package contracts

import (
	"errors"
	"net"
	"strconv"
	"time"

	"internal-developer-platform/src/shared/kernel"
)

type Instant = time.Time

const (
	OpCreateDatabaseRole = "create_database_role"
	OpIssueLease         = "issue_lease"
	OpRetrieveLease      = "retrieve_lease"
	OpRenewLease         = "renew_lease"
	OpRevokeLease        = "revoke_lease"
	OpListLeases         = "list_leases"
	OpSweepLeases        = "sweep_leases"
	SpanSweepRun         = FeatureName + ".lifecycle.lease_sweeper.run"

	EventDatabaseRoleCreated      = eventPrefix + "database_role_created" + eventSuffix
	EventLeaseIssued              = eventPrefix + "lease_issued" + eventSuffix
	EventLeaseRenewed             = eventPrefix + "lease_renewed" + eventSuffix
	EventLeaseRevocationRequested = eventPrefix + "lease_revocation_requested" + eventSuffix
	EventLeaseRevoked             = eventPrefix + "lease_revoked" + eventSuffix
	EventLeaseOrphaned            = eventPrefix + "lease_orphaned" + eventSuffix
	EventLeaseRetrieved           = eventPrefix + "lease_retrieved" + eventSuffix

	AggregateDatabaseRole = "database_role"
	AggregateLease        = "lease"
	EnginePostgres        = "postgres"

	LeaseIssuing  = "issuing"
	LeaseActive   = StateActive
	LeaseRevoking = "revoking"
	LeaseRevoked  = StateRevoked
	LeaseOrphaned = "orphaned"

	OrphanResolutionOpen     = "open"
	OrphanResolutionResolved = "resolved"

	ReasonRequested      = "requested"
	ReasonExpired        = "expired"
	ReasonIssueAbandoned = "issue_abandoned"
	ReasonSecretRevoked  = "secret_revoked"

	UsernamePrefix = "idp_l_"
)

func Seconds(n int) time.Duration { return time.Duration(n) * time.Second }

type DatabaseRole struct {
	ID                string
	PublicID          string
	TenantID          string
	Name              string
	Engine            string
	ConnectionPath    string
	GrantRoles        []string
	DefaultTTLSeconds int
	MaxTTLSeconds     int
	CreatedAt         time.Time
}

type Lease struct {
	ID             string
	PublicID       string
	TenantID       string
	RoleName       string
	ConnectionPath string
	Username       string
	Target         string
	State          string
	Reason         string
	RequestKey     string
	IssuedBy       string
	LastErrorCode  string
	Version        int
	Attempts       int
	TTLSeconds     int
	IssuedAt       time.Time
	ExpiresAt      time.Time
	MaxExpiresAt   time.Time
	DueAt          *time.Time
	RevokedAt      *time.Time
}

type LeaseKey struct {
	TenantID string
	PublicID string
}

type RoleCommand struct {
	TenantID          string
	Actor             string
	Name              string
	ConnectionPath    string
	GrantRoles        []string
	DefaultTTLSeconds int
	MaxTTLSeconds     int
}

type IssueCommand struct {
	TenantID   string
	Actor      string
	Role       string
	RequestKey string
	TTLSeconds int
}

type LeaseRef struct {
	TenantID        string
	Actor           string
	PublicID        string
	ExpectedVersion int
	TTLSeconds      int
}

type LeaseQuery struct {
	TenantID string
	AfterID  string
	Limit    int
}

type DatabaseTarget struct {
	Host     string
	Port     int
	Database string
}

func (t DatabaseTarget) String() string {
	return net.JoinHostPort(t.Host, strconv.Itoa(t.Port)) + "/" + t.Database
}

type IssuedLease struct {
	Lease              Lease
	Target             DatabaseTarget
	RetrievalToken     SecretValue
	RetrievalExpiresAt time.Time
}

type Retrieval struct {
	TenantID   string
	LeaseID    string
	TokenHash  []byte
	Ciphertext []byte
	ExpiresAt  time.Time
}

type RetrieveCommand struct {
	TenantID string
	Actor    string
	PublicID string
	Token    SecretValue
}

type OrphanLeaseResolution struct {
	ID             string
	TenantID       string
	LeaseID        string
	LeasePublicID  string
	Username       string
	Target         string
	ConnectionPath string
	RoleName       string
	LastErrorCode  string
	Attempts       int
	Status         string
	CreatedAt      time.Time
	ResolvedAt     *time.Time
	ResolvedBy     string
}

var (
	ErrLeaseNotActive = domainError("LEASE_NOT_ACTIVE", kernel.PortErrorRejected, "lease is not in a state that allows this change")
	ErrLeaseAtMax     = domainError("LEASE_MAX_TTL", kernel.PortErrorRejected, "lease reached its maximum lifetime")
	ErrTargetRejected = domainError("LEASE_TARGET_REJECTED", kernel.PortErrorRejected, "database connection target is not permitted")
	ErrKeyReused      = domainError("LEASE_KEY_REUSED", kernel.PortErrorConflict, "request key was already used for a different request")
	ErrGrantRejected  = domainError("LEASE_GRANT_REJECTED", kernel.PortErrorRejected, "a granted database role is missing or privileged")
	ErrUpstream       = domainError("LEASE_UPSTREAM_UNAVAILABLE", kernel.PortErrorUnavailable, "target database operation failed")
)

func ErrorCode(err error) string {
	if de, ok := asDomainError(err); ok {
		return de.Code
	}
	var port *kernel.PortError
	if errors.As(err, &port) {
		return string(port.Kind)
	}
	return string(kernel.PortErrorInternal)
}

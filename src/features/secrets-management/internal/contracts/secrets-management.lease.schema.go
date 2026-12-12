/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SECRETS MANAGEMENT LEASE SCHEMA (V.3 role 03, DC-34, DC-100)

 1. Role:
    - Normalizes database role, issue, renew, revoke and list requests before any rule or write.
 2. Invariants:
    - Granted role names match a strict identifier pattern and are never built-in or superuser names.
    - Zero inline comments below this header.
*/
package contracts

import (
	"regexp"
	"slices"
	"strings"
)

var (
	roleNamePattern  = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,62}$`)
	grantRolePattern = regexp.MustCompile(`^[a-z_][a-z0-9_]{0,62}$`)
)

const (
	reservedRolePrefix = "pg_"
	reservedSuperuser  = "postgres"
)

func normalizeGrants(grants []string, limit int) ([]string, error) {
	if len(grants) == 0 || len(grants) > limit {
		return nil, ErrInvalid
	}
	for _, g := range grants {
		if !grantRolePattern.MatchString(g) || strings.HasPrefix(g, reservedRolePrefix) || g == reservedSuperuser || strings.HasPrefix(g, UsernamePrefix) {
			return nil, ErrInvalid
		}
	}
	out := slices.Clone(grants)
	slices.Sort(out)
	return slices.Compact(out), nil
}

func normalizeRoleTTL(cmd RoleCommand, cfg Config) (RoleCommand, error) {
	if cmd.MaxTTLSeconds == 0 {
		cmd.MaxTTLSeconds = cfg.MaxLeaseTTLSeconds
	}
	if cmd.DefaultTTLSeconds == 0 {
		cmd.DefaultTTLSeconds = min(cfg.DefaultLeaseTTLSeconds, cmd.MaxTTLSeconds)
	}
	if cmd.MaxTTLSeconds > cfg.MaxLeaseTTLSeconds || cmd.DefaultTTLSeconds < cfg.MinLeaseTTLSeconds || cmd.DefaultTTLSeconds > cmd.MaxTTLSeconds {
		return cmd, ErrInvalid
	}
	return cmd, nil
}

func NormalizeRole(cmd RoleCommand, cfg Config) (RoleCommand, error) {
	ref, err := NormalizeRef(SecretRef{TenantID: cmd.TenantID, Actor: cmd.Actor, Path: cmd.ConnectionPath}, cfg)
	if err != nil {
		return cmd, err
	}
	cmd.TenantID, cmd.Actor, cmd.ConnectionPath = ref.TenantID, ref.Actor, ref.Path
	cmd.Name = strings.TrimSpace(cmd.Name)
	if !roleNamePattern.MatchString(cmd.Name) {
		return cmd, ErrInvalid
	}
	if cmd.GrantRoles, err = normalizeGrants(cmd.GrantRoles, cfg.MaxGrantRoles); err != nil {
		return cmd, err
	}
	return normalizeRoleTTL(cmd, cfg)
}

func NormalizeIssue(cmd IssueCommand) (IssueCommand, error) {
	tenant, tenantErr := bounded(cmd.TenantID, maxIDLength)
	actor, actorErr := bounded(cmd.Actor, maxRefLength)
	key, keyErr := bounded(cmd.RequestKey, maxRefLength)
	role := strings.TrimSpace(cmd.Role)
	if tenantErr != nil || actorErr != nil || keyErr != nil || !roleNamePattern.MatchString(role) || cmd.TTLSeconds < 0 {
		return cmd, ErrInvalid
	}
	cmd.TenantID, cmd.Actor, cmd.RequestKey, cmd.Role = tenant, actor, key, role
	return cmd, nil
}

func NormalizeLeaseRef(ref LeaseRef) (LeaseRef, error) {
	tenant, tenantErr := bounded(ref.TenantID, maxIDLength)
	actor, actorErr := bounded(ref.Actor, maxRefLength)
	id, idErr := bounded(ref.PublicID, maxIDLength)
	if tenantErr != nil || actorErr != nil || idErr != nil || ref.TTLSeconds < 0 || ref.ExpectedVersion < 1 {
		return ref, ErrInvalid
	}
	ref.TenantID, ref.Actor, ref.PublicID = tenant, actor, id
	return ref, nil
}

func NormalizeLeaseQuery(q LeaseQuery, cfg Config) (LeaseQuery, error) {
	tenant, err := bounded(q.TenantID, maxIDLength)
	if err != nil {
		return q, err
	}
	if q.Limit <= 0 || q.Limit > cfg.MaxListLimit+1 {
		q.Limit = cfg.MaxListLimit
	}
	q.TenantID = tenant
	return q, nil
}

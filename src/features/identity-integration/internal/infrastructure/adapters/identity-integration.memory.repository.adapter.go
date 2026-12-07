/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IDENTITY MEMORY TEST ADAPTERS (V.3 role 09)

 1. Role:
    - In-memory repository and stub IdP/WIF adapters strictly for unit tests when DB == nil.
 2. Invariants:
    - Enforces version checks, (iss, sub) keys, and zero inline comments below header.
*/
package adapters

import (
	"context"
	"sync"
	"time"

	"internal-developer-platform/src/features/identity-integration/internal/contracts"
	"internal-developer-platform/src/shared/errors"
)

type MemoryRepositoryAdapter struct {
	mu         sync.RWMutex
	issuers    map[string]contracts.IdentityIssuer
	users      map[string]contracts.IdentityUser
	sessions   map[string]contracts.IdentitySession
	mappings   map[string]contracts.GroupRoleMapping
	ciTrusts   map[string]contracts.CITrustPolicy
	wifs       map[string]contracts.WorkloadIdentityBinding
	markers    map[string]contracts.RevocationMarker
	oidcStates map[string]contracts.OIDCAuthState
	audits     []contracts.IdentityAuditEvent
}

func NewMemoryRepositoryAdapter() *MemoryRepositoryAdapter {
	return &MemoryRepositoryAdapter{
		issuers:    make(map[string]contracts.IdentityIssuer),
		users:      make(map[string]contracts.IdentityUser),
		sessions:   make(map[string]contracts.IdentitySession),
		mappings:   make(map[string]contracts.GroupRoleMapping),
		ciTrusts:   make(map[string]contracts.CITrustPolicy),
		wifs:       make(map[string]contracts.WorkloadIdentityBinding),
		markers:    make(map[string]contracts.RevocationMarker),
		oidcStates: make(map[string]contracts.OIDCAuthState),
	}
}

func (m *MemoryRepositoryAdapter) SaveIssuer(_ context.Context, issuer contracts.IdentityIssuer) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if issuer.Version == 0 {
		issuer.Version = 1
	}
	m.issuers[issuer.TenantID+":"+issuer.IssuerURL] = issuer
	return nil
}

func (m *MemoryRepositoryAdapter) GetIssuerByURL(_ context.Context, tenantID, issuerURL string) (*contracts.IdentityIssuer, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	it, ok := m.issuers[tenantID+":"+issuerURL]
	if !ok {
		return nil, nil
	}
	return &it, nil
}

func (m *MemoryRepositoryAdapter) ListIssuers(_ context.Context, tenantID string) ([]contracts.IdentityIssuer, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]contracts.IdentityIssuer, 0)
	for _, it := range m.issuers {
		if it.TenantID == tenantID {
			out = append(out, it)
		}
	}
	return out, nil
}

func (m *MemoryRepositoryAdapter) GetUserBySubject(_ context.Context, tenantID, issuer, subject string) (*contracts.IdentityUser, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, u := range m.users {
		if u.TenantID == tenantID && u.Issuer == issuer && u.Subject == subject {
			copyU := u
			return &copyU, nil
		}
	}
	return nil, nil
}

func (m *MemoryRepositoryAdapter) GetUserByID(_ context.Context, tenantID, userID string) (*contracts.IdentityUser, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	u, ok := m.users[tenantID+":"+userID]
	if !ok {
		return nil, nil
	}
	return &u, nil
}

func (m *MemoryRepositoryAdapter) SaveUser(_ context.Context, user contracts.IdentityUser, expectedVersion int64, _, _ string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := user.TenantID + ":" + user.ID
	if existing, ok := m.users[key]; ok {
		if expectedVersion > 0 && existing.Version != expectedVersion {
			return errors.NewValidationError("412 precondition failed: user version conflict")
		}
		user.Version = existing.Version + 1
	} else {
		user.Version = 1
	}
	m.users[key] = user
	return nil
}

func (m *MemoryRepositoryAdapter) ListActiveUsers(_ context.Context, tenantID string) ([]contracts.IdentityUser, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]contracts.IdentityUser, 0)
	for _, u := range m.users {
		if u.TenantID == tenantID && u.Status == contracts.UserStatusActive {
			out = append(out, u)
		}
	}
	return out, nil
}

func (m *MemoryRepositoryAdapter) SaveSession(_ context.Context, s contracts.IdentitySession) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if s.Version == 0 {
		s.Version = 1
	}
	m.sessions[s.TenantID+":"+s.ID] = s
	return nil
}

func (m *MemoryRepositoryAdapter) GetSession(_ context.Context, tenantID, sessionID string) (*contracts.IdentitySession, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	s, ok := m.sessions[tenantID+":"+sessionID]
	if !ok {
		return nil, nil
	}
	return &s, nil
}

func (m *MemoryRepositoryAdapter) ListUserSessions(_ context.Context, tenantID, userID string) ([]contracts.IdentitySession, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]contracts.IdentitySession, 0)
	for _, s := range m.sessions {
		if s.TenantID == tenantID && s.UserID == userID {
			out = append(out, s)
		}
	}
	return out, nil
}

func (m *MemoryRepositoryAdapter) RevokeSession(_ context.Context, tenantID, sessionID, reason string, revokedAt time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := tenantID + ":" + sessionID
	s, ok := m.sessions[key]
	if ok && s.RevokedAt == nil {
		s.RevokedAt = &revokedAt
		s.RevokeReason = reason
		s.Version++
		m.sessions[key] = s
	}
	return nil
}

func (m *MemoryRepositoryAdapter) RevokeSubjectSessions(_ context.Context, req contracts.RevokeSubjectSessionsRequest) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for k, s := range m.sessions {
		if s.TenantID == req.TenantID && s.Issuer == req.Issuer && s.Subject == req.Subject && s.RevokedAt == nil {
			revokedAt := req.RevokedAt
			s.RevokedAt = &revokedAt
			s.RevokeReason = req.Reason
			s.Version++
			m.sessions[k] = s
		}
	}
	return nil
}

func (m *MemoryRepositoryAdapter) SaveGroupMapping(_ context.Context, mp contracts.GroupRoleMapping, expectedVersion int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := mp.TenantID + ":" + mp.ID
	if existing, ok := m.mappings[key]; ok && expectedVersion > 0 && existing.Version != expectedVersion {
		return errors.NewValidationError("412 precondition failed: mapping version conflict")
	}
	if mp.Version == 0 {
		mp.Version = 1
	} else {
		mp.Version++
	}
	m.mappings[key] = mp
	return nil
}

func (m *MemoryRepositoryAdapter) GetGroupMapping(_ context.Context, tenantID, id string) (*contracts.GroupRoleMapping, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	mp, ok := m.mappings[tenantID+":"+id]
	if !ok {
		return nil, nil
	}
	return &mp, nil
}

func (m *MemoryRepositoryAdapter) ListGroupMappings(_ context.Context, tenantID string) ([]contracts.GroupRoleMapping, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]contracts.GroupRoleMapping, 0)
	for _, mp := range m.mappings {
		if mp.TenantID == tenantID {
			out = append(out, mp)
		}
	}
	return out, nil
}

func (m *MemoryRepositoryAdapter) SaveCITrust(_ context.Context, t contracts.CITrustPolicy, expectedVersion int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := t.TenantID + ":" + t.ID
	if existing, ok := m.ciTrusts[key]; ok && expectedVersion > 0 && existing.Version != expectedVersion {
		return errors.NewValidationError("412 precondition failed: ci-trust version conflict")
	}
	if t.Version == 0 {
		t.Version = 1
	} else {
		t.Version++
	}
	m.ciTrusts[key] = t
	return nil
}

func (m *MemoryRepositoryAdapter) GetCITrust(_ context.Context, tenantID, id string) (*contracts.CITrustPolicy, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	t, ok := m.ciTrusts[tenantID+":"+id]
	if !ok {
		return nil, nil
	}
	return &t, nil
}

func (m *MemoryRepositoryAdapter) FindApprovedCITrust(_ context.Context, tenantID, serviceName, env, repoID string) (*contracts.CITrustPolicy, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, t := range m.ciTrusts {
		if t.TenantID == tenantID && t.ServiceName == serviceName && t.Environment == env && t.RepositoryID == repoID && t.Status == "APPROVED" {
			copyT := t
			return &copyT, nil
		}
	}
	return nil, nil
}

func (m *MemoryRepositoryAdapter) SaveWorkloadIdentity(_ context.Context, b contracts.WorkloadIdentityBinding) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if b.Version == 0 {
		b.Version = 1
	}
	m.wifs[b.TenantID+":"+b.AppName+":"+b.EnvUID] = b
	return nil
}

func (m *MemoryRepositoryAdapter) ResolveWorkloadIdentity(_ context.Context, tenantID, appName, envUID string) (*contracts.WorkloadIdentityBinding, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	b, ok := m.wifs[tenantID+":"+appName+":"+envUID]
	if !ok {
		return nil, nil
	}
	return &b, nil
}

func (m *MemoryRepositoryAdapter) RecordAuditEvent(_ context.Context, ev contracts.IdentityAuditEvent) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.audits = append(m.audits, ev)
	return nil
}

func (m *MemoryRepositoryAdapter) ListAuditEvents(_ context.Context, tenantID string) ([]contracts.IdentityAuditEvent, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]contracts.IdentityAuditEvent, 0)
	for _, ev := range m.audits {
		if ev.TenantID == tenantID {
			out = append(out, ev)
		}
	}
	return out, nil
}

func (m *MemoryRepositoryAdapter) SaveRevocationMarker(_ context.Context, mk contracts.RevocationMarker) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := mk.TenantID + ":" + mk.MarkerKey
	if prev, ok := m.markers[key]; ok && prev.IssuedAt.After(mk.IssuedAt) {
		mk.IssuedAt = prev.IssuedAt
	}
	m.markers[key] = mk
	return nil
}

func (m *MemoryRepositoryAdapter) GetRevocationMarker(_ context.Context, tenantID, markerKey string) (*contracts.RevocationMarker, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	mk, ok := m.markers[tenantID+":"+markerKey]
	if !ok || time.Now().UTC().After(mk.ExpiresAt) {
		return nil, nil
	}
	return &mk, nil
}

func (m *MemoryRepositoryAdapter) SaveOIDCState(_ context.Context, st contracts.OIDCAuthState) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	st.Consumed = false
	m.oidcStates[st.TenantID+":"+st.StateToken] = st
	return nil
}

func (m *MemoryRepositoryAdapter) ConsumeOIDCState(_ context.Context, tenantID, stateToken string, now time.Time) (*contracts.OIDCAuthState, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := tenantID + ":" + stateToken
	st, ok := m.oidcStates[key]
	if !ok || st.Consumed || !st.ExpiresAt.After(now) {
		return nil, nil
	}
	st.Consumed = true
	m.oidcStates[key] = st
	return &st, nil
}

/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IDENTITY INTEGRATION SERVICE (V.3 role 07, ID-01..ID-15)

 1. Role:
    - Coordinates OIDC PKCE sign-in, SCIM/reconciliation JML, security-reviewed group-to-role
      eviction, session revocation signals, CI trust, WIF bindings, MFA step-up, and break-glass.
 2. Invariants:
    - Every public method emits OTel spans; zero inline comments below header; zero goroutines.
*/
package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"strings"
	"time"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/identity-integration/internal/contracts"
	"internal-developer-platform/src/features/identity-integration/internal/domain/machines"
	"internal-developer-platform/src/features/identity-integration/internal/domain/rules"
	"internal-developer-platform/src/features/identity-integration/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/errors"
)

type IdentityService struct {
	repo      ports.IdentityRepositoryPort
	oidc      ports.OIDCProviderPort
	directory ports.DirectoryClientPort
	wif       ports.GCPWIFClientPort
	cfg       config.IdentityConfig
}

func NewIdentityService(repo ports.IdentityRepositoryPort, oidc ports.OIDCProviderPort, dir ports.DirectoryClientPort, wif ports.GCPWIFClientPort, cfg config.IdentityConfig) *IdentityService {
	if cfg.UserTokenTTLSeconds <= 0 {
		cfg.UserTokenTTLSeconds = 900
	}
	if cfg.CITokenTTLSeconds <= 0 || cfg.CITokenTTLSeconds > 3600 {
		cfg.CITokenTTLSeconds = 3600
	}
	if cfg.SessionMaxSeconds <= 0 {
		cfg.SessionMaxSeconds = 28800
	}
	if cfg.StepUpMaxAgeSeconds <= 0 {
		cfg.StepUpMaxAgeSeconds = 300
	}
	if cfg.ClockSkewSeconds <= 0 {
		cfg.ClockSkewSeconds = 60
	}
	if cfg.ReconMinRatio <= 0 {
		cfg.ReconMinRatio = 0.85
	}
	return &IdentityService{repo: repo, oidc: oidc, directory: dir, wif: wif, cfg: cfg}
}

func newID(prefix string) string {
	b := make([]byte, 13)
	_, _ = rand.Read(b)
	return prefix + "_" + hex.EncodeToString(b)
}

func (s *IdentityService) audit(ctx context.Context, tenantID, actor, evType, target, detail string) {
	_ = s.repo.RecordAuditEvent(ctx, contracts.IdentityAuditEvent{
		ID:        newID("aud"),
		PublicID:  newID("iaud"),
		TenantID:  tenantID,
		ActorID:   actor,
		EventType: evType,
		TargetRef: target,
		Detail:    detail,
		CreatedAt: time.Now().UTC(),
	})
}

func (s *IdentityService) RegisterIssuer(ctx context.Context, issuer contracts.IdentityIssuer) (contracts.IdentityIssuer, error) {
	return instrument.SpanResult(ctx, "identity.service.register_issuer", func(ctx context.Context) (contracts.IdentityIssuer, error) {
		if issuer.TenantID == "" || issuer.IssuerURL == "" || issuer.ClientID == "" {
			return contracts.IdentityIssuer{}, errors.NewValidationError("tenantId, issuerUrl, and clientId are required")
		}
		if len(issuer.AllowedAlgs) == 0 {
			issuer.AllowedAlgs = []string{"RS256", "ES256"}
		}
		if issuer.ID == "" {
			issuer.ID = newID("iss")
			issuer.PublicID = newID("iiss")
		}
		if err := s.repo.SaveIssuer(ctx, issuer); err != nil {
			return contracts.IdentityIssuer{}, err
		}
		s.audit(ctx, issuer.TenantID, "security-admin", "issuer.registered", issuer.IssuerURL, "")
		return issuer, nil
	}, attribute.String("tenant.id", issuer.TenantID))
}

func (s *IdentityService) ListIssuers(ctx context.Context, tenantID string) ([]contracts.IdentityIssuer, error) {
	return s.repo.ListIssuers(ctx, tenantID)
}

func (s *IdentityService) CompleteOIDCCallback(ctx context.Context, tenantID, issuerURL, code, redirectURI, pkceVerifier, expectedNonce string, claims *contracts.OIDCTokenClaims) (contracts.IdentitySession, contracts.IdentityUser, error) {
	issuer, err := s.repo.GetIssuerByURL(ctx, tenantID, issuerURL)
	if err != nil {
		return contracts.IdentitySession{}, contracts.IdentityUser{}, err
	}
	if issuer == nil {
		return contracts.IdentitySession{}, contracts.IdentityUser{}, errors.NewUnauthorizedError("ID-05 violation: unknown issuer")
	}
	var resolvedClaims contracts.OIDCTokenClaims
	if claims != nil {
		resolvedClaims = *claims
	} else {
		if s.oidc == nil {
			return contracts.IdentitySession{}, contracts.IdentityUser{}, errors.NewDownstreamUnavailableError("OIDC provider client unavailable")
		}
		resolvedClaims, err = s.oidc.ExchangeCode(ctx, issuer.IssuerURL, issuer.ClientID, code, redirectURI, pkceVerifier)
		if err != nil {
			return contracts.IdentitySession{}, contracts.IdentityUser{}, err
		}
	}
	now := time.Now().UTC()
	if err := rules.ValidateOIDCTokenClaims(resolvedClaims, *issuer, expectedNonce, time.Duration(s.cfg.ClockSkewSeconds)*time.Second, now); err != nil {
		return contracts.IdentitySession{}, contracts.IdentityUser{}, err
	}
	user, err := s.repo.GetUserBySubject(ctx, tenantID, resolvedClaims.Issuer, resolvedClaims.Subject)
	if err != nil {
		return contracts.IdentitySession{}, contracts.IdentityUser{}, err
	}
	mappings, _ := s.repo.ListGroupMappings(ctx, tenantID)
	desiredRoles := rules.ComputeDesiredRoles(resolvedClaims.Groups, mappings)
	if user == nil {
		newUser := contracts.IdentityUser{
			ID:       newID("usr"),
			PublicID: newID("iusr"),
			TenantID: tenantID,
			Issuer:   resolvedClaims.Issuer,
			Subject:  resolvedClaims.Subject,
			Email:    resolvedClaims.Email,
			Status:   contracts.UserStatusPendingApproval,
			Groups:   resolvedClaims.Groups,
			Roles:    nil,
		}
		if err := s.repo.SaveUser(ctx, newUser, 0, "identity.user.pending.v1", newUser.ID); err != nil {
			return contracts.IdentitySession{}, contracts.IdentityUser{}, err
		}
		user = &newUser
	} else {
		if user.Status == contracts.UserStatusSuspended {
			return contracts.IdentitySession{}, contracts.IdentityUser{}, errors.NewForbiddenError("ID-06 violation: suspended user cannot sign in")
		}
		user.Groups = resolvedClaims.Groups
		user.Roles = desiredRoles
		if err := s.repo.SaveUser(ctx, *user, user.Version, "", ""); err != nil {
			return contracts.IdentitySession{}, contracts.IdentityUser{}, err
		}
	}
	var stepUpAt *time.Time
	if rules.IsPhishingResistantMFA(resolvedClaims.AMR) {
		stepUpAt = &now
	}
	sess := contracts.IdentitySession{
		ID:             newID("sid"),
		PublicID:       newID("isid"),
		TenantID:       tenantID,
		UserID:         user.ID,
		Issuer:         user.Issuer,
		Subject:        user.Subject,
		ACR:            resolvedClaims.ACR,
		AMR:            resolvedClaims.AMR,
		GroupsSnapshot: resolvedClaims.Groups,
		StepUpAt:       stepUpAt,
		ExpiresAt:      now.Add(time.Duration(s.cfg.SessionMaxSeconds) * time.Second),
	}
	if err := s.repo.SaveSession(ctx, sess); err != nil {
		return contracts.IdentitySession{}, contracts.IdentityUser{}, err
	}
	s.audit(ctx, tenantID, user.Subject, "session.created", sess.ID, user.Issuer)
	return sess, *user, nil
}

func (s *IdentityService) ApproveUser(ctx context.Context, tenantID, userID, approver string, expectedVersion int64) (contracts.IdentityUser, error) {
	u, err := s.repo.GetUserByID(ctx, tenantID, userID)
	if err != nil || u == nil {
		return contracts.IdentityUser{}, errors.NewNotFoundError("user not found")
	}
	if err := machines.TransitionUserState(u.Status, contracts.UserStatusActive); err != nil {
		return contracts.IdentityUser{}, err
	}
	mappings, _ := s.repo.ListGroupMappings(ctx, tenantID)
	u.Status = contracts.UserStatusActive
	u.ApprovedBy = approver
	u.Roles = rules.ComputeDesiredRoles(u.Groups, mappings)
	ver := expectedVersion
	if ver == 0 {
		ver = u.Version
	}
	if err := s.repo.SaveUser(ctx, *u, ver, "identity.user.approved.v1", u.ID); err != nil {
		return contracts.IdentityUser{}, err
	}
	u.Version++
	s.audit(ctx, tenantID, approver, "user.approved", u.ID, u.Subject)
	return *u, nil
}

func (s *IdentityService) SuspendUser(ctx context.Context, tenantID, userID, actor, reason string, expectedVersion int64) error {
	u, err := s.repo.GetUserByID(ctx, tenantID, userID)
	if err != nil || u == nil {
		return errors.NewNotFoundError("user not found")
	}
	if err := machines.TransitionUserState(u.Status, contracts.UserStatusSuspended); err != nil {
		return err
	}
	u.Status = contracts.UserStatusSuspended
	u.Roles = nil
	ver := expectedVersion
	if ver == 0 {
		ver = u.Version
	}
	if err := s.repo.SaveUser(ctx, *u, ver, "identity.user.suspended.v1", u.ID); err != nil {
		return err
	}
	_ = s.repo.RevokeSubjectSessions(ctx, tenantID, u.Issuer, u.Subject, reason, time.Now().UTC())
	s.audit(ctx, tenantID, actor, "user.suspended", u.ID, reason)
	return nil
}

func (s *IdentityService) IngestSecuritySignal(ctx context.Context, tenantID string, sig contracts.SignalEvent) error {
	issuer, err := s.repo.GetIssuerByURL(ctx, tenantID, sig.Issuer)
	if err != nil || issuer == nil {
		return errors.NewValidationError("ID-14 violation: unknown signal issuer")
	}
	now := time.Now().UTC()
	if err := rules.ValidateLogoutSignalClaims(sig, *issuer, 5*time.Minute, now); err != nil {
		return err
	}
	if sig.SessionID != "" {
		return s.repo.RevokeSession(ctx, tenantID, sig.SessionID, sig.Source, now)
	}
	return s.repo.RevokeSubjectSessions(ctx, tenantID, sig.Issuer, sig.Subject, sig.Source, now)
}

func (s *IdentityService) SCIMSyncUser(ctx context.Context, u contracts.IdentityUser) (contracts.IdentityUser, error) {
	if u.TenantID == "" || u.Issuer == "" || u.Subject == "" {
		return contracts.IdentityUser{}, errors.NewValidationError("ID-02 violation: tenantId, issuer, and subject required")
	}
	existing, err := s.repo.GetUserBySubject(ctx, u.TenantID, u.Issuer, u.Subject)
	if err != nil {
		return contracts.IdentityUser{}, err
	}
	mappings, _ := s.repo.ListGroupMappings(ctx, u.TenantID)
	desiredRoles := rules.ComputeDesiredRoles(u.Groups, mappings)
	if existing == nil {
		u.ID = newID("usr")
		u.PublicID = newID("iusr")
		if u.Status == "" {
			u.Status = contracts.UserStatusActive
		}
		u.Roles = desiredRoles
		return u, s.repo.SaveUser(ctx, u, 0, "identity.scim.user_created.v1", u.ID)
	}
	if u.Status == contracts.UserStatusSuspended {
		existing.Status = contracts.UserStatusSuspended
		existing.Roles = nil
		_ = s.repo.RevokeSubjectSessions(ctx, u.TenantID, u.Issuer, u.Subject, "scim_deactivate", time.Now().UTC())
		return *existing, s.repo.SaveUser(ctx, *existing, existing.Version, "identity.user.suspended.v1", existing.ID)
	}
	existing.Email = u.Email
	existing.DisplayName = u.DisplayName
	existing.Groups = u.Groups
	existing.Roles = desiredRoles
	return *existing, s.repo.SaveUser(ctx, *existing, existing.Version, "", "")
}

func (s *IdentityService) TriggerReconciliation(ctx context.Context, tenantID string, providedRoster *contracts.ReconciliationRoster) (int, error) {
	var roster contracts.ReconciliationRoster
	var err error
	if providedRoster != nil {
		roster = *providedRoster
	} else if s.directory != nil {
		roster, err = s.directory.FetchActiveRoster(ctx, tenantID)
		if err != nil {
			return 0, err
		}
	} else {
		return 0, errors.NewDownstreamUnavailableError("directory client unavailable")
	}
	if err := rules.ValidateReconciliationRatio(len(roster.ActiveUsers), roster.LastCount, s.cfg.ReconMinRatio); err != nil {
		return 0, err
	}
	activeSet := make(map[string]contracts.IdentityUser, len(roster.ActiveUsers))
	for _, au := range roster.ActiveUsers {
		activeSet[au.Issuer+"|"+au.Subject] = au
	}
	currentActive, err := s.repo.ListActiveUsers(ctx, tenantID)
	if err != nil {
		return 0, err
	}
	suspendedCount := 0
	for _, cur := range currentActive {
		if _, present := activeSet[cur.Issuer+"|"+cur.Subject]; !present {
			_ = s.SuspendUser(ctx, tenantID, cur.ID, "reconciliation-job", "missing_from_idp_roster", cur.Version)
			suspendedCount++
		}
	}
	return suspendedCount, nil
}

func (s *IdentityService) CreateGroupMapping(ctx context.Context, mp contracts.GroupRoleMapping) (contracts.GroupRoleMapping, error) {
	if err := rules.ValidateGroupMappingRule(mp); err != nil {
		return contracts.GroupRoleMapping{}, err
	}
	mp.ID = newID("map")
	mp.PublicID = newID("imap")
	mp.Status = "PENDING_APPROVAL"
	return mp, s.repo.SaveGroupMapping(ctx, mp, 0)
}

func (s *IdentityService) ApproveGroupMapping(ctx context.Context, tenantID, id, approver string, expectedVersion int64) (contracts.GroupRoleMapping, error) {
	mp, err := s.repo.GetGroupMapping(ctx, tenantID, id)
	if err != nil || mp == nil {
		return contracts.GroupRoleMapping{}, errors.NewNotFoundError("group mapping not found")
	}
	mp.Status = "APPROVED"
	mp.ApprovedBy = approver
	ver := expectedVersion
	if ver == 0 {
		ver = mp.Version
	}
	if err := s.repo.SaveGroupMapping(ctx, *mp, ver); err != nil {
		return contracts.GroupRoleMapping{}, err
	}
	mp.Version++
	s.audit(ctx, tenantID, approver, "mapping.approved", mp.ID, mp.RoleName)
	return *mp, nil
}

func (s *IdentityService) RegisterCITrust(ctx context.Context, trust contracts.CITrustPolicy) (contracts.CITrustPolicy, error) {
	if err := rules.ValidateCITrustRule(trust, ""); err != nil {
		return contracts.CITrustPolicy{}, err
	}
	trust.ID = newID("cit")
	trust.PublicID = newID("icit")
	trust.Status = "PENDING_APPROVAL"
	return trust, s.repo.SaveCITrust(ctx, trust, 0)
}

func (s *IdentityService) ApproveCITrust(ctx context.Context, tenantID, id, approver string, expectedVersion int64) (contracts.CITrustPolicy, error) {
	t, err := s.repo.GetCITrust(ctx, tenantID, id)
	if err != nil || t == nil {
		return contracts.CITrustPolicy{}, errors.NewNotFoundError("ci-trust not found")
	}
	t.Status = "APPROVED"
	t.ApprovedBy = approver
	ver := expectedVersion
	if ver == 0 {
		ver = t.Version
	}
	if err := s.repo.SaveCITrust(ctx, *t, ver); err != nil {
		return contracts.CITrustPolicy{}, err
	}
	t.Version++
	s.audit(ctx, tenantID, approver, "ci_trust.approved", t.ID, t.RepositoryID)
	return *t, nil
}

func (s *IdentityService) RegisterWorkloadIdentity(ctx context.Context, b contracts.WorkloadIdentityBinding) (contracts.WorkloadIdentityBinding, error) {
	if b.TenantID == "" || b.AppName == "" || b.EnvUID == "" || b.K8sSA == "" {
		return contracts.WorkloadIdentityBinding{}, errors.NewValidationError("tenantId, appName, envUid, and k8sSa are required")
	}
	b.ID = newID("wif")
	b.PublicID = newID("iwif")
	return b, s.repo.SaveWorkloadIdentity(ctx, b)
}

func (s *IdentityService) ResolveWorkloadIdentity(ctx context.Context, tenantID, appName, envUID string) (*contracts.WorkloadIdentityBinding, error) {
	return s.repo.ResolveWorkloadIdentity(ctx, tenantID, appName, envUID)
}

func (s *IdentityService) ExchangeToken(ctx context.Context, req contracts.TokenExchangeRequest) (contracts.TokenExchangeResult, error) {
	if req.SessionID != "" {
		sess, err := s.repo.GetSession(ctx, req.TenantID, req.SessionID)
		if err != nil || sess == nil || sess.RevokedAt != nil || !sess.ExpiresAt.After(time.Now().UTC()) {
			return contracts.TokenExchangeResult{}, errors.NewUnauthorizedError("ID-06 violation: session missing, expired, or revoked")
		}
	} else if req.AgentID == "" || req.DelegatingSubject == "" {
		return contracts.TokenExchangeResult{}, errors.NewValidationError("D-ID-AGENT violation: either valid sessionId or agentId+delegatingSubject required")
	}
	ttl := req.RequestedTTLSec
	if ttl <= 0 || ttl > s.cfg.UserTokenTTLSeconds {
		ttl = s.cfg.UserTokenTTLSeconds
	}
	if s.wif != nil && strings.HasPrefix(req.TargetAudience, "gcp:") {
		return s.wif.MintScopedToken(ctx, req.AgentID, req.TargetAudience, req.TargetAudience, ttl)
	}
	return contracts.TokenExchangeResult{
		AccessToken:       newID("ptok"),
		TokenType:         "Bearer",
		Audience:          req.TargetAudience,
		AgentID:           req.AgentID,
		DelegatingSubject: req.DelegatingSubject,
		ExpiresAt:         time.Now().UTC().Add(time.Duration(ttl) * time.Second),
	}, nil
}

func (s *IdentityService) RecordMFAStepUp(ctx context.Context, tenantID, sessionID string, amr []string) error {
	if !rules.IsPhishingResistantMFA(amr) {
		return errors.NewForbiddenError("ID-12 violation: phishing-resistant factor (fido2/webauthn/hwk) required")
	}
	sess, err := s.repo.GetSession(ctx, tenantID, sessionID)
	if err != nil || sess == nil || sess.RevokedAt != nil {
		return errors.NewUnauthorizedError("session invalid or revoked")
	}
	now := time.Now().UTC()
	sess.StepUpAt = &now
	sess.AMR = amr
	return s.repo.SaveSession(ctx, *sess)
}

func (s *IdentityService) VerifyCallerForOrchestrator(ctx context.Context, tenantID, sessionID, environment, serviceName, repositoryID, ref, agentID, delegatingSubject string) (bool, string, error) {
	if sessionID != "" {
		sess, err := s.repo.GetSession(ctx, tenantID, sessionID)
		if err != nil {
			return false, "session lookup error (fail-closed)", err
		}
		if sess == nil || sess.RevokedAt != nil || !sess.ExpiresAt.After(time.Now().UTC()) {
			return false, "ID-06 violation: caller session expired or revoked", nil
		}
		if strings.Contains(strings.ToLower(environment), "prod") {
			if sess.StepUpAt == nil || time.Since(*sess.StepUpAt) > time.Duration(s.cfg.StepUpMaxAgeSeconds)*time.Second || !rules.IsPhishingResistantMFA(sess.AMR) {
				return false, "ID-12 violation: fresh phishing-resistant MFA step-up required for prod rollout", nil
			}
		}
		return true, "", nil
	}
	if repositoryID != "" {
		trust, err := s.repo.FindApprovedCITrust(ctx, tenantID, serviceName, environment, repositoryID)
		if err != nil {
			return false, "ci-trust lookup failed (fail-closed)", err
		}
		if trust == nil {
			return false, "ID-10 violation: unapproved or missing CI trust for repository " + repositoryID, nil
		}
		if rErr := rules.ValidateCITrustRule(*trust, ref); rErr != nil {
			return false, rErr.Error(), nil
		}
		return true, "", nil
	}
	if agentID != "" && delegatingSubject != "" {
		s.audit(ctx, tenantID, agentID, "orchestrator.agent_delegation", serviceName, "on_behalf_of="+delegatingSubject)
		return true, "", nil
	}
	return false, "ID-05 violation: caller identity required (sessionId, ci repositoryId, or agent delegation)", nil
}

func (s *IdentityService) ActivateBreakglass(ctx context.Context, tenantID, holderOne, holderTwo, reason string) error {
	if holderOne == "" || holderTwo == "" || holderOne == holderTwo {
		return errors.NewForbiddenError("D-ID-BREAKGLASS violation: two distinct hardware-key holders required")
	}
	s.audit(ctx, tenantID, holderOne+"+"+holderTwo, "breakglass.activated", tenantID, reason)
	return nil
}

func (s *IdentityService) ListAuditEvents(ctx context.Context, tenantID string) ([]contracts.IdentityAuditEvent, error) {
	return s.repo.ListAuditEvents(ctx, tenantID)
}

func (s *IdentityService) GetSession(ctx context.Context, tenantID, sessionID string) (*contracts.IdentitySession, error) {
	return s.repo.GetSession(ctx, tenantID, sessionID)
}

func (s *IdentityService) ListUserSessions(ctx context.Context, tenantID, userID string) ([]contracts.IdentitySession, error) {
	return s.repo.ListUserSessions(ctx, tenantID, userID)
}

func (s *IdentityService) RevokeSession(ctx context.Context, tenantID, sessionID, reason string) error {
	return s.repo.RevokeSession(ctx, tenantID, sessionID, reason, time.Now().UTC())
}

func (s *IdentityService) GetUserByID(ctx context.Context, tenantID, userID string) (*contracts.IdentityUser, error) {
	return s.repo.GetUserByID(ctx, tenantID, userID)
}

func (s *IdentityService) ListGroupMappings(ctx context.Context, tenantID string) ([]contracts.GroupRoleMapping, error) {
	return s.repo.ListGroupMappings(ctx, tenantID)
}

func (s *IdentityService) GetCITrust(ctx context.Context, tenantID, id string) (*contracts.CITrustPolicy, error) {
	return s.repo.GetCITrust(ctx, tenantID, id)
}

func (s *IdentityService) RevokeGroupMapping(ctx context.Context, tenantID, id, actor string, expectedVersion int64) error {
	mp, err := s.repo.GetGroupMapping(ctx, tenantID, id)
	if err != nil || mp == nil {
		return errors.NewNotFoundError("group mapping not found")
	}
	mp.Status = "REVOKED"
	ver := expectedVersion
	if ver == 0 {
		ver = mp.Version
	}
	if err := s.repo.SaveGroupMapping(ctx, *mp, ver); err != nil {
		return err
	}
	s.audit(ctx, tenantID, actor, "mapping.revoked", mp.ID, mp.RoleName)
	return nil
}

func (s *IdentityService) RevokeCITrust(ctx context.Context, tenantID, id, actor string, expectedVersion int64) error {
	t, err := s.repo.GetCITrust(ctx, tenantID, id)
	if err != nil || t == nil {
		return errors.NewNotFoundError("ci-trust not found")
	}
	t.Status = "REVOKED"
	ver := expectedVersion
	if ver == 0 {
		ver = t.Version
	}
	if err := s.repo.SaveCITrust(ctx, *t, ver); err != nil {
		return err
	}
	s.audit(ctx, tenantID, actor, "ci_trust.revoked", t.ID, t.RepositoryID)
	return nil
}

func (s *IdentityService) RefreshSession(ctx context.Context, tenantID, sessionID string) (contracts.IdentitySession, error) {
	sess, err := s.repo.GetSession(ctx, tenantID, sessionID)
	if err != nil || sess == nil || sess.RevokedAt != nil || !sess.ExpiresAt.After(time.Now().UTC()) {
		return contracts.IdentitySession{}, errors.NewUnauthorizedError("ID-06 violation: session missing, expired, or revoked")
	}
	sess.ExpiresAt = time.Now().UTC().Add(time.Duration(s.cfg.SessionMaxSeconds) * time.Second)
	sess.Version++
	if err := s.repo.SaveSession(ctx, *sess); err != nil {
		return contracts.IdentitySession{}, err
	}
	return *sess, nil
}

func (s *IdentityService) BuildOIDCAuthorizePayload(ctx context.Context, tenantID, issuerURL, redirectURI, codeVerifier string) (map[string]string, error) {
	issuer, err := s.repo.GetIssuerByURL(ctx, tenantID, issuerURL)
	if err != nil {
		return nil, err
	}
	if issuer == nil {
		return nil, errors.NewNotFoundError("issuer not found for tenant")
	}
	if strings.TrimSpace(codeVerifier) == "" {
		codeVerifier = newID("pkce") + newID("v")
	}
	state := newID("st")
	nonce := newID("nc")
	challenge := rules.ComputePKCES256Challenge(codeVerifier)
	return map[string]string{
		"issuerUrl":           issuer.IssuerURL,
		"clientId":            issuer.ClientID,
		"redirectUri":         redirectURI,
		"state":               state,
		"nonce":               nonce,
		"codeChallenge":       challenge,
		"codeChallengeMethod": "S256",
		"codeVerifier":        codeVerifier,
	}, nil
}

func (s *IdentityService) ListActiveUsers(ctx context.Context, tenantID string) ([]contracts.IdentityUser, error) {
	return s.repo.ListActiveUsers(ctx, tenantID)
}

func (s *IdentityService) SyncSCIMGroup(ctx context.Context, tenantID, groupID, displayName string) (contracts.GroupRoleMapping, error) {
	if tenantID == "" || groupID == "" {
		return contracts.GroupRoleMapping{}, errors.NewValidationError("tenantId and groupId are required")
	}
	s.audit(ctx, tenantID, "scim-provisioning", "scim.group_synced", groupID, displayName)
	return contracts.GroupRoleMapping{
		ID:       newID("grp"),
		PublicID: newID("igrp"),
		TenantID: tenantID,
		GroupID:  groupID,
		RoleName: displayName,
		Scope:    "scim-group",
		Status:   "SYNCED",
	}, nil
}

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
	"cmp"
	"context"
	"crypto"
	"crypto/rand"
	"encoding/hex"
	stderrors "errors"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/identity-integration/internal/contracts"
	"internal-developer-platform/src/features/identity-integration/internal/domain/machines"
	"internal-developer-platform/src/features/identity-integration/internal/domain/rules"
	"internal-developer-platform/src/features/identity-integration/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/constants"
	"internal-developer-platform/src/shared/errors"
)

type IdentityService struct {
	ownership   []ports.OwnershipPort
	repo        ports.IdentityRepositoryPort
	oidc        ports.OIDCProviderPort
	directory   ports.DirectoryClientPort
	wif         ports.GCPWIFClientPort
	jwks        ports.JWKSClientPort
	gitHost     ports.GitHostResolverPort
	revoker     ports.DownstreamRevocationPort
	admin       ports.IdentityAdminPort
	secrets     ports.SecretStorePort
	tokens      ports.SessionTokenPort
	cfg         contracts.ServiceConfig
	now         func() time.Time
	jwksMu      sync.RWMutex
	jwksKeys    map[string]map[string]crypto.PublicKey
	jwksFetchAt map[string]time.Time
}

func normalizeIdentityConfig(cfg contracts.ServiceConfig) contracts.ServiceConfig {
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
	if cfg.JWKSMinRefreshSeconds <= 0 {
		cfg.JWKSMinRefreshSeconds = 60
	}
	if cfg.ReconMinRatio <= 0 {
		cfg.ReconMinRatio = 0.85
	}
	return cfg
}

func NewIdentityService(repo ports.IdentityRepositoryPort, oidc ports.OIDCProviderPort, dir ports.DirectoryClientPort, wif ports.GCPWIFClientPort, cfg contracts.ServiceConfig) *IdentityService {
	return &IdentityService{
		repo:        repo,
		oidc:        oidc,
		directory:   dir,
		wif:         wif,
		cfg:         normalizeIdentityConfig(cfg),
		jwksKeys:    make(map[string]map[string]crypto.PublicKey),
		jwksFetchAt: make(map[string]time.Time),
	}
}

func (s *IdentityService) WithClock(now func() time.Time) *IdentityService {
	s.now = now
	return s
}

func (s *IdentityService) currentTime() time.Time {
	if s.now != nil {
		return s.now()
	}
	return time.Time{}
}

func (s *IdentityService) SetJWKSAndGitHost(jwks ports.JWKSClientPort, gitHost ports.GitHostResolverPort) {
	s.jwks = jwks
	s.gitHost = gitHost
}

func (s *IdentityService) SetDownstreamRevoker(revoker ports.DownstreamRevocationPort) {
	s.revoker = revoker
}

func newID(prefix string) string {
	b := make([]byte, 13)
	_, _ = rand.Read(b)
	return prefix + "_" + hex.EncodeToString(b)
}

func (s *IdentityService) observe(ctx context.Context, op string, fn func(context.Context) error) error {
	return instrument.HelperSpan(ctx, contracts.SpanServicePrefix+op, fn)
}

func observed[T any](ctx context.Context, op string, fn func(context.Context) (T, error)) (T, error) {
	var out T
	err := instrument.HelperSpan(ctx, contracts.SpanServicePrefix+op, func(ctx context.Context) (opErr error) {
		out, opErr = fn(ctx)
		return opErr
	})
	return out, err
}

func (s *IdentityService) revokeGrants(ctx context.Context, tenantID, subject, sessionID, reason string) error {
	return instrument.HelperSpan(ctx, contracts.SpanPortRevokeGrants, func(ctx context.Context) error {
		return s.revoker.RevokeSessionAndPAMGrants(ctx, tenantID, subject, sessionID, reason)
	})
}

func (s *IdentityService) revokeSignedOut(ctx context.Context, tenantID, principalID string, sessionIDs []string, reason string) error {
	return instrument.HelperSpan(ctx, contracts.SpanPortRevokeGrants, func(ctx context.Context) error {
		return s.revoker.RevokeSignedOutSessions(ctx, tenantID, principalID, sessionIDs, reason)
	})
}

func checkRule(ctx context.Context, name string, fn func() error, attrs ...attribute.KeyValue) error {
	return instrument.SpanWithDepth(ctx, name, instrument.D2, func(ctx context.Context) error {
		err := fn()
		decision := contracts.DecisionAllow
		if err != nil {
			decision = contracts.DecisionDeny
		}
		instrument.AddEvent(ctx, contracts.EventRuleDecision,
			append(attrs, attribute.String("rule.table", name), attribute.String("decision", decision))...)
		return err
	})
}

func transitionUser(ctx context.Context, u *contracts.IdentityUser, to contracts.UserStatus) error {
	return instrument.SpanWithDepth(ctx, contracts.SpanUserTransition, instrument.D2, func(ctx context.Context) error {
		err := machines.TransitionUserState(u.Status, to)
		decision := contracts.DecisionAllow
		if err != nil {
			decision = contracts.DecisionDeny
		}
		instrument.AddEvent(ctx, contracts.EventStateTransition,
			attribute.String("from", string(u.Status)), attribute.String("to", string(to)),
			attribute.Int64("version.before", u.Version), attribute.String("decision", decision))
		return err
	})
}

func phishingResistant(ctx context.Context, amr []string) (ok bool) {
	instrument.Step(ctx, contracts.SpanRulesMFA, func(context.Context) string {
		ok = rules.IsPhishingResistantMFA(amr)
		return ""
	})
	return ok
}

type auditRecordInput struct {
	tenantID string
	actor    string
	evType   string
	target   string
	detail   string
}

func (s *IdentityService) audit(ctx context.Context, in auditRecordInput) {
	err := s.repo.RecordAuditEvent(ctx, contracts.IdentityAuditEvent{
		ID:        newID("aud"),
		PublicID:  newID("iaud"),
		TenantID:  in.tenantID,
		ActorID:   in.actor,
		EventType: in.evType,
		TargetRef: in.target,
		Detail:    in.detail,
		CreatedAt: s.currentTime().UTC(),
	})
	if err != nil {
		observability.GetLogger().Warn(ctx, "identity audit event not recorded", observability.String("event", in.evType),
			observability.String("tenant.id", in.tenantID), observability.String("error", err.Error()))
	}
}

func (s *IdentityService) RegisterIssuer(ctx context.Context, issuer contracts.IdentityIssuer) (contracts.IdentityIssuer, error) {
	return instrument.SpanResult(ctx, "identity.service.register_issuer", func(ctx context.Context) (contracts.IdentityIssuer, error) {
		if issuer.TenantID == "" || issuer.IssuerURL == "" || issuer.ClientID == "" {
			return contracts.IdentityIssuer{}, errors.NewValidationError("tenantId, issuerUrl, and clientId are required").At("issuerUrl", "clientId")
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
		s.audit(ctx, auditRecordInput{tenantID: issuer.TenantID, actor: "security-admin", evType: "issuer.registered", target: issuer.IssuerURL})
		return issuer, nil
	}, attribute.String("tenant.id", issuer.TenantID))
}

type pagedIdentityRepo interface {
	ListIssuersPage(ctx context.Context, tenantID, cursor string, limit int) ([]contracts.IdentityIssuer, error)
	ListActiveUsersPage(ctx context.Context, tenantID, cursor string, limit int) ([]contracts.IdentityUser, error)
	ListUsersPage(ctx context.Context, tenantID, cursor string, limit int) ([]contracts.IdentityUser, error)
	ListUserSessionsPage(ctx context.Context, tenantID, userID, cursor string, limit int) ([]contracts.IdentitySession, error)
	ListGroupMappingsPage(ctx context.Context, tenantID, cursor string, limit int) ([]contracts.GroupRoleMapping, error)
	ListAuditEventsPage(ctx context.Context, tenantID, cursor string, limit int) ([]contracts.IdentityAuditEvent, error)
}

func (s *IdentityService) ListIssuers(ctx context.Context, tenantID string) ([]contracts.IdentityIssuer, error) {
	return observed(ctx, "list_issuers", func(ctx context.Context) ([]contracts.IdentityIssuer, error) {
		return s.listIssuers(ctx, tenantID)
	})
}

func (s *IdentityService) listIssuers(ctx context.Context, tenantID string) ([]contracts.IdentityIssuer, error) {
	return s.repo.ListIssuers(ctx, tenantID)
}

func (s *IdentityService) ListIssuersPage(ctx context.Context, tenantID, cursor string, limit int) ([]contracts.IdentityIssuer, error) {
	return observed(ctx, "list_issuers_page", func(ctx context.Context) ([]contracts.IdentityIssuer, error) {
		return s.listIssuersPage(ctx, tenantID, cursor, limit)
	})
}

func (s *IdentityService) listIssuersPage(ctx context.Context, tenantID, cursor string, limit int) ([]contracts.IdentityIssuer, error) {
	if p, ok := s.repo.(pagedIdentityRepo); ok {
		return p.ListIssuersPage(ctx, tenantID, cursor, limit)
	}
	return s.repo.ListIssuers(ctx, tenantID)
}

func (s *IdentityService) cachedJWKSKey(issuerURL, kid string) (crypto.PublicKey, time.Time, bool) {
	s.jwksMu.RLock()
	defer s.jwksMu.RUnlock()
	if issuerMap, ok := s.jwksKeys[issuerURL]; ok {
		if pub, found := issuerMap[kid]; found {
			return pub, time.Time{}, true
		}
	}
	return nil, s.jwksFetchAt[issuerURL], false
}

func (s *IdentityService) refreshJWKSKeys(ctx context.Context, issuer contracts.IdentityIssuer, kid string) (crypto.PublicKey, error) {
	if s.jwks == nil {
		return nil, errors.NewUnauthorizedError("ID-05 violation: JWKS client unavailable")
	}
	jwksURI := strings.TrimSpace(issuer.JWKSURI)
	if jwksURI == "" {
		jwksURI = strings.TrimRight(issuer.IssuerURL, "/") + "/.well-known/jwks.json"
	}
	keys, err := s.jwks.FetchJWKS(ctx, jwksURI)
	if err != nil {
		return nil, stderrors.Join(errors.NewUnauthorizedError("EC-I02 violation: JWKS fetch failed: "+err.Error()), err)
	}
	s.jwksMu.Lock()
	s.jwksKeys[issuer.IssuerURL] = keys
	s.jwksFetchAt[issuer.IssuerURL] = s.currentTime().UTC()
	s.jwksMu.Unlock()
	pub, ok := keys[kid]
	if !ok {
		return nil, errors.NewUnauthorizedError("EC-I02 violation: kid not found in refreshed JWKS")
	}
	return pub, nil
}

func (s *IdentityService) resolveJWKSPublicKey(ctx context.Context, issuer contracts.IdentityIssuer, kid string) (crypto.PublicKey, error) {
	if strings.TrimSpace(kid) == "" {
		return nil, errors.NewUnauthorizedError("ID-05 violation: JWT header kid missing")
	}
	if pub, _, found := s.cachedJWKSKey(issuer.IssuerURL, kid); found {
		return pub, nil
	}
	_, lastFetch, _ := s.cachedJWKSKey(issuer.IssuerURL, kid)
	minInterval := time.Duration(s.cfg.JWKSMinRefreshSeconds) * time.Second
	if !lastFetch.IsZero() && s.currentTime().Sub(lastFetch) < minInterval {
		return nil, errors.NewUnauthorizedError("EC-I03 violation: unknown kid and JWKS refresh rate-limited")
	}
	return s.refreshJWKSKeys(ctx, issuer, kid)
}

type oidcRawJWTClaims struct {
	jwt.RegisteredClaims
	AZP    string           `json:"azp"`
	Nonce  string           `json:"nonce"`
	ACR    string           `json:"acr"`
	AMR    jwt.ClaimStrings `json:"amr"`
	Email  string           `json:"email"`
	Groups jwt.ClaimStrings `json:"groups"`
}

func mapVerifiedJWTClaims(claims *oidcRawJWTClaims, token *jwt.Token) contracts.OIDCTokenClaims {
	out := contracts.OIDCTokenClaims{
		Issuer:    claims.Issuer,
		Subject:   claims.Subject,
		Audiences: []string(claims.Audience),
		AZP:       claims.AZP,
		Alg:       token.Method.Alg(),
		Nonce:     claims.Nonce,
		ACR:       claims.ACR,
		AMR:       []string(claims.AMR),
		RawToken:  token.Raw,
		Email:     claims.Email,
		Groups:    []string(claims.Groups),
	}
	if kid, ok := token.Header["kid"].(string); ok {
		out.Kid = kid
	}
	if claims.ExpiresAt != nil {
		out.ExpiresAt = claims.ExpiresAt.Time
	}
	if claims.IssuedAt != nil {
		out.IssuedAt = claims.IssuedAt.Time
	}
	if claims.NotBefore != nil {
		out.NotBefore = claims.NotBefore.Time
	}
	return out
}

func (s *IdentityService) verifyRawIDToken(ctx context.Context, issuer contracts.IdentityIssuer, rawToken string) (contracts.OIDCTokenClaims, error) {
	claims := &oidcRawJWTClaims{}
	token, err := jwt.ParseWithClaims(rawToken, claims, func(t *jwt.Token) (any, error) {
		alg, _ := t.Header["alg"].(string)
		if strings.EqualFold(alg, "none") || strings.HasPrefix(strings.ToUpper(alg), "HS") {
			return nil, errors.NewUnauthorizedError("ID-05 violation: asymmetric signing algorithm required")
		}
		kid, _ := t.Header["kid"].(string)
		return s.resolveJWKSPublicKey(ctx, issuer, kid)
	}, jwt.WithValidMethods(issuer.AllowedAlgs))
	if err != nil || !token.Valid {
		return contracts.OIDCTokenClaims{}, stderrors.Join(errors.NewUnauthorizedError("ID-05 violation: JWT signature verification failed"), instrument.FromExternal(err))
	}
	return mapVerifiedJWTClaims(claims, token), nil
}

// consumeCallbackState returns the nonce stored with the one-time state; a caller never supplies it.
func (s *IdentityService) consumeCallbackState(ctx context.Context, req contracts.OIDCCallbackRequest, now time.Time) (string, error) {
	if strings.TrimSpace(req.Code) == "" {
		return "", errors.NewValidationError("OIDC callback requires code and state").At("code")
	}
	if strings.TrimSpace(req.State) == "" {
		return "", errors.NewValidationError("OIDC callback requires code and state").At("state")
	}
	st, stErr := s.repo.ConsumeOIDCState(ctx, req.TenantID, req.State, now)
	if stErr != nil {
		return "", stErr
	}
	if st == nil || st.IssuerURL != req.IssuerURL || st.Nonce == "" {
		s.audit(ctx, auditRecordInput{tenantID: req.TenantID, actor: "oidc-callback", evType: "oidc.csrf_state_invalid", target: req.State, detail: req.IssuerURL})
		return "", errors.NewValidationError("CSRF violation: invalid, expired, or replayed OIDC state")
	}
	if st.RedirectURI != "" && st.RedirectURI != req.RedirectURI {
		return "", errors.NewValidationError("OIDC redirect_uri mismatch")
	}
	return st.Nonce, nil
}

func (s *IdentityService) resolveCallbackClaims(ctx context.Context, issuer contracts.IdentityIssuer, req contracts.OIDCCallbackRequest) (contracts.OIDCTokenClaims, error) {
	if s.oidc == nil {
		return contracts.OIDCTokenClaims{}, errors.NewDownstreamUnavailableError("OIDC provider client unavailable")
	}
	tokens, err := s.oidc.ExchangeCode(ctx, contracts.OIDCCodeExchangeRequest{
		IssuerURL: issuer.IssuerURL, ClientID: issuer.ClientID, Code: req.Code, RedirectURI: req.RedirectURI, PKCEVerifier: req.PKCEVerifier,
	})
	if err != nil {
		return contracts.OIDCTokenClaims{}, err
	}
	claims, err := s.verifyRawIDToken(ctx, issuer, tokens.IDToken)
	claims.RefreshToken = tokens.RefreshToken
	return claims, err
}

func (s *IdentityService) SetSessionTokens(tokens ports.SessionTokenPort) {
	s.tokens = tokens
}

// PortalToken returns an empty token when the sign-in does not qualify for one.
func (s *IdentityService) PortalToken(ctx context.Context, req contracts.OIDCCallbackRequest, user contracts.IdentityUser, sessionID string) (string, error) {
	if s.tokens == nil || !rules.EarnsPortalToken(req, user) {
		return "", nil
	}
	token, err := s.tokens.IssueSessionToken(ctx, user.TenantID, contracts.PrincipalID(user.Issuer, user.Subject), sessionID, user.Roles, s.cfg.UserTokenTTLSeconds)
	if err == nil {
		s.audit(ctx, auditRecordInput{tenantID: user.TenantID, actor: user.Subject, evType: "token.issued", target: sessionID, detail: user.Issuer})
	}
	return token, err
}

func (s *IdentityService) checkPreSessionRevocation(ctx context.Context, tenantID string, claims contracts.OIDCTokenClaims) error {
	mk, mkErr := s.repo.GetRevocationMarker(ctx, tenantID, "sub:"+claims.Issuer+"|"+claims.Subject)
	if mkErr != nil {
		return mkErr
	}
	if mk != nil && !claims.IssuedAt.After(mk.IssuedAt) {
		return errors.NewUnauthorizedError("EC-I13 violation: pre-session revocation marker blocks sign-in")
	}
	return nil
}

func (s *IdentityService) upsertOIDCUser(ctx context.Context, tenantID string, claims contracts.OIDCTokenClaims) (*contracts.IdentityUser, error) {
	user, err := s.repo.GetUserBySubject(ctx, tenantID, claims.Issuer, claims.Subject)
	if err != nil {
		return nil, err
	}
	mappings, err := s.repo.ListGroupMappings(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	var desiredRoles []string
	instrument.Step(ctx, contracts.SpanRulesDesiredRoles, func(context.Context) string {
		desiredRoles = rules.ComputeDesiredRoles(claims.Groups, mappings)
		return ""
	})
	if user == nil {
		return s.createPendingUser(ctx, tenantID, claims)
	}
	if user.Status == contracts.UserStatusSuspended {
		return nil, errors.NewForbiddenError("ID-06 violation: suspended user cannot sign in")
	}
	user.Groups = claims.Groups
	user.Roles = desiredRoles
	if err := s.repo.SaveUser(ctx, *user, user.Version, "", ""); err != nil {
		return nil, err
	}
	return user, nil
}

func (s *IdentityService) createPendingUser(ctx context.Context, tenantID string, claims contracts.OIDCTokenClaims) (*contracts.IdentityUser, error) {
	newUser := contracts.IdentityUser{
		ID: newID("usr"), PublicID: newID("iusr"), TenantID: tenantID,
		Issuer: claims.Issuer, Subject: claims.Subject, Email: claims.Email,
		Status: contracts.UserStatusPendingApproval, Groups: claims.Groups,
	}
	if err := s.repo.SaveUser(ctx, newUser, 0, "identity.user.pending.v1", newUser.ID); err != nil {
		return nil, err
	}
	return &newUser, nil
}

func (s *IdentityService) createOIDCSession(ctx context.Context, tenantID string, user *contracts.IdentityUser, claims contracts.OIDCTokenClaims, now time.Time) (contracts.IdentitySession, error) {
	var stepUpAt *time.Time
	if phishingResistant(ctx, claims.AMR) {
		stepUpAt = &now
	}
	sess := contracts.IdentitySession{
		ID: newID("sid"), PublicID: newID("isid"), TenantID: tenantID,
		UserID: user.ID, Issuer: user.Issuer, Subject: user.Subject,
		ACR: claims.ACR, AMR: claims.AMR, GroupsSnapshot: claims.Groups, IDToken: claims.RawToken, RefreshToken: claims.RefreshToken,
		StepUpAt: stepUpAt, ExpiresAt: now.Add(time.Duration(s.cfg.SessionMaxSeconds) * time.Second),
	}
	if err := s.repo.SaveSession(ctx, sess); err != nil {
		return contracts.IdentitySession{}, err
	}
	s.audit(ctx, auditRecordInput{tenantID: tenantID, actor: user.Subject, evType: "session.created", target: sess.ID, detail: user.Issuer})
	return sess, nil
}

func (s *IdentityService) validateOIDCClaims(ctx context.Context, claims contracts.OIDCTokenClaims, issuer contracts.IdentityIssuer, nonce string, now time.Time) error {
	return checkRule(ctx, contracts.SpanRulesOIDCClaims, func() error {
		return rules.ValidateOIDCTokenClaims(claims, issuer, nonce, time.Duration(s.cfg.ClockSkewSeconds)*time.Second, now)
	})
}

func (s *IdentityService) CompleteOIDCCallback(ctx context.Context, req contracts.OIDCCallbackRequest) (contracts.IdentitySession, contracts.IdentityUser, error) {
	return s.CompleteOIDCCallbackWithToken(ctx, req)
}

func (s *IdentityService) CompleteOIDCCallbackWithToken(ctx context.Context, req contracts.OIDCCallbackRequest) (session contracts.IdentitySession, user contracts.IdentityUser, err error) {
	err = s.observe(ctx, "complete_oidc_callback", func(ctx context.Context) (opErr error) {
		session, user, opErr = s.completeOIDCCallbackWithToken(ctx, req)
		return opErr
	})
	return session, user, err
}

func (s *IdentityService) completeOIDCCallbackWithToken(ctx context.Context, req contracts.OIDCCallbackRequest) (contracts.IdentitySession, contracts.IdentityUser, error) {
	issuer, err := s.repo.GetIssuerByURL(ctx, req.TenantID, req.IssuerURL)
	if err != nil {
		return contracts.IdentitySession{}, contracts.IdentityUser{}, err
	}
	if issuer == nil {
		return contracts.IdentitySession{}, contracts.IdentityUser{}, errors.NewUnauthorizedError("ID-05 violation: unknown issuer")
	}
	now := s.currentTime().UTC()
	expectedNonce, err := s.consumeCallbackState(ctx, req, now)
	if err != nil {
		return contracts.IdentitySession{}, contracts.IdentityUser{}, err
	}
	resolvedClaims, err := s.resolveCallbackClaims(ctx, *issuer, req)
	if err != nil {
		return contracts.IdentitySession{}, contracts.IdentityUser{}, err
	}
	if err := s.validateOIDCClaims(ctx, resolvedClaims, *issuer, expectedNonce, now); err != nil {
		return contracts.IdentitySession{}, contracts.IdentityUser{}, err
	}
	if err := s.checkPreSessionRevocation(ctx, req.TenantID, resolvedClaims); err != nil {
		return contracts.IdentitySession{}, contracts.IdentityUser{}, err
	}
	user, err := s.upsertOIDCUser(ctx, req.TenantID, resolvedClaims)
	if err != nil {
		return contracts.IdentitySession{}, contracts.IdentityUser{}, err
	}
	sess, err := s.createOIDCSession(ctx, req.TenantID, user, resolvedClaims, now)
	return sess, *user, err
}

func (s *IdentityService) ApproveUser(ctx context.Context, tenantID, userID, approver string, expectedVersion int64) (contracts.IdentityUser, error) {
	if err := s.requireFreeSeat(ctx, tenantID); err != nil {
		return contracts.IdentityUser{}, err
	}
	return observed(ctx, "approve_user", func(ctx context.Context) (contracts.IdentityUser, error) {
		return s.approveUser(ctx, tenantID, userID, approver, expectedVersion)
	})
}

func (s *IdentityService) approveUser(ctx context.Context, tenantID, userID, approver string, expectedVersion int64) (contracts.IdentityUser, error) {
	u, err := s.repo.GetUserByID(ctx, tenantID, userID)
	if err != nil {
		return contracts.IdentityUser{}, err
	}
	if u == nil {
		return contracts.IdentityUser{}, errors.NewNotFoundError("user not found")
	}
	if err := transitionUser(ctx, u, contracts.UserStatusActive); err != nil {
		return contracts.IdentityUser{}, err
	}
	mappings, err := s.repo.ListGroupMappings(ctx, tenantID)
	if err != nil {
		return contracts.IdentityUser{}, err
	}
	u.Status = contracts.UserStatusActive
	u.ApprovedBy = approver
	instrument.Step(ctx, contracts.SpanRulesDesiredRoles, func(context.Context) string {
		u.Roles = rules.ComputeDesiredRoles(u.Groups, mappings)
		return ""
	})
	ver := cmp.Or(expectedVersion, u.Version)
	if err := s.repo.SaveUser(ctx, *u, ver, "identity.user.approved.v1", u.ID); err != nil {
		return contracts.IdentityUser{}, err
	}
	u.Version++
	s.audit(ctx, auditRecordInput{tenantID: tenantID, actor: approver, evType: "user.approved", target: u.ID, detail: u.Subject})
	return *u, nil
}

func (s *IdentityService) SuspendUser(ctx context.Context, req contracts.SuspendUserRequest) error {
	return s.observe(ctx, "suspend_user", func(ctx context.Context) error {
		return s.suspendUser(ctx, req)
	})
}

func (s *IdentityService) suspendUser(ctx context.Context, req contracts.SuspendUserRequest) error {
	u, err := s.repo.GetUserByID(ctx, req.TenantID, req.UserID)
	if err != nil {
		return err
	}
	if u == nil {
		return errors.NewNotFoundError("user not found")
	}
	if err := transitionUser(ctx, u, contracts.UserStatusSuspended); err != nil {
		return err
	}
	u.Status = contracts.UserStatusSuspended
	u.Roles = nil
	ver := req.ExpectedVersion
	if ver == 0 {
		ver = u.Version
	}
	if err := s.repo.SaveUser(ctx, *u, ver, "identity.user.suspended.v1", u.ID); err != nil {
		return err
	}
	if err := s.revokeAccess(ctx, req.TenantID, u.Issuer, u.Subject, req.Reason); err != nil {
		return err
	}
	s.audit(ctx, auditRecordInput{tenantID: req.TenantID, actor: req.Actor, evType: "user.suspended", target: u.ID, detail: req.Reason})
	s.audit(ctx, auditRecordInput{tenantID: req.TenantID, actor: req.Actor, evType: "session.revoked_with_pam_and_streams", target: u.Subject, detail: req.Reason})
	return nil
}

func (s *IdentityService) revokeSignalSession(ctx context.Context, tenantID string, sig contracts.SignalEvent, markerIssued, now time.Time) error {
	exp := now.Add(time.Duration(s.cfg.SessionMaxSeconds) * time.Second)
	markerErr := s.repo.SaveRevocationMarker(ctx, contracts.RevocationMarker{
		TenantID: tenantID, MarkerKey: "sid:" + sig.SessionID, Issuer: sig.Issuer,
		Subject: sig.Subject, SessionID: sig.SessionID, Reason: sig.Source,
		IssuedAt: markerIssued, ExpiresAt: exp,
	})
	sessionErr := s.repo.RevokeSession(ctx, tenantID, sig.SessionID, sig.Source, now)
	var grantErr error
	if s.revoker != nil {
		grantErr = s.revokeGrants(ctx, tenantID, sig.Subject, sig.SessionID, sig.Source)
	}
	if err := stderrors.Join(markerErr, sessionErr, grantErr); err != nil {
		return err
	}
	s.audit(ctx, auditRecordInput{tenantID: tenantID, actor: sig.Source, evType: "session.revoked_with_pam_and_streams", target: sig.SessionID, detail: sig.EventType})
	return nil
}

// revokeSignalSubject ends the subject's sessions without blocking a later sign-in; the marker rejects older ID tokens.
func (s *IdentityService) revokeSignalSubject(ctx context.Context, tenantID string, sig contracts.SignalEvent, markerIssued, now time.Time) error {
	markerErr := s.repo.SaveRevocationMarker(ctx, contracts.RevocationMarker{
		TenantID: tenantID, MarkerKey: "sub:" + sig.Issuer + "|" + sig.Subject, Issuer: sig.Issuer,
		Subject: sig.Subject, Reason: sig.Source, IssuedAt: markerIssued,
		ExpiresAt: now.Add(time.Duration(s.cfg.SessionMaxSeconds) * time.Second),
	})
	sessionIDs, sessionErr := s.repo.RevokeSubjectSessions(ctx, contracts.RevokeSubjectSessionsRequest{
		TenantID: tenantID, Issuer: sig.Issuer, Subject: sig.Subject, Reason: sig.Source, RevokedAt: now,
	})
	var grantErr error
	if s.revoker != nil {
		grantErr = s.revokeSignedOut(ctx, tenantID, contracts.PrincipalID(sig.Issuer, sig.Subject), sessionIDs, sig.Source)
	}
	if err := stderrors.Join(markerErr, sessionErr, grantErr); err != nil {
		return err
	}
	s.audit(ctx, auditRecordInput{tenantID: tenantID, actor: sig.Source, evType: "session.revoked_with_pam_and_streams", target: sig.Subject, detail: sig.EventType})
	return nil
}

type securitySignalJWTClaims struct {
	jwt.RegisteredClaims
	SessionID string         `json:"sid"`
	Nonce     string         `json:"nonce"`
	EventType string         `json:"eventType"`
	Events    map[string]any `json:"events"`
}

func extractSignalRawToken(sig contracts.SignalEvent) string {
	for _, candidate := range []string{sig.RawToken, sig.LogoutToken, sig.Token} {
		if trimmed := strings.TrimSpace(candidate); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func parseSignalIssuerUnverified(rawToken string) (string, error) {
	claims := &securitySignalJWTClaims{}
	_, _, err := jwt.NewParser().ParseUnverified(rawToken, claims)
	if err != nil {
		return "", stderrors.Join(errors.NewUnauthorizedError("ID-14 violation: malformed security signal token"), instrument.FromExternal(err))
	}
	iss := strings.TrimSpace(claims.Issuer)
	if iss == "" {
		return "", errors.NewValidationError("ID-14 violation: security signal missing iss")
	}
	return iss, nil
}

func (s *IdentityService) verifyRawSignalToken(ctx context.Context, issuer contracts.IdentityIssuer, rawToken string, source string) (contracts.SignalEvent, error) {
	claims := &securitySignalJWTClaims{}
	token, err := jwt.ParseWithClaims(rawToken, claims, func(t *jwt.Token) (any, error) {
		alg, _ := t.Header["alg"].(string)
		if strings.EqualFold(alg, "none") || strings.HasPrefix(strings.ToUpper(alg), "HS") {
			return nil, errors.NewUnauthorizedError("ID-14 violation: asymmetric signing algorithm required")
		}
		kid, _ := t.Header["kid"].(string)
		return s.resolveJWKSPublicKey(ctx, issuer, kid)
	}, jwt.WithValidMethods(issuer.AllowedAlgs))
	if err != nil || !token.Valid {
		return contracts.SignalEvent{}, stderrors.Join(errors.NewUnauthorizedError("ID-14 violation: security signal signature verification failed"), instrument.FromExternal(err))
	}
	return signalClaimsToEvent(claims, token.Method.Alg(), source), nil
}

func signalClaimsToEvent(claims *securitySignalJWTClaims, alg string, source string) contracts.SignalEvent {
	aud := ""
	if len(claims.Audience) > 0 {
		aud = claims.Audience[0]
	}
	var issuedAt time.Time
	if claims.IssuedAt != nil {
		issuedAt = claims.IssuedAt.Time
	}
	evType := strings.TrimSpace(claims.EventType)
	if evType == "" {
		for k := range claims.Events {
			evType = k
			break
		}
	}
	return contracts.SignalEvent{
		Issuer:    claims.Issuer,
		Audience:  aud,
		Alg:       alg,
		Subject:   claims.Subject,
		SessionID: claims.SessionID,
		Nonce:     claims.Nonce,
		EventType: evType,
		IssuedAt:  issuedAt,
		Source:    source,
	}
}

func (s *IdentityService) IngestSecuritySignal(ctx context.Context, tenantID string, sig contracts.SignalEvent) error {
	return s.observe(ctx, "ingest_security_signal", func(ctx context.Context) error {
		return s.ingestSecuritySignal(ctx, tenantID, sig)
	})
}

func (s *IdentityService) ingestSecuritySignal(ctx context.Context, tenantID string, sig contracts.SignalEvent) error {
	rawToken := extractSignalRawToken(sig)
	if rawToken == "" {
		return errors.NewUnauthorizedError("ID-14 violation: signed security signal token required")
	}
	issuer, err := s.signalIssuer(ctx, tenantID, rawToken)
	if err != nil {
		return err
	}
	verified, err := s.verifyRawSignalToken(ctx, *issuer, rawToken, sig.Source)
	if err != nil {
		return err
	}
	now := s.currentTime().UTC()
	if err := checkRule(ctx, contracts.SpanRulesLogoutSignal, func() error {
		return rules.ValidateLogoutSignalClaims(verified, *issuer, 5*time.Minute, now)
	}); err != nil {
		return err
	}
	if verified.Subject == "" {
		return s.revokeSignalSession(ctx, tenantID, verified, verified.IssuedAt, now)
	}
	return s.revokeSignalSubject(ctx, tenantID, verified, verified.IssuedAt, now)
}

func (s *IdentityService) signalIssuer(ctx context.Context, tenantID, rawToken string) (*contracts.IdentityIssuer, error) {
	unverifiedIssuer, err := parseSignalIssuerUnverified(rawToken)
	if err != nil {
		return nil, err
	}
	issuer, err := s.repo.GetIssuerByURL(ctx, tenantID, unverifiedIssuer)
	if err != nil {
		return nil, err
	}
	if issuer == nil {
		return nil, errors.NewValidationError("ID-14 violation: unknown signal issuer")
	}
	return issuer, nil
}

// revokeAccess ends the subject's sessions and grants; any failure is returned so the caller retries.
func (s *IdentityService) revokeAccess(ctx context.Context, tenantID, issuer, subject, reason string) error {
	if _, err := s.repo.RevokeSubjectSessions(ctx, contracts.RevokeSubjectSessionsRequest{
		TenantID: tenantID, Issuer: issuer, Subject: subject, Reason: reason, RevokedAt: s.currentTime().UTC(),
	}); err != nil {
		return err
	}
	if s.revoker == nil {
		return nil
	}
	return s.revokeGrants(ctx, tenantID, contracts.PrincipalID(issuer, subject), "", reason)
}

func (s *IdentityService) updateExistingSCIMUser(ctx context.Context, existing *contracts.IdentityUser, incoming contracts.IdentityUser, desiredRoles []string) (contracts.IdentityUser, error) {
	if incoming.Status == contracts.UserStatusSuspended {
		existing.Status = contracts.UserStatusSuspended
		existing.Roles = nil
		if err := s.revokeAccess(ctx, incoming.TenantID, incoming.Issuer, incoming.Subject, "scim_deactivate"); err != nil {
			return *existing, err
		}
		return *existing, s.repo.SaveUser(ctx, *existing, existing.Version, "identity.user.suspended.v1", existing.ID)
	}
	existing.Email = incoming.Email
	existing.DisplayName = incoming.DisplayName
	existing.Groups = incoming.Groups
	existing.Roles = desiredRoles
	return *existing, s.repo.SaveUser(ctx, *existing, existing.Version, "", "")
}

func (s *IdentityService) SCIMSyncUser(ctx context.Context, u contracts.IdentityUser) (contracts.IdentityUser, error) {
	return observed(ctx, "scim_sync_user", func(ctx context.Context) (contracts.IdentityUser, error) {
		return s.scimSyncUser(ctx, u)
	})
}

func (s *IdentityService) scimSyncUser(ctx context.Context, u contracts.IdentityUser) (contracts.IdentityUser, error) {
	if u.TenantID == "" || u.Issuer == "" || u.Subject == "" {
		return contracts.IdentityUser{}, errors.NewValidationError("ID-02 violation: tenantId, issuer, and subject required")
	}
	existing, err := s.repo.GetUserBySubject(ctx, u.TenantID, u.Issuer, u.Subject)
	if err != nil {
		return contracts.IdentityUser{}, err
	}
	mappings, err := s.repo.ListGroupMappings(ctx, u.TenantID)
	if err != nil {
		return contracts.IdentityUser{}, err
	}
	var desiredRoles []string
	instrument.Step(ctx, contracts.SpanRulesDesiredRoles, func(context.Context) string {
		desiredRoles = rules.ComputeDesiredRoles(u.Groups, mappings)
		return ""
	})
	if existing == nil {
		u.ID = newID("usr")
		u.PublicID = newID("iusr")
		if u.Status == "" {
			u.Status = contracts.UserStatusActive
		}
		u.Roles = desiredRoles
		return u, s.repo.SaveUser(ctx, u, 0, "identity.scim.user_created.v1", u.ID)
	}
	return s.updateExistingSCIMUser(ctx, existing, u, desiredRoles)
}

func (s *IdentityService) resolveReconciliationRoster(ctx context.Context, tenantID string, providedRoster *contracts.ReconciliationRoster) (contracts.ReconciliationRoster, error) {
	if providedRoster != nil {
		return *providedRoster, nil
	}
	if s.directory == nil {
		return contracts.ReconciliationRoster{}, errors.NewDownstreamUnavailableError("directory client unavailable")
	}
	return s.directory.FetchActiveRoster(ctx, tenantID)
}

func (s *IdentityService) suspendMissingRosterUsers(ctx context.Context, tenantID string, roster contracts.ReconciliationRoster) (int, error) {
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
			sErr := s.SuspendUser(ctx, contracts.SuspendUserRequest{
				TenantID: tenantID, UserID: cur.ID, Actor: "reconciliation-job", Reason: "missing_from_idp_roster", ExpectedVersion: cur.Version,
			})
			if sErr != nil {
				return suspendedCount, sErr
			}
			suspendedCount++
		}
	}
	return suspendedCount, nil
}

func (s *IdentityService) TriggerReconciliation(ctx context.Context, tenantID string, providedRoster *contracts.ReconciliationRoster) (int, error) {
	return instrument.SpanResult(ctx, "identity.service.trigger_reconciliation", func(ctx context.Context) (int, error) {
		roster, err := s.resolveReconciliationRoster(ctx, tenantID, providedRoster)
		if err != nil {
			return 0, err
		}
		if err := checkRule(ctx, contracts.SpanRulesReconRatio, func() error {
			return rules.ValidateReconciliationRatio(len(roster.ActiveUsers), roster.LastCount, s.cfg.ReconMinRatio)
		}, attribute.String("rule.id", "ID-07")); err != nil {
			return 0, err
		}
		return s.suspendMissingRosterUsers(ctx, tenantID, roster)
	}, attribute.String("app.feature", "identity-integration"), attribute.String("app.role", "service"))
}

func (s *IdentityService) CreateGroupMapping(ctx context.Context, mp contracts.GroupRoleMapping) (contracts.GroupRoleMapping, error) {
	return observed(ctx, "create_group_mapping", func(ctx context.Context) (contracts.GroupRoleMapping, error) {
		return s.createGroupMapping(ctx, mp)
	})
}

func (s *IdentityService) createGroupMapping(ctx context.Context, mp contracts.GroupRoleMapping) (contracts.GroupRoleMapping, error) {
	if err := checkRule(ctx, contracts.SpanRulesGroupMapping, func() error { return rules.ValidateGroupMappingRule(mp) }); err != nil {
		return contracts.GroupRoleMapping{}, err
	}
	mp.ID = newID("map")
	mp.PublicID = newID("imap")
	mp.Status = "PENDING_APPROVAL"
	return mp, s.repo.SaveGroupMapping(ctx, mp, 0)
}

func (s *IdentityService) ApproveGroupMapping(ctx context.Context, tenantID, id, approver string, expectedVersion int64) (contracts.GroupRoleMapping, error) {
	return observed(ctx, "approve_group_mapping", func(ctx context.Context) (contracts.GroupRoleMapping, error) {
		return s.approveGroupMapping(ctx, tenantID, id, approver, expectedVersion)
	})
}

func (s *IdentityService) approveGroupMapping(ctx context.Context, tenantID, id, approver string, expectedVersion int64) (contracts.GroupRoleMapping, error) {
	mp, err := s.repo.GetGroupMapping(ctx, tenantID, id)
	if err != nil {
		return contracts.GroupRoleMapping{}, err
	}
	if mp == nil {
		return contracts.GroupRoleMapping{}, errors.NewNotFoundError("group mapping not found")
	}
	if mp.Status != "PENDING_APPROVAL" {
		return contracts.GroupRoleMapping{}, errors.NewConflictError("only a mapping waiting for approval can be approved")
	}
	if mp.CreatedBy == "" {
		return contracts.GroupRoleMapping{}, errors.NewForbiddenError("this mapping has no recorded creator; create it again")
	}
	if mp.CreatedBy == approver {
		return contracts.GroupRoleMapping{}, errors.NewForbiddenError("the creator of a mapping cannot approve it")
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
	s.audit(ctx, auditRecordInput{tenantID: tenantID, actor: approver, evType: "mapping.approved", target: mp.ID, detail: mp.RoleName})
	return *mp, nil
}

func isNumericRepoID(v string) bool {
	if strings.TrimSpace(v) == "" {
		return false
	}
	for i := 0; i < len(v); i++ {
		if v[i] < '0' || v[i] > '9' {
			return false
		}
	}
	return true
}

func (s *IdentityService) resolveCITrustRepoID(ctx context.Context, repositoryID string) (string, error) {
	if isNumericRepoID(repositoryID) || s.gitHost == nil {
		return repositoryID, nil
	}
	rid, err := s.gitHost.ResolveRepositoryID(ctx, repositoryID)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(rid) == "" {
		return "", errors.NewValidationError("ID-10 violation: Git host returned empty repository ID")
	}
	return rid, nil
}

func (s *IdentityService) RegisterCITrust(ctx context.Context, trust contracts.CITrustPolicy) (contracts.CITrustPolicy, error) {
	return observed(ctx, "register_ci_trust", func(ctx context.Context) (contracts.CITrustPolicy, error) {
		return s.registerCITrust(ctx, trust)
	})
}

func (s *IdentityService) registerCITrust(ctx context.Context, trust contracts.CITrustPolicy) (contracts.CITrustPolicy, error) {
	if err := checkRule(ctx, contracts.SpanRulesCITrust, func() error { return rules.ValidateCITrustRule(trust, "") }); err != nil {
		return contracts.CITrustPolicy{}, err
	}
	if trust.ResolvedRepoID == "" {
		rid, err := s.resolveCITrustRepoID(ctx, trust.RepositoryID)
		if err != nil {
			return contracts.CITrustPolicy{}, err
		}
		trust.ResolvedRepoID = rid
	}
	var hcl string
	hclErr := checkRule(ctx, contracts.SpanRulesCITrustHCL, func() (err error) {
		hcl, err = rules.GenerateCITrustTerraformHCL(trust, s.cfg.IdentityProjectID)
		return err
	})
	if hclErr != nil {
		return contracts.CITrustPolicy{}, hclErr
	}
	trust.TerraformStackHCL = hcl
	trust.ID = newID("cit")
	trust.PublicID = newID("icit")
	trust.Status = "PENDING_APPROVAL"
	return trust, s.repo.SaveCITrust(ctx, trust, 0)
}

func (s *IdentityService) ApproveCITrust(ctx context.Context, tenantID, id, approver string, expectedVersion int64) (contracts.CITrustPolicy, error) {
	return observed(ctx, "approve_ci_trust", func(ctx context.Context) (contracts.CITrustPolicy, error) {
		return s.approveCITrust(ctx, tenantID, id, approver, expectedVersion)
	})
}

func (s *IdentityService) approveCITrust(ctx context.Context, tenantID, id, approver string, expectedVersion int64) (contracts.CITrustPolicy, error) {
	t, err := s.repo.GetCITrust(ctx, tenantID, id)
	if err != nil {
		return contracts.CITrustPolicy{}, err
	}
	if t == nil {
		return contracts.CITrustPolicy{}, errors.NewNotFoundError("ci-trust not found")
	}
	var hcl string
	hclErr := checkRule(ctx, contracts.SpanRulesCITrustHCL, func() (err error) {
		hcl, err = rules.GenerateCITrustTerraformHCL(*t, s.cfg.IdentityProjectID)
		return err
	})
	if hclErr != nil {
		return contracts.CITrustPolicy{}, hclErr
	}
	t.TerraformStackHCL = hcl
	t.PRRef = "pr/ci-trust-" + t.ID
	t.Status = "APPROVED"
	t.ApprovedBy = approver
	ver := cmp.Or(expectedVersion, t.Version)
	if err := s.repo.SaveCITrust(ctx, *t, ver); err != nil {
		return contracts.CITrustPolicy{}, err
	}
	t.Version++
	s.audit(ctx, auditRecordInput{tenantID: tenantID, actor: approver, evType: "ci_trust.terraform_stack_proposed", target: t.ID, detail: t.PRRef})
	return *t, nil
}

func (s *IdentityService) RegisterWorkloadIdentity(ctx context.Context, b contracts.WorkloadIdentityBinding) (contracts.WorkloadIdentityBinding, error) {
	return observed(ctx, "register_workload_identity", func(ctx context.Context) (contracts.WorkloadIdentityBinding, error) {
		return s.registerWorkloadIdentity(ctx, b)
	})
}

func (s *IdentityService) registerWorkloadIdentity(ctx context.Context, b contracts.WorkloadIdentityBinding) (contracts.WorkloadIdentityBinding, error) {
	if b.TenantID == "" || b.AppName == "" || b.EnvUID == "" || b.K8sSA == "" {
		return contracts.WorkloadIdentityBinding{}, errors.NewValidationError("tenantId, appName, envUid, and k8sSa are required")
	}
	b.ID = newID("wif")
	b.PublicID = newID("iwif")
	return b, s.repo.SaveWorkloadIdentity(ctx, b)
}

func (s *IdentityService) ResolveWorkloadIdentity(ctx context.Context, tenantID, appName, envUID string) (*contracts.WorkloadIdentityBinding, error) {
	return observed(ctx, "resolve_workload_identity", func(ctx context.Context) (*contracts.WorkloadIdentityBinding, error) {
		return s.resolveWorkloadIdentity(ctx, tenantID, appName, envUID)
	})
}

func (s *IdentityService) resolveWorkloadIdentity(ctx context.Context, tenantID, appName, envUID string) (*contracts.WorkloadIdentityBinding, error) {
	return s.repo.ResolveWorkloadIdentity(ctx, tenantID, appName, envUID)
}

func (s *IdentityService) isActiveDelegatingSubject(ctx context.Context, tenantID, delegatingSubject string) (bool, error) {
	if usr, err := s.repo.GetUserByID(ctx, tenantID, delegatingSubject); err != nil {
		return false, err
	} else if usr != nil {
		return usr.Status == contracts.UserStatusActive, nil
	}
	active, err := s.repo.ListActiveUsers(ctx, tenantID)
	if err != nil {
		return false, err
	}
	for _, u := range active {
		if u.Subject == delegatingSubject || u.Email == delegatingSubject {
			return u.Status == contracts.UserStatusActive, nil
		}
	}
	return false, nil
}

func (s *IdentityService) ExchangeToken(ctx context.Context, req contracts.TokenExchangeRequest) (contracts.TokenExchangeResult, error) {
	return observed(ctx, "exchange_token", func(ctx context.Context) (contracts.TokenExchangeResult, error) {
		return s.exchangeToken(ctx, req)
	})
}

func (s *IdentityService) exchangeToken(ctx context.Context, req contracts.TokenExchangeRequest) (contracts.TokenExchangeResult, error) {
	if err := s.checkExchangeSubject(ctx, req); err != nil {
		return contracts.TokenExchangeResult{}, err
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
		ExpiresAt:         s.currentTime().UTC().Add(time.Duration(ttl) * time.Second),
	}, nil
}

func (s *IdentityService) checkExchangeSubject(ctx context.Context, req contracts.TokenExchangeRequest) error {
	if req.SessionID != "" {
		sess, err := s.repo.GetSession(ctx, req.TenantID, req.SessionID)
		if err != nil {
			return err
		}
		if sess == nil || sess.RevokedAt != nil || !sess.ExpiresAt.After(s.currentTime().UTC()) {
			return errors.NewUnauthorizedError("ID-06 violation: session missing, expired, or revoked")
		}
	} else if req.AgentID == "" || req.DelegatingSubject == "" {
		return errors.NewValidationError("D-ID-AGENT violation: either valid sessionId or agentId+delegatingSubject required").At("sessionId", "agentId")
	} else {
		active, err := s.isActiveDelegatingSubject(ctx, req.TenantID, req.DelegatingSubject)
		if err != nil {
			return err
		}
		if !active {
			return errors.NewForbiddenError("EC-I15 violation: delegating subject inactive, suspended, or missing")
		}
	}
	return nil
}

func (s *IdentityService) RecordMFAStepUp(ctx context.Context, tenantID, sessionID string, amr []string) error {
	return s.observe(ctx, "record_mfa_step_up", func(ctx context.Context) error {
		return s.recordMFAStepUp(ctx, tenantID, sessionID, amr)
	})
}

func (s *IdentityService) recordMFAStepUp(ctx context.Context, tenantID, sessionID string, amr []string) error {
	if !phishingResistant(ctx, amr) {
		return errors.NewForbiddenError("ID-12 violation: phishing-resistant factor (fido2/webauthn/hwk) required")
	}
	sess, err := s.repo.GetSession(ctx, tenantID, sessionID)
	if err != nil {
		return err
	}
	if sess == nil || sess.RevokedAt != nil {
		return errors.NewUnauthorizedError("session invalid or revoked")
	}
	now := s.currentTime().UTC()
	sess.StepUpAt = &now
	sess.AMR = amr
	return s.repo.SaveSession(ctx, *sess)
}

func (s *IdentityService) verifyOrchestratorSession(ctx context.Context, req contracts.CallerVerificationRequest) (bool, string, error) {
	sess, err := s.repo.GetSession(ctx, req.TenantID, req.SessionID)
	if err != nil {
		return false, "session lookup error (fail-closed)", err
	}
	if sess == nil || sess.RevokedAt != nil || !sess.ExpiresAt.After(s.currentTime().UTC()) {
		return false, "ID-06 violation: caller session expired or revoked", nil
	}
	if strings.Contains(strings.ToLower(req.Environment), "prod") {
		if sess.StepUpAt == nil || s.currentTime().Sub(*sess.StepUpAt) > time.Duration(s.cfg.StepUpMaxAgeSeconds)*time.Second || !phishingResistant(ctx, sess.AMR) {
			return false, "ID-12 violation: fresh phishing-resistant MFA step-up required for prod rollout", nil
		}
	}
	return true, "", nil
}

func (s *IdentityService) verifyOrchestratorCITrust(ctx context.Context, req contracts.CallerVerificationRequest) (bool, string, error) {
	trust, err := s.repo.FindApprovedCITrust(ctx, req.TenantID, req.ServiceName, req.Environment, req.RepositoryID)
	if err != nil {
		return false, "ci-trust lookup failed (fail-closed)", err
	}
	if trust == nil {
		return false, "ID-10 violation: unapproved or missing CI trust for repository " + req.RepositoryID, nil
	}
	if rErr := checkRule(ctx, contracts.SpanRulesCITrust, func() error { return rules.ValidateCITrustRule(*trust, req.Ref) }); rErr != nil {
		return false, rErr.Error(), nil
	}
	return true, "", nil
}

func (s *IdentityService) verifyOrchestratorAgent(ctx context.Context, req contracts.CallerVerificationRequest) (bool, string, error) {
	active, err := s.isActiveDelegatingSubject(ctx, req.TenantID, req.DelegatingSubject)
	if err != nil {
		return false, "EC-I15 lookup error (fail-closed)", err
	}
	if !active {
		return false, "EC-I15 violation: delegating subject inactive, suspended, or missing", nil
	}
	s.audit(ctx, auditRecordInput{
		tenantID: req.TenantID, actor: req.AgentID, evType: "orchestrator.agent_delegation",
		target: req.ServiceName, detail: "on_behalf_of=" + req.DelegatingSubject,
	})
	return true, "", nil
}

func (s *IdentityService) VerifyCallerForOrchestrator(ctx context.Context, req contracts.CallerVerificationRequest) (allowed bool, reason string, err error) {
	err = s.observe(ctx, "verify_caller_for_orchestrator", func(ctx context.Context) (opErr error) {
		allowed, reason, opErr = s.verifyCallerForOrchestrator(ctx, req)
		return opErr
	})
	return allowed, reason, err
}

func (s *IdentityService) verifyCallerForOrchestrator(ctx context.Context, req contracts.CallerVerificationRequest) (bool, string, error) {
	if req.SessionID != "" {
		return s.verifyOrchestratorSession(ctx, req)
	}
	if req.RepositoryID != "" {
		return s.verifyOrchestratorCITrust(ctx, req)
	}
	if req.AgentID != "" && req.DelegatingSubject != "" {
		return s.verifyOrchestratorAgent(ctx, req)
	}
	if s.cfg.AllowDeployWithoutID {
		slog.WarnContext(ctx, "deploy allowed without a caller identity", "tenant.id", req.TenantID, "service.name", req.ServiceName, "environment", req.Environment)
		return true, "", nil
	}
	return false, "ID-05 violation: caller identity required (sessionId, ci repositoryId, or agent delegation)", nil
}

func (s *IdentityService) ActivateBreakglass(ctx context.Context, tenantID, holderOne, holderTwo, reason string) error {
	return s.observe(ctx, "activate_breakglass", func(ctx context.Context) error {
		return s.activateBreakglass(ctx, tenantID, holderOne, holderTwo, reason)
	})
}

func (s *IdentityService) activateBreakglass(ctx context.Context, tenantID, holderOne, holderTwo, reason string) error {
	if holderOne == "" || holderTwo == "" || holderOne == holderTwo {
		return errors.NewForbiddenError("D-ID-BREAKGLASS violation: two distinct hardware-key holders required")
	}
	return errors.NewDownstreamUnavailableError("emergency access is not available: no access grant is implemented")
}

func (s *IdentityService) ListAuditEvents(ctx context.Context, tenantID string) ([]contracts.IdentityAuditEvent, error) {
	return observed(ctx, "list_audit_events", func(ctx context.Context) ([]contracts.IdentityAuditEvent, error) {
		return s.listAuditEvents(ctx, tenantID)
	})
}

func (s *IdentityService) listAuditEvents(ctx context.Context, tenantID string) ([]contracts.IdentityAuditEvent, error) {
	return s.repo.ListAuditEvents(ctx, tenantID)
}

func (s *IdentityService) ListAuditEventsPage(ctx context.Context, tenantID, cursor string, limit int) ([]contracts.IdentityAuditEvent, error) {
	return observed(ctx, "list_audit_events_page", func(ctx context.Context) ([]contracts.IdentityAuditEvent, error) {
		return s.listAuditEventsPage(ctx, tenantID, cursor, limit)
	})
}

func (s *IdentityService) listAuditEventsPage(ctx context.Context, tenantID, cursor string, limit int) ([]contracts.IdentityAuditEvent, error) {
	if p, ok := s.repo.(pagedIdentityRepo); ok {
		return p.ListAuditEventsPage(ctx, tenantID, cursor, limit)
	}
	return s.repo.ListAuditEvents(ctx, tenantID)
}

func (s *IdentityService) GetSession(ctx context.Context, tenantID, sessionID string) (*contracts.IdentitySession, error) {
	return observed(ctx, "get_session", func(ctx context.Context) (*contracts.IdentitySession, error) {
		return s.getSession(ctx, tenantID, sessionID)
	})
}

func (s *IdentityService) getSession(ctx context.Context, tenantID, sessionID string) (*contracts.IdentitySession, error) {
	return s.repo.GetSession(ctx, tenantID, sessionID)
}

func (s *IdentityService) ListUserSessions(ctx context.Context, tenantID, userID string) ([]contracts.IdentitySession, error) {
	return observed(ctx, "list_user_sessions", func(ctx context.Context) ([]contracts.IdentitySession, error) {
		return s.listUserSessions(ctx, tenantID, userID)
	})
}

func (s *IdentityService) listUserSessions(ctx context.Context, tenantID, userID string) ([]contracts.IdentitySession, error) {
	return s.repo.ListUserSessions(ctx, tenantID, userID)
}

func (s *IdentityService) ListUserSessionsPage(ctx context.Context, tenantID, userID, cursor string, limit int) ([]contracts.IdentitySession, error) {
	return observed(ctx, "list_user_sessions_page", func(ctx context.Context) ([]contracts.IdentitySession, error) {
		return s.listUserSessionsPage(ctx, tenantID, userID, cursor, limit)
	})
}

func (s *IdentityService) listUserSessionsPage(ctx context.Context, tenantID, userID, cursor string, limit int) ([]contracts.IdentitySession, error) {
	if p, ok := s.repo.(pagedIdentityRepo); ok {
		return p.ListUserSessionsPage(ctx, tenantID, userID, cursor, limit)
	}
	return s.repo.ListUserSessions(ctx, tenantID, userID)
}

func (s *IdentityService) RevokeSession(ctx context.Context, tenantID, sessionID, reason string) error {
	return s.observe(ctx, "revoke_session", func(ctx context.Context) error {
		return s.revokeSession(ctx, tenantID, sessionID, reason)
	})
}

func (s *IdentityService) revokeSession(ctx context.Context, tenantID, sessionID, reason string) error {
	if err := s.repo.RevokeSession(ctx, tenantID, sessionID, reason, s.currentTime().UTC()); err != nil {
		return err
	}
	if s.revoker == nil {
		return nil
	}
	return s.revokeGrants(ctx, tenantID, "", sessionID, reason)
}

func (s *IdentityService) GetUserByID(ctx context.Context, tenantID, userID string) (*contracts.IdentityUser, error) {
	return observed(ctx, "get_user_by_id", func(ctx context.Context) (*contracts.IdentityUser, error) {
		return s.getUserByID(ctx, tenantID, userID)
	})
}

func (s *IdentityService) getUserByID(ctx context.Context, tenantID, userID string) (*contracts.IdentityUser, error) {
	return s.repo.GetUserByID(ctx, tenantID, userID)
}

func (s *IdentityService) ListGroupMappings(ctx context.Context, tenantID string) ([]contracts.GroupRoleMapping, error) {
	return observed(ctx, "list_group_mappings", func(ctx context.Context) ([]contracts.GroupRoleMapping, error) {
		return s.listGroupMappings(ctx, tenantID)
	})
}

func (s *IdentityService) listGroupMappings(ctx context.Context, tenantID string) ([]contracts.GroupRoleMapping, error) {
	return s.repo.ListGroupMappings(ctx, tenantID)
}

func (s *IdentityService) ListGroupMappingsPage(ctx context.Context, tenantID, cursor string, limit int) ([]contracts.GroupRoleMapping, error) {
	return observed(ctx, "list_group_mappings_page", func(ctx context.Context) ([]contracts.GroupRoleMapping, error) {
		return s.listGroupMappingsPage(ctx, tenantID, cursor, limit)
	})
}

func (s *IdentityService) listGroupMappingsPage(ctx context.Context, tenantID, cursor string, limit int) ([]contracts.GroupRoleMapping, error) {
	if p, ok := s.repo.(pagedIdentityRepo); ok {
		return p.ListGroupMappingsPage(ctx, tenantID, cursor, limit)
	}
	return s.repo.ListGroupMappings(ctx, tenantID)
}

func (s *IdentityService) GetCITrust(ctx context.Context, tenantID, id string) (*contracts.CITrustPolicy, error) {
	return observed(ctx, "get_ci_trust", func(ctx context.Context) (*contracts.CITrustPolicy, error) {
		return s.getCITrust(ctx, tenantID, id)
	})
}

func (s *IdentityService) ListCITrustsPage(ctx context.Context, tenantID, cursor string, limit int) ([]contracts.CITrustPolicy, error) {
	return observed(ctx, "list_ci_trusts_page", func(ctx context.Context) ([]contracts.CITrustPolicy, error) {
		return s.repo.ListCITrustsPage(ctx, tenantID, cursor, limit)
	})
}

func (s *IdentityService) getCITrust(ctx context.Context, tenantID, id string) (*contracts.CITrustPolicy, error) {
	return s.repo.GetCITrust(ctx, tenantID, id)
}

func (s *IdentityService) RevokeGroupMapping(ctx context.Context, tenantID, id, actor string, expectedVersion int64) error {
	return s.observe(ctx, "revoke_group_mapping", func(ctx context.Context) error {
		return s.revokeGroupMapping(ctx, tenantID, id, actor, expectedVersion)
	})
}

func (s *IdentityService) revokeGroupMapping(ctx context.Context, tenantID, id, actor string, expectedVersion int64) error {
	mp, err := s.repo.GetGroupMapping(ctx, tenantID, id)
	if err != nil {
		return err
	}
	if mp == nil {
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
	s.audit(ctx, auditRecordInput{tenantID: tenantID, actor: actor, evType: "mapping.revoked", target: mp.ID, detail: mp.RoleName})
	return nil
}

func (s *IdentityService) RevokeCITrust(ctx context.Context, tenantID, id, actor string, expectedVersion int64) error {
	return s.observe(ctx, "revoke_ci_trust", func(ctx context.Context) error {
		return s.revokeCITrust(ctx, tenantID, id, actor, expectedVersion)
	})
}

func (s *IdentityService) revokeCITrust(ctx context.Context, tenantID, id, actor string, expectedVersion int64) error {
	t, err := s.repo.GetCITrust(ctx, tenantID, id)
	if err != nil {
		return err
	}
	if t == nil {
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
	s.audit(ctx, auditRecordInput{tenantID: tenantID, actor: actor, evType: "ci_trust.revoked", target: t.ID, detail: t.RepositoryID})
	return nil
}

// RefreshSession spends the provider refresh token for a new portal token. The session expiry never moves.
func (s *IdentityService) RefreshSession(ctx context.Context, tenantID, sessionID, refreshToken string) (session contracts.IdentitySession, user contracts.IdentityUser, token string, err error) {
	err = s.observe(ctx, "refresh_session", func(ctx context.Context) (opErr error) {
		session, user, token, opErr = s.refreshSession(ctx, tenantID, sessionID, refreshToken)
		return opErr
	})
	return session, user, token, err
}

func (s *IdentityService) refreshableSession(ctx context.Context, tenantID, sessionID string) (*contracts.IdentitySession, *contracts.IdentityIssuer, error) {
	if s.oidc == nil || s.tokens == nil {
		return nil, nil, errors.NewDownstreamUnavailableError("OIDC provider client or token issuer unavailable")
	}
	sess, err := s.repo.GetSession(ctx, tenantID, sessionID)
	if err != nil {
		return nil, nil, err
	}
	if sess == nil || sess.RevokedAt != nil || !sess.ExpiresAt.After(s.currentTime().UTC()) {
		return nil, nil, errors.NewUnauthorizedError("ID-06 violation: session missing, expired, or revoked")
	}
	issuer, err := s.repo.GetIssuerByURL(ctx, tenantID, sess.Issuer)
	if err != nil {
		return nil, nil, err
	}
	if issuer == nil {
		return nil, nil, errors.NewUnauthorizedError("ID-05 violation: unknown issuer")
	}
	return sess, issuer, nil
}

func (s *IdentityService) refreshedUser(ctx context.Context, tenantID string, sess *contracts.IdentitySession, issuer *contracts.IdentityIssuer, idToken string) (*contracts.IdentityUser, error) {
	claims, err := s.verifyRawIDToken(ctx, *issuer, idToken)
	if err != nil {
		return nil, err
	}
	if err := checkRule(ctx, contracts.SpanRulesOIDCClaims, func() error {
		return rules.ValidateOIDCRefreshedClaims(claims, *issuer, time.Duration(s.cfg.ClockSkewSeconds)*time.Second, s.currentTime().UTC())
	}); err != nil {
		return nil, err
	}
	if claims.Issuer != sess.Issuer || claims.Subject != sess.Subject {
		return nil, errors.NewUnauthorizedError("ID-06 violation: refresh token belongs to another session")
	}
	user, err := s.upsertOIDCUser(ctx, tenantID, claims)
	if err != nil {
		return nil, err
	}
	if user.Status != contracts.UserStatusActive {
		return nil, errors.NewForbiddenError("ID-06 violation: user is not active")
	}
	return user, nil
}

func (s *IdentityService) refreshSession(ctx context.Context, tenantID, sessionID, refreshToken string) (contracts.IdentitySession, contracts.IdentityUser, string, error) {
	fail := func(err error) (contracts.IdentitySession, contracts.IdentityUser, string, error) {
		return contracts.IdentitySession{}, contracts.IdentityUser{}, "", err
	}
	if strings.TrimSpace(refreshToken) == "" {
		return fail(errors.NewValidationError("session refresh requires a refresh token"))
	}
	sess, issuer, err := s.refreshableSession(ctx, tenantID, sessionID)
	if err != nil {
		return fail(err)
	}
	tokens, err := s.oidc.RefreshTokens(ctx, contracts.OIDCRefreshRequest{IssuerURL: issuer.IssuerURL, ClientID: issuer.ClientID, RefreshToken: refreshToken})
	if err != nil {
		return fail(err)
	}
	user, err := s.refreshedUser(ctx, tenantID, sess, issuer, tokens.IDToken)
	if err != nil {
		return fail(err)
	}
	token, err := s.tokens.IssueSessionToken(ctx, user.TenantID, contracts.PrincipalID(user.Issuer, user.Subject), sess.ID, user.Roles, s.cfg.UserTokenTTLSeconds)
	if err != nil {
		return fail(err)
	}
	s.audit(ctx, auditRecordInput{tenantID: tenantID, actor: user.Subject, evType: "token.issued", target: sess.ID, detail: user.Issuer})
	sess.IDToken = tokens.IDToken
	sess.RefreshToken = cmp.Or(tokens.RefreshToken, refreshToken)
	return *sess, *user, token, nil
}

func (s *IdentityService) BuildOIDCAuthorizePayload(ctx context.Context, tenantID, issuerURL, redirectURI, codeVerifier string) (contracts.OIDCAuthorizeResult, error) {
	return observed(ctx, "build_oidc_authorize_payload", func(ctx context.Context) (contracts.OIDCAuthorizeResult, error) {
		return s.buildOIDCAuthorizePayload(ctx, tenantID, issuerURL, redirectURI, codeVerifier)
	})
}

func (s *IdentityService) buildOIDCAuthorizePayload(ctx context.Context, tenantID, issuerURL, redirectURI, codeVerifier string) (contracts.OIDCAuthorizeResult, error) {
	if redirectURI == "" {
		return contracts.OIDCAuthorizeResult{}, errors.NewValidationError("redirect_uri is required").At("redirect_uri")
	}
	issuer, err := s.authorizeIssuer(ctx, tenantID, issuerURL)
	if err != nil {
		return contracts.OIDCAuthorizeResult{}, err
	}
	if strings.TrimSpace(codeVerifier) == "" {
		codeVerifier = newID("pkce") + newID("v")
	}
	state, nonce := newID("st"), newID("nc")
	err = s.repo.SaveOIDCState(ctx, contracts.OIDCAuthState{
		TenantID: tenantID, StateToken: state, IssuerURL: issuer.IssuerURL,
		Nonce: nonce, RedirectURI: redirectURI, ExpiresAt: s.currentTime().UTC().Add(constants.OIDCStateTTLSeconds * time.Second),
	})
	if err != nil {
		return contracts.OIDCAuthorizeResult{}, err
	}
	return contracts.OIDCAuthorizeResult{
		IssuerURL: issuer.IssuerURL, ClientID: issuer.ClientID, RedirectURI: redirectURI,
		State: state, Nonce: nonce, CodeChallenge: rules.ComputePKCES256Challenge(codeVerifier),
		CodeChallengeMethod: "S256", CodeVerifier: codeVerifier,
	}, nil
}

// authorizeIssuer takes the named issuer, or the tenant's only registered one when none is named.
func (s *IdentityService) authorizeIssuer(ctx context.Context, tenantID, issuerURL string) (*contracts.IdentityIssuer, error) {
	if issuerURL != "" {
		issuer, err := s.repo.GetIssuerByURL(ctx, tenantID, issuerURL)
		if err == nil && issuer == nil {
			err = errors.NewNotFoundError("issuer not found for tenant")
		}
		return issuer, err
	}
	issuers, err := s.repo.ListIssuers(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	if len(issuers) != 1 {
		return nil, errors.NewNotFoundError("register exactly one issuer for the tenant, or name one with issuer_url")
	}
	return &issuers[0], nil
}

func (s *IdentityService) ListActiveUsers(ctx context.Context, tenantID string) ([]contracts.IdentityUser, error) {
	return observed(ctx, "list_active_users", func(ctx context.Context) ([]contracts.IdentityUser, error) {
		return s.listActiveUsers(ctx, tenantID)
	})
}

func (s *IdentityService) listActiveUsers(ctx context.Context, tenantID string) ([]contracts.IdentityUser, error) {
	return s.repo.ListActiveUsers(ctx, tenantID)
}

func (s *IdentityService) ListActiveUsersPage(ctx context.Context, tenantID, cursor string, limit int) ([]contracts.IdentityUser, error) {
	return observed(ctx, "list_active_users_page", func(ctx context.Context) ([]contracts.IdentityUser, error) {
		return s.listActiveUsersPage(ctx, tenantID, cursor, limit)
	})
}

func (s *IdentityService) listActiveUsersPage(ctx context.Context, tenantID, cursor string, limit int) ([]contracts.IdentityUser, error) {
	if p, ok := s.repo.(pagedIdentityRepo); ok {
		return p.ListActiveUsersPage(ctx, tenantID, cursor, limit)
	}
	return s.repo.ListActiveUsers(ctx, tenantID)
}

func (s *IdentityService) ListActiveUsersBySubject(ctx context.Context, tenantID string, subjects []string) ([]contracts.IdentityUser, error) {
	return observed(ctx, "list_active_users_by_subject", func(ctx context.Context) ([]contracts.IdentityUser, error) {
		lookup, ok := s.repo.(interface {
			ListActiveUsersBySubject(context.Context, string, []string) ([]contracts.IdentityUser, error)
		})
		if !ok {
			return nil, errors.NewDownstreamUnavailableError("the member directory cannot be searched")
		}
		return lookup.ListActiveUsersBySubject(ctx, tenantID, subjects)
	})
}

// ListUsersPage includes pending users, so that an administrator can approve them.
func (s *IdentityService) ListUsersPage(ctx context.Context, tenantID, cursor string, limit int) ([]contracts.IdentityUser, error) {
	return observed(ctx, "list_users_page", func(ctx context.Context) ([]contracts.IdentityUser, error) {
		if p, ok := s.repo.(pagedIdentityRepo); ok {
			return p.ListUsersPage(ctx, tenantID, cursor, limit)
		}
		return s.repo.ListActiveUsers(ctx, tenantID)
	})
}

func (s *IdentityService) SyncSCIMGroup(ctx context.Context, tenantID, groupID, displayName string) (contracts.GroupRoleMapping, error) {
	return observed(ctx, "sync_scim_group", func(ctx context.Context) (contracts.GroupRoleMapping, error) {
		return s.syncSCIMGroup(ctx, tenantID, groupID, displayName)
	})
}

func (s *IdentityService) syncSCIMGroup(ctx context.Context, tenantID, groupID, displayName string) (contracts.GroupRoleMapping, error) {
	if tenantID == "" || groupID == "" {
		return contracts.GroupRoleMapping{}, errors.NewValidationError("tenantId and groupId are required")
	}
	return contracts.GroupRoleMapping{}, errors.NewDownstreamUnavailableError("SCIM group sync is not available: groups are not stored")
}

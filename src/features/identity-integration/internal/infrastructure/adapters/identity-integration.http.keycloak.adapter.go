/*
ALGORITHM & ARCHITECTURE BLUEPRINT: KEYCLOAK ADMIN ADAPTER (V.3 role 09)

 1. Role:
    - Creates, invites, deletes and groups users through the Keycloak admin REST API with a client_credentials token.
 2. Invariants:
    - Guarded client with configured timeout; only idempotent calls are retried; statuses map to platform error kinds.
    - Error texts never carry tokens or secrets; zero inline comments below header.
*/
package adapters

import (
	"bytes"
	"context"
	"encoding/json"
	stderrors "errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"internal-developer-platform/src/features/identity-integration/internal/contracts"
	"internal-developer-platform/src/features/identity-integration/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/errors"
)

const (
	keycloakAdminIntegrationID = "identity-keycloak-admin"
	headerContentType          = "Content-Type"
	contentTypeForm            = "application/x-www-form-urlencoded"
	contentTypeJSON            = "application/json"
	segmentUsers               = "users"
	segmentGroups              = "groups"
)

var inviteActions = []string{"UPDATE_PASSWORD", "VERIFY_EMAIL"}

type KeycloakAdminAdapter struct {
	client   *http.Client
	executor *resilience.ResilienceExecutor
}

func NewKeycloakAdminAdapter(timeout time.Duration, allowedPrivateCIDRs []string, cfg resilience.ResilienceConfig) *KeycloakAdminAdapter {
	cfg.IntegrationID, cfg.Provider = keycloakAdminIntegrationID, keycloakAdminIntegrationID
	return &KeycloakAdminAdapter{
		client:   resilience.NewGuardedHTTPClient(timeout, allowedPrivateCIDRs),
		executor: resilience.NewResilienceExecutor(cfg),
	}
}

type keycloakSession struct {
	adapter *KeycloakAdminAdapter
	realm   string
	token   string
}

type keycloakCall struct {
	op          string
	method      string
	target      string
	contentType string
	body        []byte
	token       string
	idempotent  bool
}

type keycloakReply struct {
	body     []byte
	location string
}

func (a *KeycloakAdminAdapter) do(ctx context.Context, call keycloakCall) (keycloakReply, error) {
	start := time.Now()
	var reply keycloakReply
	err := instrument.HelperSpan(ctx, "identity.adapter."+keycloakAdminIntegrationID+"."+call.op, func(ctx context.Context) error {
		return a.executor.Execute(ctx, call.idempotent, func(ctx context.Context) (attemptErr error) {
			reply, attemptErr = a.attempt(ctx, call)
			return attemptErr
		})
	})
	status, kind := "success", ""
	if err != nil {
		status, kind = "error", "unavailable"
	}
	observability.RecordIntegrationCall(keycloakAdminIntegrationID, call.op, status, kind, time.Since(start))
	return reply, err
}

func (a *KeycloakAdminAdapter) attempt(ctx context.Context, call keycloakCall) (keycloakReply, error) {
	req, err := http.NewRequestWithContext(ctx, call.method, call.target, bytes.NewReader(call.body))
	if err != nil {
		return keycloakReply{}, errors.NewValidationError("the identity provider URL is not valid")
	}
	if call.contentType != "" {
		req.Header.Set(headerContentType, call.contentType)
	}
	if call.token != "" {
		req.Header.Set("Authorization", "Bearer "+call.token)
	}
	resp, err := a.client.Do(req)
	if err != nil {
		return keycloakReply{}, stderrors.Join(errors.NewDownstreamUnavailableError("the identity provider could not be reached"), instrument.FromExternal(err))
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= http.StatusMultipleChoices {
		return keycloakReply{}, keycloakStatusError(resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxIDPBodyBytes))
	if err != nil {
		return keycloakReply{}, stderrors.Join(errors.NewDownstreamUnavailableError("the identity provider response was cut off"), instrument.FromExternal(err))
	}
	return keycloakReply{body: raw, location: resp.Header.Get("Location")}, nil
}

func keycloakStatusError(status int) error {
	switch {
	case status == http.StatusConflict:
		return errors.NewConflictError("an account with this value already exists in the identity provider")
	case status == http.StatusNotFound:
		return errors.NewNotFoundError("not found in the identity provider")
	case status == http.StatusUnauthorized, status == http.StatusForbidden:
		return errors.NewDownstreamUnavailableError("the identity provider rejected the admin client; check its id, secret and realm-management roles")
	case status == http.StatusTooManyRequests:
		return errors.NewDownstreamRateLimitedError("the identity provider is rate limiting requests")
	case status >= http.StatusInternalServerError:
		return errors.NewDownstreamUnavailableError("the identity provider failed: HTTP " + strconv.Itoa(status))
	}
	return errors.NewValidationError("the identity provider refused the request: HTTP " + strconv.Itoa(status))
}

func decodeReply[T any](reply keycloakReply) (T, error) {
	var out T
	if err := json.Unmarshal(reply.body, &out); err != nil {
		return out, stderrors.Join(errors.NewDownstreamUnavailableError("the identity provider response was not valid JSON"), instrument.FromExternal(err))
	}
	return out, nil
}

func (a *KeycloakAdminAdapter) Open(ctx context.Context, conn contracts.AdminConnection, clientSecret string) (ports.IdentityAdminSession, error) {
	base := strings.TrimRight(conn.BaseURL, "/")
	form := url.Values{"grant_type": {"client_credentials"}, "client_id": {conn.ClientID}, "client_secret": {clientSecret}}
	reply, err := a.do(ctx, keycloakCall{
		op: "token", method: http.MethodPost, contentType: contentTypeForm, body: []byte(form.Encode()), idempotent: true,
		target: base + "/realms/" + url.PathEscape(conn.Realm) + "/protocol/openid-connect/token",
	})
	if err != nil {
		return nil, err
	}
	token, err := decodeReply[struct {
		AccessToken string `json:"access_token"`
	}](reply)
	if err != nil {
		return nil, err
	}
	return &keycloakSession{adapter: a, token: token.AccessToken, realm: base + "/admin/realms/" + url.PathEscape(conn.Realm)}, nil
}

func (s *keycloakSession) path(segments ...string) string {
	out := s.realm
	for _, segment := range segments {
		out += "/" + url.PathEscape(segment)
	}
	return out
}

func (s *keycloakSession) send(ctx context.Context, call keycloakCall, payload any) (keycloakReply, error) {
	if payload != nil {
		raw, err := json.Marshal(payload)
		if err != nil {
			return keycloakReply{}, instrument.FromExternal(err)
		}
		call.body, call.contentType = raw, contentTypeJSON
	}
	call.token = s.token
	return s.adapter.do(ctx, call)
}

func (s *keycloakSession) CreateUser(ctx context.Context, email string) (string, error) {
	reply, err := s.send(ctx, keycloakCall{op: "create_user", method: http.MethodPost, target: s.path(segmentUsers)},
		map[string]any{"username": email, "email": email, "enabled": true})
	if err != nil {
		return "", err
	}
	id := reply.location[strings.LastIndex(reply.location, "/")+1:]
	if id == "" {
		return "", errors.NewDownstreamUnavailableError("the identity provider did not return the new user id")
	}
	return id, nil
}

func (s *keycloakSession) DeleteUser(ctx context.Context, userID string) error {
	_, err := s.send(ctx, keycloakCall{op: "delete_user", method: http.MethodDelete, target: s.path(segmentUsers, userID), idempotent: true}, nil)
	if errors.IsNotFoundError(err) {
		return nil
	}
	return err
}

func (s *keycloakSession) SendInvite(ctx context.Context, userID string, lifetimeSeconds int) error {
	target := s.path(segmentUsers, userID, "execute-actions-email")
	if lifetimeSeconds > 0 {
		target += "?lifespan=" + strconv.Itoa(lifetimeSeconds)
	}
	_, err := s.send(ctx, keycloakCall{op: "send_invite", method: http.MethodPut, target: target}, inviteActions)
	return err
}

func (s *keycloakSession) FindGroup(ctx context.Context, name string) (contracts.AdminGroup, error) {
	target := s.realm + "/group-by-path"
	for _, segment := range strings.Split(strings.Trim(name, "/"), "/") {
		target += "/" + url.PathEscape(segment)
	}
	reply, err := s.send(ctx, keycloakCall{op: "find_group", method: http.MethodGet, target: target, idempotent: true}, nil)
	if err != nil {
		return contracts.AdminGroup{}, err
	}
	return decodeReply[contracts.AdminGroup](reply)
}

func (s *keycloakSession) UserGroups(ctx context.Context, userID string) ([]contracts.AdminGroup, error) {
	reply, err := s.send(ctx, keycloakCall{op: "user_groups", method: http.MethodGet, target: s.path(segmentUsers, userID, segmentGroups), idempotent: true}, nil)
	if err != nil {
		return nil, err
	}
	return decodeReply[[]contracts.AdminGroup](reply)
}

func (s *keycloakSession) SetMembership(ctx context.Context, userID, groupID string, member bool) error {
	method := http.MethodDelete
	if member {
		method = http.MethodPut
	}
	_, err := s.send(ctx, keycloakCall{op: "set_membership", method: method, target: s.path(segmentUsers, userID, segmentGroups, groupID), idempotent: true}, nil)
	return err
}

func (s *keycloakSession) Offboard(ctx context.Context, userID string) error {
	if err := s.disableUser(ctx, userID); err != nil {
		return err
	}
	_, err := s.send(ctx, keycloakCall{op: "logout_user", method: http.MethodPost, target: s.path(segmentUsers, userID, "logout"), idempotent: true}, nil)
	return err
}

func (s *keycloakSession) disableUser(ctx context.Context, userID string) error {
	target := s.path(segmentUsers, userID)
	reply, err := s.send(ctx, keycloakCall{op: "get_user", method: http.MethodGet, target: target, idempotent: true}, nil)
	if err != nil {
		return err
	}
	user, err := decodeReply[map[string]any](reply)
	if err != nil {
		return err
	}
	user["enabled"] = false
	_, err = s.send(ctx, keycloakCall{op: "disable_user", method: http.MethodPut, target: target, idempotent: true}, user)
	return err
}

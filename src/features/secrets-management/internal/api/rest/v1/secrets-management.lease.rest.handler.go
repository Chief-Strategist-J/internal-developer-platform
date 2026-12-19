/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SECRETS MANAGEMENT LEASE REST HANDLER (V.3 role 02, Phase 1)

 1. Role:
    - Create database roles; issue, list, renew and revoke leases.
 2. Invariants:
    - Issuing is the only response that carries a password, once, with Cache-Control no-store.
    - The issue route never passes through the response-storing idempotency middleware; its Idempotency-Key is
    reserved on the lease row: a repeated key is refused and no password is ever stored.
    - Renew and revoke require If-Match with the current lease version (AP-07). Zero inline comments below this header.
*/
package restv1

import (
	"context"
	stderrors "errors"
	"net/http"
	"strings"
	"time"

	"internal-developer-platform/src/features/secrets-management/internal/contracts"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/kernel"
	"internal-developer-platform/src/shared/types"
)

const (
	leaseFilterName = "leases"
	headerIdemKey   = "Idempotency-Key"
)

type LeasesPort interface {
	CreateDatabaseRole(ctx context.Context, cmd contracts.RoleCommand) (contracts.DatabaseRole, error)
	IssueLease(ctx context.Context, cmd contracts.IssueCommand) (contracts.IssuedLease, error)
	RetrievePassword(ctx context.Context, cmd contracts.RetrieveCommand) (contracts.SecretValue, error)
	RenewLease(ctx context.Context, ref contracts.LeaseRef) (contracts.Lease, error)
	RevokeLease(ctx context.Context, ref contracts.LeaseRef) (contracts.Lease, error)
	ListLeases(ctx context.Context, q contracts.LeaseQuery) ([]contracts.Lease, error)
}

type roleBody struct {
	Name              string   `json:"name"`
	ConnectionPath    string   `json:"connectionPath"`
	GrantRoles        []string `json:"grantRoles"`
	DefaultTTLSeconds int      `json:"defaultTtlSeconds"`
	MaxTTLSeconds     int      `json:"maxTtlSeconds"`
}

type issueBody struct {
	Role       string `json:"role"`
	TTLSeconds int    `json:"ttlSeconds"`
}

type leaseBody struct {
	PublicID   string `json:"publicId"`
	TTLSeconds int    `json:"ttlSeconds"`
}

type leaseRevokeBody struct {
	PublicID string `json:"publicId"`
}

type roleView struct {
	PublicID string `json:"publicId"`
	Name     string `json:"name"`
}

type leaseView struct {
	PublicID     string    `json:"publicId"`
	Role         string    `json:"role"`
	Username     string    `json:"username"`
	State        string    `json:"state"`
	Version      int       `json:"version"`
	ExpiresAt    time.Time `json:"expiresAt"`
	MaxExpiresAt time.Time `json:"maxExpiresAt"`
}

type issuedView struct {
	leaseView
	RetrievalToken     string    `json:"retrievalToken"`
	RetrievalExpiresAt time.Time `json:"retrievalExpiresAt"`
	Host               string    `json:"host"`
	Port               int       `json:"port"`
	Database           string    `json:"database"`
}

type retrieveBody struct {
	PublicID       string `json:"publicId"`
	RetrievalToken string `json:"retrievalToken"`
}

type passwordView struct {
	Password string `json:"password"`
}

func leasePortProblem(port *kernel.PortError) *sharedErrors.ApplicationError {
	switch port.Kind {
	case kernel.PortErrorInvalid:
		return sharedErrors.NewValidationError("database request is invalid")
	case kernel.PortErrorRejected:
		return sharedErrors.NewRuleViolationError(ruleTarget, "database operation rejected")
	case kernel.PortErrorNotFound:
		return sharedErrors.NewNotFoundError("target database resource not found")
	case kernel.PortErrorConflict:
		return sharedErrors.NewConflictError("target database conflict")
	case kernel.PortErrorThrottled:
		return sharedErrors.NewDownstreamRateLimitedError("target database rate limited")
	case kernel.PortErrorUnavailable, kernel.PortErrorCredential, kernel.PortErrorUnknown:
		return sharedErrors.NewDownstreamUnavailableError("target database unavailable")
	}
	return sharedErrors.NewInternalError("internal server error")
}

func leaseProblem(err error) *sharedErrors.ApplicationError {
	switch {
	case stderrors.Is(err, contracts.ErrLeaseNotActive), stderrors.Is(err, contracts.ErrLeaseAtMax):
		return sharedErrors.NewConflictError("lease does not allow this change")
	case stderrors.Is(err, contracts.ErrKeyReused):
		return sharedErrors.NewIdempotencyKeyReusedError("Idempotency-Key was already used for a different lease request")
	case stderrors.Is(err, contracts.ErrTargetRejected):
		return sharedErrors.NewRuleViolationError(ruleTarget, "database connection target is not permitted")
	case stderrors.Is(err, contracts.ErrGrantRejected):
		return sharedErrors.NewRuleViolationError(ruleGrant, "a granted database role is missing or privileged")
	case stderrors.Is(err, contracts.ErrUpstream):
		return sharedErrors.NewDownstreamUnavailableError("target database unavailable")
	}
	var port *kernel.PortError
	if stderrors.As(err, &port) {
		return leasePortProblem(port)
	}
	if stderrors.Is(err, context.DeadlineExceeded) {
		return sharedErrors.NewDeadlineExceededError("request deadline exceeded before any effect started")
	}
	return sharedErrors.NewInternalError("internal server error")
}

func viewLease(l contracts.Lease) leaseView {
	return leaseView{
		PublicID: l.PublicID, Role: l.RoleName, Username: l.Username, State: l.State, Version: l.Version,
		ExpiresAt: l.ExpiresAt, MaxExpiresAt: l.MaxExpiresAt,
	}
}

func (h *SecretsHandler) createRole(ctx context.Context, ref contracts.SecretRef, body roleBody) (reply, error) {
	role, err := h.svc.CreateDatabaseRole(ctx, contracts.RoleCommand{
		TenantID: ref.TenantID, Actor: ref.Actor, Name: body.Name, ConnectionPath: body.ConnectionPath,
		GrantRoles: body.GrantRoles, DefaultTTLSeconds: body.DefaultTTLSeconds, MaxTTLSeconds: body.MaxTTLSeconds,
	})
	return reply{data: roleView{PublicID: role.PublicID, Name: role.Name}, version: 1}, err
}

func (h *SecretsHandler) issue(r *http.Request) func(context.Context, contracts.SecretRef, issueBody) (reply, error) {
	return func(ctx context.Context, ref contracts.SecretRef, body issueBody) (reply, error) {
		key := strings.TrimSpace(r.Header.Get(headerIdemKey))
		if key == "" {
			return reply{}, instrument.Originate("validation", sharedErrors.NewIdempotencyKeyMissingError("Idempotency-Key header is required"))
		}
		out, err := h.svc.IssueLease(ctx, contracts.IssueCommand{
			TenantID: ref.TenantID, Actor: ref.Actor, Role: body.Role, TTLSeconds: body.TTLSeconds, RequestKey: key,
		})
		if err != nil {
			return reply{}, err
		}
		defer out.RetrievalToken.Zeroize()
		data := issuedView{
			leaseView: viewLease(out.Lease), RetrievalToken: string(out.RetrievalToken.Reveal()),
			RetrievalExpiresAt: out.RetrievalExpiresAt, Host: out.Target.Host, Port: out.Target.Port, Database: out.Target.Database,
		}
		return reply{data: data, version: out.Lease.Version}, nil
	}
}

func leaseChange(r *http.Request, ref contracts.SecretRef, publicID string, ttl int) (contracts.LeaseRef, error) {
	if err := requireID(publicID); err != nil {
		return contracts.LeaseRef{}, err
	}
	version, err := ifMatch(r)
	return contracts.LeaseRef{TenantID: ref.TenantID, Actor: ref.Actor, PublicID: publicID, ExpectedVersion: version, TTLSeconds: ttl}, err
}

func (h *SecretsHandler) renew(r *http.Request) func(context.Context, contracts.SecretRef, leaseBody) (reply, error) {
	return func(ctx context.Context, ref contracts.SecretRef, body leaseBody) (reply, error) {
		change, err := leaseChange(r, ref, body.PublicID, body.TTLSeconds)
		if err != nil {
			return reply{}, err
		}
		lease, err := h.svc.RenewLease(ctx, change)
		return reply{data: viewLease(lease), version: lease.Version}, err
	}
}

func (h *SecretsHandler) revokeLease(r *http.Request) func(context.Context, contracts.SecretRef, leaseRevokeBody) (reply, error) {
	return func(ctx context.Context, ref contracts.SecretRef, body leaseRevokeBody) (reply, error) {
		change, err := leaseChange(r, ref, body.PublicID, 0)
		if err != nil {
			return reply{}, err
		}
		lease, err := h.svc.RevokeLease(ctx, change)
		return reply{data: viewLease(lease), version: lease.Version}, err
	}
}

func (h *SecretsHandler) listLeases(w http.ResponseWriter, r *http.Request) func(context.Context, contracts.SecretRef, struct{}) (reply, error) {
	return func(ctx context.Context, ref contracts.SecretRef, _ struct{}) (reply, error) {
		w.Header().Set("Cache-Control", "no-store")
		req, err := parsePage(r.WithContext(ctx), leaseFilterName, h.maxPage)
		if err != nil {
			return reply{}, err
		}
		found, err := h.svc.ListLeases(ctx, contracts.LeaseQuery{TenantID: ref.TenantID, AfterID: req.LastID, Limit: req.Limit + 1})
		if err != nil {
			return reply{}, err
		}
		page := &types.PageMeta{HasMore: len(found) > req.Limit}
		if page.HasMore {
			found = found[:req.Limit]
			page.NextCursor = middleware.EncodeCursor(req.Tenant, req.FilterHash, req.SortKey, found[len(found)-1].PublicID)
		}
		views := make([]leaseView, 0, len(found))
		for _, l := range found {
			views = append(views, viewLease(l))
		}
		return reply{data: views, page: page}, nil
	}
}

func (h *SecretsHandler) HandleCreateDatabaseRole(w http.ResponseWriter, r *http.Request) {
	_ = instrument.Span(r.Context(), spanPrefix+"create_database_role.handler", func(ctx context.Context) error {
		return serve(w, r.WithContext(ctx), http.StatusCreated, h.createRole)
	})
}

func (h *SecretsHandler) HandleIssueLease(w http.ResponseWriter, r *http.Request) {
	_ = instrument.Span(r.Context(), spanPrefix+"issue_lease.handler", func(ctx context.Context) error {
		req := r.WithContext(ctx)
		w.Header().Set("Cache-Control", "no-store")
		return serve(w, req, http.StatusCreated, h.issue(req))
	})
}

func (h *SecretsHandler) retrieve(ctx context.Context, ref contracts.SecretRef, body retrieveBody) (reply, error) {
	if err := requireID(body.PublicID); err != nil {
		return reply{}, err
	}
	password, err := h.svc.RetrievePassword(ctx, contracts.RetrieveCommand{
		TenantID: ref.TenantID, Actor: ref.Actor, PublicID: body.PublicID, Token: contracts.NewSecretValue([]byte(body.RetrievalToken)),
	})
	if err != nil {
		return reply{}, err
	}
	defer password.Zeroize()
	return reply{data: passwordView{Password: string(password.Reveal())}}, nil
}

func (h *SecretsHandler) HandleRetrievePassword(w http.ResponseWriter, r *http.Request) {
	_ = instrument.Span(r.Context(), spanPrefix+"retrieve_lease.handler", func(ctx context.Context) error {
		w.Header().Set("Cache-Control", "no-store")
		return serve(w, r.WithContext(ctx), http.StatusOK, h.retrieve)
	})
}

func (h *SecretsHandler) HandleRenewLease(w http.ResponseWriter, r *http.Request) {
	_ = instrument.Span(r.Context(), spanPrefix+"renew_lease.handler", func(ctx context.Context) error {
		req := r.WithContext(ctx)
		return serve(w, req, http.StatusOK, h.renew(req))
	})
}

func (h *SecretsHandler) HandleRevokeLease(w http.ResponseWriter, r *http.Request) {
	_ = instrument.Span(r.Context(), spanPrefix+"revoke_lease.handler", func(ctx context.Context) error {
		req := r.WithContext(ctx)
		return serve(w, req, http.StatusOK, h.revokeLease(req))
	})
}

func (h *SecretsHandler) HandleListLeases(w http.ResponseWriter, r *http.Request) {
	_ = instrument.Span(r.Context(), spanPrefix+"list_leases.handler", func(ctx context.Context) error {
		req := r.WithContext(ctx)
		return serve(w, req, http.StatusOK, h.listLeases(w, req))
	})
}

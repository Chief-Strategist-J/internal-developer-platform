/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SECRETS MANAGEMENT REST HANDLER (V.3 role 02)

 1. Role:
    - Management endpoints: list, create, add a version, revoke, register the tenant key.
 2. Invariants:
    - No response ever carries a stored secret value; there is no read-value route. Only lease issuing returns a generated password.
    - Secrets are addressed by publicId; changes require If-Match with the current version (AP-07).
    - Errors use platform problem codes only; each route has a handler span and a schema span.
    - Tenant and actor come from the verified token, never from the body.
    - Zero inline comments below this header.
*/
package restv1

import (
	"context"
	stderrors "errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/secrets-management/internal/contracts"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/types"
)

const (
	spanPrefix      = contracts.FeatureName + ".api."
	spanSchema      = contracts.FeatureName + ".schema.from_api"
	ruleTenantKey   = "SEC-TENANT-KEY"
	ruleTarget      = "SEC-LEASE-TARGET"
	ruleGrant       = "SEC-LEASE-GRANT"
	ruleLimitBounds = "API-EC-28"
	listFilterName  = "secrets"
)

type SecretsPort interface {
	LeasesPort
	RegisterTenantKey(ctx context.Context, cmd contracts.KeyCommand) error
	CreateSecret(ctx context.Context, cmd contracts.WriteCommand) (contracts.Secret, error)
	PutVersion(ctx context.Context, cmd contracts.WriteCommand) (contracts.Secret, error)
	RevokeSecret(ctx context.Context, ref contracts.SecretRef) error
	ListSecrets(ctx context.Context, q contracts.ListQuery) ([]contracts.Secret, error)
}

type SecretsHandler struct {
	svc     SecretsPort
	maxPage int
}

func NewSecretsHandler(svc SecretsPort, maxPage int) *SecretsHandler {
	return &SecretsHandler{svc: svc, maxPage: maxPage}
}

type secretBody struct {
	Path  string `json:"path"`
	Value string `json:"value"`
}

type versionBody struct {
	PublicID string `json:"publicId"`
	Value    string `json:"value"`
}

type revokeBody struct {
	PublicID string `json:"publicId"`
}

type keyBody struct {
	KeyURI string `json:"keyUri"`
}

type secretView struct {
	PublicID  string    `json:"publicId"`
	Path      string    `json:"path"`
	Version   int       `json:"version"`
	State     string    `json:"state"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type reply struct {
	data    any
	version int
	page    *types.PageMeta
}

func view(s contracts.Secret) secretView {
	return secretView{PublicID: s.PublicID, Path: s.Path, Version: s.CurrentVersion, State: s.State, UpdatedAt: s.UpdatedAt}
}

func decode[B any](r *http.Request) (B, error) {
	var body B
	if r.Method != http.MethodPost {
		return body, nil
	}
	err := instrument.Span(r.Context(), spanSchema, func(ctx context.Context) error {
		status, code, err := middleware.DecodeStrictJSON(r, &body)
		result := "ok"
		if err != nil {
			result = "rejected"
		}
		instrument.AddEvent(ctx, "validation.result", attribute.String("validation.result", result))
		if err == nil {
			return nil
		}
		return instrument.Originate("validation", &sharedErrors.ApplicationError{StatusCode: status, CanonicalCode: code, Message: "request body is invalid"})
	})
	return body, err
}

func serve[B any](w http.ResponseWriter, r *http.Request, status int, run func(context.Context, contracts.SecretRef, B) (reply, error)) error {
	subject := middleware.GetSubjectFromContext(r.Context())
	if subject == nil {
		return fail(w, r, instrument.Originate("rejected", sharedErrors.NewUnauthorizedError("missing subject")))
	}
	body, err := decode[B](r)
	if err != nil {
		return fail(w, r, err)
	}
	out, err := run(r.Context(), contracts.SecretRef{TenantID: subject.TenantID, Actor: subject.ID}, body)
	if err != nil {
		return fail(w, r, err)
	}
	if out.page != nil {
		r = middleware.WithPageMeta(r, out.page)
	}
	middleware.WriteVersionedSuccessEnvelope(w, r, status, out.data, int64(out.version))
	return nil
}

func problem(err error) *sharedErrors.ApplicationError {
	if appErr, ok := sharedErrors.AsApplicationError(err); ok {
		return appErr
	}
	switch {
	case stderrors.Is(err, contracts.ErrPayloadTooLarge):
		return &sharedErrors.ApplicationError{StatusCode: http.StatusRequestEntityTooLarge, CanonicalCode: "PAYLOAD_TOO_LARGE", Message: "secret value exceeds the size limit"}
	case stderrors.Is(err, contracts.ErrInvalid):
		return sharedErrors.NewValidationError("secret request is invalid")
	case stderrors.Is(err, contracts.ErrNotFound):
		return sharedErrors.NewNotFoundError("secret not found")
	case stderrors.Is(err, contracts.ErrDuplicate):
		return sharedErrors.NewDuplicateResourceError("resource already exists", "")
	case stderrors.Is(err, contracts.ErrVersionConflict):
		return sharedErrors.NewPreconditionFailedError("secret changed since it was read")
	case stderrors.Is(err, contracts.ErrRevoked):
		return sharedErrors.NewConflictError("secret is revoked")
	case stderrors.Is(err, contracts.ErrNoTenantKey):
		return sharedErrors.NewRuleViolationError(ruleTenantKey, "tenant has no active encryption key")
	case stderrors.Is(err, contracts.ErrKeyUnavailable):
		return sharedErrors.NewDownstreamUnavailableError("key management service unavailable")
	}
	return leaseProblem(err)
}

func fail(w http.ResponseWriter, r *http.Request, err error) error {
	appErr := problem(err)
	level := observability.LogLevelWarn
	if appErr.StatusCode >= http.StatusInternalServerError {
		level = observability.LogLevelError
	}
	instrument.Log(r.Context(), level, "secrets request failed", observability.Field{Key: "code", Value: appErr.CanonicalCode})
	middleware.WriteApplicationProblem(w, r, appErr)
	return err
}

func ifMatch(r *http.Request) (int, error) {
	raw := strings.TrimSpace(r.Header.Get("If-Match"))
	if raw == "" {
		return 0, instrument.Originate("validation", sharedErrors.NewPreconditionRequiredError("If-Match is required"))
	}
	version, err := strconv.Atoi(strings.Trim(raw, `"`))
	if err != nil || version < 1 {
		return 0, instrument.Originate("conflict", sharedErrors.NewPreconditionFailedError("If-Match does not match"))
	}
	return version, nil
}

func limitExceedsMaxError(maxPage int) error {
	detail := fmt.Sprintf("limit must be at most %d", maxPage)
	return sharedErrors.NewValidationError(detail, sharedErrors.ProblemFieldError{
		Pointer: "#/limit",
		Detail:  detail,
		Rule:    ruleLimitBounds,
	})
}

func pageLimitError(err error, maxPage int) error {
	appErr, ok := sharedErrors.AsApplicationError(err)
	if !ok || appErr.CanonicalCode != "VALIDATION_FAILED" || len(appErr.Fields) > 0 {
		return err
	}
	detail := appErr.Message
	if maxPage > 0 {
		detail = fmt.Sprintf("limit must be an integer between 1 and %d", maxPage)
	}
	return sharedErrors.NewValidationError(detail, sharedErrors.ProblemFieldError{
		Pointer: "#/limit",
		Detail:  detail,
		Rule:    ruleLimitBounds,
	})
}

func parsePage(r *http.Request, filter string, maxPage int) (middleware.PageRequest, error) {
	req, err := middleware.ParsePageRequest(r, middleware.BuildFilterHash(filter))
	if err != nil {
		return middleware.PageRequest{}, instrument.Originate("validation", pageLimitError(err, maxPage))
	}
	if maxPage > 0 && req.Limit > maxPage {
		if strings.TrimSpace(r.URL.Query().Get("limit")) != "" {
			return middleware.PageRequest{}, instrument.Originate("validation", limitExceedsMaxError(maxPage))
		}
		req.Limit = maxPage
	}
	return req, nil
}

func (h *SecretsHandler) list(r *http.Request) func(context.Context, contracts.SecretRef, struct{}) (reply, error) {
	return func(ctx context.Context, ref contracts.SecretRef, _ struct{}) (reply, error) {
		req, err := parsePage(r.WithContext(ctx), listFilterName, h.maxPage)
		if err != nil {
			return reply{}, err
		}
		found, err := h.svc.ListSecrets(ctx, contracts.ListQuery{TenantID: ref.TenantID, AfterPath: req.LastID, Limit: req.Limit + 1})
		if err != nil {
			return reply{}, err
		}
		page := &types.PageMeta{HasMore: len(found) > req.Limit}
		if page.HasMore {
			found = found[:req.Limit]
			page.NextCursor = middleware.EncodeCursor(req.Tenant, req.FilterHash, req.SortKey, found[len(found)-1].Path)
		}
		views := make([]secretView, 0, len(found))
		for _, s := range found {
			views = append(views, view(s))
		}
		return reply{data: views, page: page}, nil
	}
}

func (h *SecretsHandler) create(ctx context.Context, ref contracts.SecretRef, body secretBody) (reply, error) {
	ref.Path = body.Path
	return write(ctx, ref, body.Value, h.svc.CreateSecret)
}

func (h *SecretsHandler) putVersion(r *http.Request) func(context.Context, contracts.SecretRef, versionBody) (reply, error) {
	return func(ctx context.Context, ref contracts.SecretRef, body versionBody) (reply, error) {
		if err := requireID(body.PublicID); err != nil {
			return reply{}, err
		}
		version, err := ifMatch(r)
		if err != nil {
			return reply{}, err
		}
		ref.PublicID, ref.ExpectedVersion = body.PublicID, version
		return write(ctx, ref, body.Value, h.svc.PutVersion)
	}
}

func (h *SecretsHandler) revoke(r *http.Request) func(context.Context, contracts.SecretRef, revokeBody) (reply, error) {
	return func(ctx context.Context, ref contracts.SecretRef, body revokeBody) (reply, error) {
		if err := requireID(body.PublicID); err != nil {
			return reply{}, err
		}
		version, err := ifMatch(r)
		if err != nil {
			return reply{}, err
		}
		ref.PublicID, ref.ExpectedVersion = body.PublicID, version
		data := map[string]string{"publicId": body.PublicID, "state": contracts.StateRevoked}
		return reply{data: data}, h.svc.RevokeSecret(ctx, ref)
	}
}

func requireID(publicID string) error {
	if publicID != "" {
		return nil
	}
	return instrument.Originate("validation", sharedErrors.NewValidationError("publicId is required"))
}

func write(ctx context.Context, ref contracts.SecretRef, plain string, put func(context.Context, contracts.WriteCommand) (contracts.Secret, error)) (reply, error) {
	value := contracts.NewSecretValue([]byte(plain))
	defer value.Zeroize()
	secret, err := put(ctx, contracts.WriteCommand{SecretRef: ref, Value: value})
	return reply{data: view(secret), version: secret.CurrentVersion}, err
}

func (h *SecretsHandler) registerKey(ctx context.Context, ref contracts.SecretRef, body keyBody) (reply, error) {
	cmd := contracts.KeyCommand{TenantID: ref.TenantID, Actor: ref.Actor, KeyURI: body.KeyURI}
	return reply{data: map[string]string{"keyUri": body.KeyURI}}, h.svc.RegisterTenantKey(ctx, cmd)
}

func (h *SecretsHandler) HandleList(w http.ResponseWriter, r *http.Request) {
	_ = instrument.Span(r.Context(), spanPrefix+"list.handler", func(ctx context.Context) error {
		req := r.WithContext(ctx)
		return serve(w, req, http.StatusOK, h.list(req))
	})
}

func (h *SecretsHandler) HandleCreate(w http.ResponseWriter, r *http.Request) {
	_ = instrument.Span(r.Context(), spanPrefix+"create.handler", func(ctx context.Context) error {
		return serve(w, r.WithContext(ctx), http.StatusCreated, h.create)
	})
}

func (h *SecretsHandler) HandlePutVersion(w http.ResponseWriter, r *http.Request) {
	_ = instrument.Span(r.Context(), spanPrefix+"put_version.handler", func(ctx context.Context) error {
		req := r.WithContext(ctx)
		return serve(w, req, http.StatusOK, h.putVersion(req))
	})
}

func (h *SecretsHandler) HandleRevoke(w http.ResponseWriter, r *http.Request) {
	_ = instrument.Span(r.Context(), spanPrefix+"revoke.handler", func(ctx context.Context) error {
		req := r.WithContext(ctx)
		return serve(w, req, http.StatusOK, h.revoke(req))
	})
}

func (h *SecretsHandler) HandleRegisterKey(w http.ResponseWriter, r *http.Request) {
	_ = instrument.Span(r.Context(), spanPrefix+"register_key.handler", func(ctx context.Context) error {
		return serve(w, r.WithContext(ctx), http.StatusCreated, h.registerKey)
	})
}

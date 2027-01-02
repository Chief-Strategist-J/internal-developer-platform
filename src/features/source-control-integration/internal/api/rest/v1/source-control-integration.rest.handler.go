/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL INTEGRATION REST HANDLER (V.3 role 02, AP-07, H-31)

 1. Role:
    - Exposes strict-JSON REST handlers for providers, URL detection, connections, repositories, and CI bindings/runs.
 2. Invariants:
    - Tenant and actor come exclusively from middleware.GetSubjectFromContext, never from the request body.
    - Optimistic locking mutations require If-Match (428 missing / 412 invalid or conflict).
    - Provider credential/upstream failures map to 503 DEPENDENCY_UNAVAILABLE (H-31) as bare application/problem+json. Zero inline comments below this header.
*/
package restv1

import (
	"context"
	"encoding/json"
	stderrors "errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/constants"
	sharedErrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/kernel"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
	"internal-developer-platform/src/shared/types"
)

const (
	listConnectionsFilter  = "sci-connections"
	listRepositoriesFilter = "sci-repositories"
	listBindingsFilter     = "sci-bindings"
	listRunsFilter         = "sci-runs"
	defaultExplorerPerPage = 30
	maxExplorerPerPage     = 100
	ruleLimitBounds        = "API-EC-28"
)

type SourceControlPort interface {
	Providers() []contracts.ProviderSpec
	CISystems() []contracts.CISpec
	Detect(tenantID, rawURL string) (contracts.DetectedRepository, error)
	RegisterConnection(ctx context.Context, cmd contracts.RegisterConnection) (contracts.Connection, error)
	GetConnection(ctx context.Context, ref contracts.Ref) (contracts.Connection, error)
	ListConnections(ctx context.Context, q contracts.ListQuery) ([]contracts.Connection, error)
	UpdateConnection(ctx context.Context, cmd contracts.UpdateConnection) (contracts.Connection, error)
	VerifyConnection(ctx context.Context, ref contracts.Ref) (contracts.Connection, error)
	SuspendConnection(ctx context.Context, ref contracts.Ref) (contracts.Connection, error)
	ResumeConnection(ctx context.Context, ref contracts.Ref) (contracts.Connection, error)
	RevokeConnection(ctx context.Context, ref contracts.Ref) (contracts.Connection, error)
	RegisterRepository(ctx context.Context, cmd contracts.RegisterRepository) (contracts.Repository, error)
	GetRepository(ctx context.Context, ref contracts.Ref) (contracts.Repository, error)
	ListRepositories(ctx context.Context, q contracts.ListQuery) ([]contracts.Repository, error)
	DeleteRepository(ctx context.Context, ref contracts.Ref) error
	RotateWebhookSecret(ctx context.Context, ref contracts.Ref) (contracts.Repository, error)
	CreateBinding(ctx context.Context, cmd contracts.CreateBinding) (contracts.CIBinding, error)
	ListBindings(ctx context.Context, q contracts.ListQuery) ([]contracts.CIBinding, error)
	TriggerRun(ctx context.Context, cmd contracts.TriggerRun) (contracts.CIRun, error)
	ListRuns(ctx context.Context, q contracts.ListQuery) ([]contracts.CIRun, error)
	GetRun(ctx context.Context, ref contracts.Ref) (contracts.CIRun, error)
	ExchangeGitHubOAuth(ctx context.Context, cmd contracts.ExchangeOAuthCommand) (contracts.OAuthExchangeResult, error)
	ListOrganizations(ctx context.Context, ref contracts.Ref) ([]contracts.Organization, error)
	ListRemoteRepositories(ctx context.Context, ref contracts.Ref, org string, page contracts.ExplorerPage) ([]contracts.RemoteRepository, error)
	SyncRepositories(ctx context.Context, cmd contracts.SyncRepositoriesCommand) ([]contracts.Repository, contracts.SkippedRepositories, error)
	ListBranches(ctx context.Context, q contracts.BranchQuery) ([]contracts.BranchDetail, error)
	ListDockerfiles(ctx context.Context, q contracts.DockerfileQuery) ([]contracts.DockerfileEntry, contracts.DiscoveryMeta, error)
	InspectDockerfile(ctx context.Context, q contracts.DockerfileInspectQuery) (contracts.DockerfileDetail, error)
	ListServices(ctx context.Context, q contracts.ServicesQuery) ([]contracts.ServiceEntry, contracts.DiscoveryMeta, error)
	GetBranch(ctx context.Context, q contracts.BranchQuery) (contracts.BranchDetail, error)
	ListCommits(ctx context.Context, q contracts.CommitQuery) ([]contracts.CommitSummary, error)
	GetCommit(ctx context.Context, q contracts.CommitRefQuery) (contracts.CommitDetail, error)
	ListCommitFiles(ctx context.Context, q contracts.CommitRefQuery) ([]contracts.CommitFile, error)
	GetCommitDiff(ctx context.Context, q contracts.CommitRefQuery) (contracts.CommitDiff, error)
	ListCommitWorkflowRuns(ctx context.Context, q contracts.CommitRefQuery) ([]contracts.WorkflowRunDetail, error)
	ListCommitPullRequests(ctx context.Context, q contracts.CommitRefQuery) ([]contracts.CommitPullRequest, error)
	CompareRefs(ctx context.Context, q contracts.CompareQuery) (contracts.CompareResult, error)
	GetBranchProtection(ctx context.Context, q contracts.BranchQuery) (contracts.BranchProtection, error)
	ListWorkflows(ctx context.Context, q contracts.WorkflowListQuery) ([]contracts.Workflow, error)
	ListWorkflowRuns(ctx context.Context, q contracts.WorkflowRunListQuery) ([]contracts.WorkflowRunDetail, error)
	GetWorkflowRun(ctx context.Context, q contracts.WorkflowRunQuery) (contracts.WorkflowRunDetail, error)
	ListWorkflowRunJobs(ctx context.Context, q contracts.WorkflowRunQuery) ([]contracts.WorkflowJob, error)
	GetWorkflowRunLogs(ctx context.Context, q contracts.WorkflowLogQuery) (contracts.WorkflowLogsResult, error)
	ListWorkflowRunArtifacts(ctx context.Context, q contracts.WorkflowRunQuery) ([]contracts.WorkflowArtifact, error)
	DispatchWorkflow(ctx context.Context, cmd contracts.DispatchWorkflowCommand) (contracts.ActionOutcome, error)
	RerunWorkflow(ctx context.Context, cmd contracts.WorkflowRunActionCommand) (contracts.ActionOutcome, error)
	RerunFailedJobs(ctx context.Context, cmd contracts.WorkflowRunActionCommand) (contracts.ActionOutcome, error)
	CancelWorkflowRun(ctx context.Context, cmd contracts.WorkflowRunActionCommand) (contracts.ActionOutcome, error)
	EnqueueLocalGit(ctx context.Context, cmd contracts.LocalGitCommand) (contracts.LocalGitJobView, error)
	LocalGitStatus(ctx context.Context, q contracts.LocalGitStatusQuery) (contracts.LocalGitStatus, error)
	ListLocalGitJobs(ctx context.Context, q contracts.ListQuery) ([]contracts.LocalGitJobView, error)
	GetLocalGitJob(ctx context.Context, q contracts.LocalGitJobQuery) (contracts.LocalGitJobDetail, error)
	ListDeadLetters(ctx context.Context, q contracts.ListQuery) ([]contracts.DeadLetterItem, error)
	ReplayDeadLetter(ctx context.Context, cmd contracts.ReplayWebhookCommand) (contracts.DeadLetterItem, error)
	IngestWebhook(ctx context.Context, d contracts.WebhookDelivery) (contracts.WebhookResult, error)
}

type SourceControlHandler struct {
	svc            SourceControlPort
	maxPage        int
	maxWebhookBody int64
	webhookTimeout contracts.Span
	webhookRPM     int
}

func NewSourceControlHandler(svc SourceControlPort, cfg contracts.Config) *SourceControlHandler {
	timeout := contracts.Span(max(1, cfg.WebhookDeadlineSeconds)) * 1e9
	return &SourceControlHandler{
		svc:            svc,
		maxPage:        max(1, cfg.MaxListLimit),
		maxWebhookBody: int64(max(1, cfg.WebhookMaxBodyBytes)),
		webhookTimeout: timeout,
		webhookRPM:     max(1, cfg.WebhookRatePerMinute),
	}
}

type detectBody struct {
	URL string `json:"url"`
}

type registerConnectionBody struct {
	Provider       string            `json:"provider"`
	Name           string            `json:"name"`
	BaseURL        string            `json:"baseUrl"`
	AuthScheme     string            `json:"authScheme"`
	CredentialRefs map[string]string `json:"credentialRefs"`
	CABundleRef    string            `json:"caBundleRef"`
}

type updateConnectionBody struct {
	Name           *string           `json:"name"`
	CredentialRefs map[string]string `json:"credentialRefs"`
}

type registerRepositoryBody struct {
	ConnectionID      string   `json:"connectionId"`
	Owner             string   `json:"owner"`
	Name              string   `json:"name"`
	ServiceRef        string   `json:"serviceRef"`
	Purposes          []string `json:"purposes"`
	BranchPolicy      string   `json:"branchPolicy"`
	ProtectedBranches []string `json:"protectedBranches"`
}

type createBindingBody struct {
	CISystem      string `json:"ciSystem"`
	PipelineRef   string `json:"pipelineRef"`
	Endpoint      string `json:"endpoint"`
	CredentialRef string `json:"credentialRef"`
	DefaultRef    string `json:"defaultRef"`
}

type triggerRunBody struct {
	Ref       string `json:"ref"`
	CommitSHA string `json:"commitSha"`
}

type connectionView struct {
	ConnectionID string             `json:"connectionId"`
	Provider     string             `json:"provider"`
	Name         string             `json:"name"`
	BaseURL      string             `json:"baseUrl"`
	AuthScheme   string             `json:"authScheme"`
	Scopes       []string           `json:"scopes,omitempty"`
	State        string             `json:"state"`
	StateReason  string             `json:"stateReason,omitempty"`
	Version      int64              `json:"version"`
	VerifiedAt   *contracts.Instant `json:"verifiedAt,omitempty"`
	CreatedAt    contracts.Instant  `json:"createdAt"`
	UpdatedAt    contracts.Instant  `json:"updatedAt"`
}

type repositoryView struct {
	RepositoryID      string            `json:"repositoryId"`
	ConnectionID      string            `json:"connectionId"`
	Owner             string            `json:"owner"`
	Name              string            `json:"name"`
	DefaultBranch     string            `json:"defaultBranch"`
	ServiceRef        string            `json:"serviceRef,omitempty"`
	Purposes          []string          `json:"purposes"`
	BranchPolicy      string            `json:"branchPolicy"`
	ProtectedBranches []string          `json:"protectedBranches"`
	State             string            `json:"state"`
	Version           int64             `json:"version"`
	CreatedAt         contracts.Instant `json:"createdAt"`
	UpdatedAt         contracts.Instant `json:"updatedAt"`
}

type bindingView struct {
	BindingID   string            `json:"bindingId"`
	Repository  string            `json:"repositoryId"`
	CISystem    string            `json:"ciSystem"`
	PipelineRef string            `json:"pipelineRef"`
	Endpoint    string            `json:"endpoint,omitempty"`
	DefaultRef  string            `json:"defaultRef"`
	Version     int64             `json:"version"`
	CreatedAt   contracts.Instant `json:"createdAt"`
}

type runView struct {
	RunID       string             `json:"runId"`
	BindingID   string             `json:"bindingId"`
	ExternalID  string             `json:"externalId,omitempty"`
	ExternalURL string             `json:"externalUrl,omitempty"`
	Ref         string             `json:"ref"`
	CommitSHA   string             `json:"commitSha"`
	State       string             `json:"state"`
	Version     int64              `json:"version"`
	CreatedAt   contracts.Instant  `json:"createdAt"`
	UpdatedAt   contracts.Instant  `json:"updatedAt"`
	FinishedAt  *contracts.Instant `json:"finishedAt,omitempty"`
	History     json.RawMessage    `json:"history,omitempty"`
}

func viewConnection(c contracts.Connection) connectionView {
	return connectionView{
		ConnectionID: c.PublicID, Provider: c.Provider, Name: c.Name, BaseURL: c.BaseURL,
		AuthScheme: c.AuthScheme, Scopes: c.Scopes, State: c.State, StateReason: c.StateReason,
		Version: c.Version, VerifiedAt: c.VerifiedAt, CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt,
	}
}

func viewRepository(r contracts.Repository) repositoryView {
	return repositoryView{
		RepositoryID: r.PublicID, ConnectionID: r.ConnectionID, Owner: r.Owner, Name: r.Name,
		DefaultBranch: r.DefaultBranch, ServiceRef: r.ServiceRef, Purposes: r.Purposes, BranchPolicy: r.BranchPolicy,
		ProtectedBranches: r.ProtectedBranches, State: r.State, Version: r.Version, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
}

func viewBinding(b contracts.CIBinding) bindingView {
	return bindingView{
		BindingID: b.PublicID, Repository: b.RepositoryID, CISystem: b.CISystem, PipelineRef: b.PipelineRef,
		Endpoint: b.Endpoint, DefaultRef: b.DefaultRef, Version: b.Version, CreatedAt: b.CreatedAt,
	}
}

func viewRun(r contracts.CIRun) runView {
	return runView{
		RunID: r.PublicID, BindingID: r.BindingID, ExternalID: r.ProviderRunID, ExternalURL: r.URL,
		Ref: r.Ref, CommitSHA: r.CommitSHA, State: r.State, Version: r.Version,
		CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt, FinishedAt: r.FinishedAt, History: r.History,
	}
}

func problem(err error) *sharedErrors.ApplicationError {
	if appErr, ok := sharedErrors.AsApplicationError(err); ok {
		return appErr
	}
	if mapped := specialProblem(err); mapped != nil {
		return mapped
	}
	if de, ok := contracts.AsDomainError(err); ok {
		return domainProblem(de)
	}
	return middleware.MapErrorToApplicationError(err)
}

func specialProblem(err error) *sharedErrors.ApplicationError {
	switch {
	case stderrors.Is(err, contracts.ErrCredentialRejected):
		return sharedErrors.NewDownstreamUnavailableError("the provider rejected the access token; reconnect with a valid token")
	case stderrors.Is(err, contracts.ErrProviderUnavailable),
		stderrors.Is(err, contracts.ErrOutcomeUnknown),
		stderrors.Is(err, contracts.ErrKillSwitch),
		stderrors.Is(err, contracts.ErrResponseTooLarge), stderrors.Is(err, contracts.ErrThrottled):
		return sharedErrors.NewDownstreamUnavailableError("source control provider is unavailable")
	case stderrors.Is(err, contracts.ErrWebhookUnauthorized):
		return sharedErrors.NewUnauthorizedError("webhook rejected")
	case stderrors.Is(err, contracts.ErrWebhookTooLarge):
		return &sharedErrors.ApplicationError{StatusCode: http.StatusRequestEntityTooLarge, CanonicalCode: constants.ErrCodePayloadTooLarge, Message: "webhook body exceeds limit"}
	case stderrors.Is(err, contracts.ErrWebhookThrottled):
		return sharedErrors.NewDownstreamRateLimitedError("rate limit exceeded")
	case stderrors.Is(err, contracts.ErrVersionConflict):
		return sharedErrors.NewPreconditionFailedError("resource version changed since read")
	case stderrors.Is(err, contracts.ErrDuplicate):
		return sharedErrors.NewDuplicateResourceError("source control resource already exists", "")
	case stderrors.Is(err, contracts.ErrLimitReached):
		return sharedErrors.NewPlanLimitReachedError("SCI-LIMIT", "configured quota limit reached")
	case stderrors.Is(err, contracts.ErrIdempotencyReuse):
		return sharedErrors.NewIdempotencyKeyReusedError("idempotency key reused with different parameters")
	default:
		return nil
	}
}

func domainProblem(de *contracts.DomainError) *sharedErrors.ApplicationError {
	switch de.Kind {
	case kernel.PortErrorNotFound:
		return sharedErrors.NewNotFoundError(de.Message)
	case kernel.PortErrorConflict:
		return sharedErrors.NewConflictError(de.Message)
	case kernel.PortErrorRejected:
		rule := de.Rule
		if rule == "" {
			rule = de.Code
		}
		return sharedErrors.NewRuleViolationError(rule, de.Message)
	case kernel.PortErrorInvalid:
		return sharedErrors.NewValidationError(de.Message)
	default:
		return middleware.MapErrorToApplicationError(de)
	}
}

func fail(w http.ResponseWriter, r *http.Request, err error) error {
	appErr := problem(err)
	level := observability.LogLevelWarn
	if appErr.StatusCode >= http.StatusInternalServerError {
		level = observability.LogLevelError
	}
	instrument.Log(r.Context(), level, "source control request failed", observability.Field{Key: "code", Value: appErr.CanonicalCode})
	middleware.WriteApplicationProblem(w, r, appErr)
	return err
}

func traced(w http.ResponseWriter, r *http.Request, name string, fn func(*http.Request) error) {
	if err := instrument.Span(r.Context(), contracts.SpanAPIPrefix+name+".handler", func(ctx context.Context) error {
		req := r.WithContext(ctx)
		if err := fn(req); err != nil {
			return fail(w, req, instrument.Originate(contracts.ErrorType(err), err))
		}
		return nil
	}); err != nil {
		instrument.Log(r.Context(), observability.LogLevelDebug, "source control request errored", observability.Field{Key: "handler", Value: name})
	}
}

func subjectFrom(r *http.Request) (*authz.SubjectContext, error) {
	subject := middleware.GetSubjectFromContext(r.Context())
	if subject == nil || subject.TenantID == "" {
		return nil, sharedErrors.NewUnauthorizedError("missing authenticated subject")
	}
	return subject, nil
}

func ifMatch(r *http.Request) (int64, error) {
	raw := strings.TrimSpace(r.Header.Get("If-Match"))
	if raw == "" {
		return 0, sharedErrors.NewPreconditionRequiredError("If-Match is required")
	}
	version, err := strconv.ParseInt(strings.Trim(raw, `"`), 10, 64)
	if err != nil || version < 1 {
		return 0, sharedErrors.NewPreconditionFailedError("If-Match version is invalid")
	}
	return version, nil
}

func validateQueryParams(r *http.Request, allowed ...string) error {
	for key := range r.URL.Query() {
		if !containsString(allowed, key) {
			return sharedErrors.NewValidationError("unsupported query parameter: " + key).AtQuery(key)
		}
	}
	return nil
}

func containsString(list []string, target string) bool {
	for _, item := range list {
		if item == target {
			return true
		}
	}
	return false
}

func decodeValidationErr(status int, code string, err error) error {
	return &sharedErrors.ApplicationError{StatusCode: status, CanonicalCode: code, Message: err.Error()}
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
	if !ok || appErr.CanonicalCode != constants.ErrCodeValidationFailed || len(appErr.Fields) > 0 {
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

func (h *SourceControlHandler) parsePage(r *http.Request, filter string) (middleware.PageRequest, error) {
	req, err := middleware.ParsePageRequest(r, filter)
	if err != nil {
		return middleware.PageRequest{}, pageLimitError(err, h.maxPage)
	}
	if h.maxPage > 0 && req.Limit > h.maxPage {
		if strings.TrimSpace(r.URL.Query().Get("limit")) != "" {
			return middleware.PageRequest{}, limitExceedsMaxError(h.maxPage)
		}
		req.Limit = h.maxPage
	}
	return req, nil
}

type providersView struct {
	Providers []contracts.ProviderSpec `json:"providers"`
	CISystems []contracts.CISpec       `json:"ciSystems"`
}

func (h *SourceControlHandler) HandleProviders(w http.ResponseWriter, r *http.Request) {
	traced(w, r, "providers", func(req *http.Request) error {
		if _, err := subjectFrom(req); err != nil {
			return err
		}
		middleware.WriteVersionedSuccessEnvelope(w, req, http.StatusOK, providersView{
			Providers: h.svc.Providers(),
			CISystems: h.svc.CISystems(),
		}, 0)
		return nil
	})
}

func (h *SourceControlHandler) HandleDetect(w http.ResponseWriter, r *http.Request) {
	traced(w, r, "detect", func(req *http.Request) error {
		sub, err := subjectFrom(req)
		if err != nil {
			return err
		}
		var body detectBody
		if st, code, dErr := middleware.DecodeStrictJSON(req, &body); dErr != nil {
			return decodeValidationErr(st, code, dErr)
		}
		det, err := h.svc.Detect(sub.TenantID, body.URL)
		if err != nil {
			return err
		}
		middleware.WriteVersionedSuccessEnvelope(w, req, http.StatusOK, det, 0)
		return nil
	})
}

func (h *SourceControlHandler) HandleRegisterConnection(w http.ResponseWriter, r *http.Request) {
	traced(w, r, "register_connection", func(req *http.Request) error {
		sub, err := subjectFrom(req)
		if err != nil {
			return err
		}
		var body registerConnectionBody
		if st, code, dErr := middleware.DecodeStrictJSON(req, &body); dErr != nil {
			return decodeValidationErr(st, code, dErr)
		}
		conn, err := h.svc.RegisterConnection(req.Context(), contracts.RegisterConnection{
			TenantID: sub.TenantID, Actor: sub.ID, Provider: body.Provider, Name: body.Name,
			BaseURL: body.BaseURL, AuthScheme: body.AuthScheme, CredentialRefs: body.CredentialRefs,
			CABundleRef: body.CABundleRef, Origin: contracts.OriginAPI,
		})
		if err != nil {
			return err
		}
		middleware.WriteVersionedSuccessEnvelope(w, req, http.StatusCreated, viewConnection(conn), int64(conn.Version))
		return nil
	})
}

func (h *SourceControlHandler) HandleListConnections(w http.ResponseWriter, r *http.Request) {
	traced(w, r, "list_connections", func(req *http.Request) error {
		sub, err := subjectFrom(req)
		if err != nil {
			return err
		}
		if err := validateQueryParams(req, "limit", "cursor", "state"); err != nil {
			return err
		}
		state := req.URL.Query().Get("state")
		pageReq, err := h.parsePage(req, middleware.BuildFilterHash(listConnectionsFilter, "state="+state))
		if err != nil {
			return err
		}
		limit := pageReq.Limit
		items, err := h.svc.ListConnections(req.Context(), contracts.ListQuery{
			TenantID: sub.TenantID, AfterID: pageReq.LastID, Limit: limit + 1, StateFilter: state,
		})
		if err != nil {
			return err
		}
		page, trimmed := paginateConnections(items, pageReq, limit)
		views := make([]connectionView, 0, len(trimmed))
		for _, item := range trimmed {
			views = append(views, viewConnection(item))
		}
		middleware.WriteVersionedSuccessEnvelope(w, middleware.WithPageMeta(req, page), http.StatusOK, views, 0)
		return nil
	})
}

func paginateConnections(items []contracts.Connection, pageReq middleware.PageRequest, limit int) (*types.PageMeta, []contracts.Connection) {
	page := &types.PageMeta{HasMore: len(items) > limit}
	if page.HasMore {
		items = items[:limit]
		page.NextCursor = middleware.EncodeCursor(pageReq.Tenant, pageReq.FilterHash, pageReq.SortKey, items[len(items)-1].PublicID)
	}
	return page, items
}

func (h *SourceControlHandler) HandleGetConnection(w http.ResponseWriter, r *http.Request) {
	traced(w, r, "get_connection", func(req *http.Request) error {
		sub, err := subjectFrom(req)
		if err != nil {
			return err
		}
		conn, err := h.svc.GetConnection(req.Context(), contracts.Ref{TenantID: sub.TenantID, Actor: sub.ID, PublicID: req.PathValue("id")})
		if err != nil {
			return err
		}
		middleware.WriteVersionedSuccessEnvelope(w, req, http.StatusOK, viewConnection(conn), int64(conn.Version))
		return nil
	})
}

func (h *SourceControlHandler) HandleUpdateConnection(w http.ResponseWriter, r *http.Request) {
	traced(w, r, "update_connection", func(req *http.Request) error {
		sub, err := subjectFrom(req)
		if err != nil {
			return err
		}
		ver, err := ifMatch(req)
		if err != nil {
			return err
		}
		var body updateConnectionBody
		if st, code, dErr := middleware.DecodeStrictJSON(req, &body); dErr != nil {
			return decodeValidationErr(st, code, dErr)
		}
		conn, err := h.svc.UpdateConnection(req.Context(), contracts.UpdateConnection{
			Ref:            contracts.Ref{TenantID: sub.TenantID, Actor: sub.ID, PublicID: req.PathValue("id"), ExpectedVersion: ver},
			Name:           body.Name,
			CredentialRefs: body.CredentialRefs,
		})
		if err != nil {
			return err
		}
		middleware.WriteVersionedSuccessEnvelope(w, req, http.StatusOK, viewConnection(conn), int64(conn.Version))
		return nil
	})
}

func (h *SourceControlHandler) connectionTransition(w http.ResponseWriter, r *http.Request, name string, requireIfMatch bool, fn func(context.Context, contracts.Ref) (contracts.Connection, error)) {
	traced(w, r, name, func(req *http.Request) error {
		sub, err := subjectFrom(req)
		if err != nil {
			return err
		}
		ver := int64(0)
		if requireIfMatch {
			ver, err = ifMatch(req)
			if err != nil {
				return err
			}
		}
		conn, err := fn(req.Context(), contracts.Ref{TenantID: sub.TenantID, Actor: sub.ID, PublicID: req.PathValue("id"), ExpectedVersion: ver})
		if err != nil {
			return err
		}
		middleware.WriteVersionedSuccessEnvelope(w, req, http.StatusOK, viewConnection(conn), int64(conn.Version))
		return nil
	})
}

func (h *SourceControlHandler) HandleVerifyConnection(w http.ResponseWriter, r *http.Request) {
	h.connectionTransition(w, r, "verify_connection", false, h.svc.VerifyConnection)
}

func (h *SourceControlHandler) HandleSuspendConnection(w http.ResponseWriter, r *http.Request) {
	h.connectionTransition(w, r, "suspend_connection", true, h.svc.SuspendConnection)
}

func (h *SourceControlHandler) HandleResumeConnection(w http.ResponseWriter, r *http.Request) {
	h.connectionTransition(w, r, "resume_connection", true, h.svc.ResumeConnection)
}

func (h *SourceControlHandler) HandleRevokeConnection(w http.ResponseWriter, r *http.Request) {
	h.connectionTransition(w, r, "revoke_connection", true, h.svc.RevokeConnection)
}

func (h *SourceControlHandler) HandleRegisterRepository(w http.ResponseWriter, r *http.Request) {
	traced(w, r, "register_repository", func(req *http.Request) error {
		sub, err := subjectFrom(req)
		if err != nil {
			return err
		}
		var body registerRepositoryBody
		if st, code, dErr := middleware.DecodeStrictJSON(req, &body); dErr != nil {
			return decodeValidationErr(st, code, dErr)
		}
		repo, err := h.svc.RegisterRepository(req.Context(), contracts.RegisterRepository{
			TenantID: sub.TenantID, Actor: sub.ID, ConnectionID: body.ConnectionID, Owner: body.Owner,
			Name: body.Name, ServiceRef: body.ServiceRef, Purposes: body.Purposes,
			BranchPolicy: body.BranchPolicy, ProtectedBranches: body.ProtectedBranches,
		})
		if err != nil {
			return err
		}
		middleware.WriteVersionedSuccessEnvelope(w, req, http.StatusCreated, viewRepository(repo), int64(repo.Version))
		return nil
	})
}

func (h *SourceControlHandler) HandleListRepositories(w http.ResponseWriter, r *http.Request) {
	traced(w, r, "list_repositories", func(req *http.Request) error {
		sub, err := subjectFrom(req)
		if err != nil {
			return err
		}
		if err := validateQueryParams(req, "limit", "cursor", "connectionId", "serviceRef"); err != nil {
			return err
		}
		connID, svcRef := req.URL.Query().Get("connectionId"), req.URL.Query().Get("serviceRef")
		pageReq, err := h.parsePage(req, middleware.BuildFilterHash(listRepositoriesFilter, "connectionId="+connID, "serviceRef="+svcRef))
		if err != nil {
			return err
		}
		limit := pageReq.Limit
		items, err := h.svc.ListRepositories(req.Context(), contracts.ListQuery{
			TenantID: sub.TenantID, AfterID: pageReq.LastID, Limit: limit + 1,
			ParentID: connID, ServiceRef: svcRef,
		})
		if err != nil {
			return err
		}
		page, views := paginateRepositories(items, pageReq, limit)
		middleware.WriteVersionedSuccessEnvelope(w, middleware.WithPageMeta(req, page), http.StatusOK, views, 0)
		return nil
	})
}

func paginateRepositories(items []contracts.Repository, pageReq middleware.PageRequest, limit int) (*types.PageMeta, []repositoryView) {
	page := &types.PageMeta{HasMore: len(items) > limit}
	if page.HasMore {
		items = items[:limit]
		page.NextCursor = middleware.EncodeCursor(pageReq.Tenant, pageReq.FilterHash, pageReq.SortKey, items[len(items)-1].PublicID)
	}
	views := make([]repositoryView, 0, len(items))
	for _, item := range items {
		views = append(views, viewRepository(item))
	}
	return page, views
}

func (h *SourceControlHandler) HandleGetRepository(w http.ResponseWriter, r *http.Request) {
	traced(w, r, "get_repository", func(req *http.Request) error {
		sub, err := subjectFrom(req)
		if err != nil {
			return err
		}
		repo, err := h.svc.GetRepository(req.Context(), contracts.Ref{TenantID: sub.TenantID, Actor: sub.ID, PublicID: req.PathValue("id")})
		if err != nil {
			return err
		}
		middleware.WriteVersionedSuccessEnvelope(w, req, http.StatusOK, viewRepository(repo), int64(repo.Version))
		return nil
	})
}

type deletedView struct {
	Deleted bool `json:"deleted"`
}

func (h *SourceControlHandler) HandleDeleteRepository(w http.ResponseWriter, r *http.Request) {
	traced(w, r, "delete_repository", func(req *http.Request) error {
		sub, err := subjectFrom(req)
		if err != nil {
			return err
		}
		ver, err := ifMatch(req)
		if err != nil {
			return err
		}
		if err := h.svc.DeleteRepository(req.Context(), contracts.Ref{TenantID: sub.TenantID, Actor: sub.ID, PublicID: req.PathValue("id"), ExpectedVersion: ver}); err != nil {
			return err
		}
		middleware.WriteVersionedSuccessEnvelope(w, req, http.StatusOK, deletedView{Deleted: true}, 0)
		return nil
	})
}

func (h *SourceControlHandler) HandleRotateWebhookSecret(w http.ResponseWriter, r *http.Request) {
	traced(w, r, "rotate_webhook_secret", func(req *http.Request) error {
		sub, err := subjectFrom(req)
		if err != nil {
			return err
		}
		ver, err := ifMatch(req)
		if err != nil {
			return err
		}
		repo, err := h.svc.RotateWebhookSecret(req.Context(), contracts.Ref{TenantID: sub.TenantID, Actor: sub.ID, PublicID: req.PathValue("id"), ExpectedVersion: ver})
		if err != nil {
			return err
		}
		middleware.WriteVersionedSuccessEnvelope(w, req, http.StatusOK, viewRepository(repo), int64(repo.Version))
		return nil
	})
}

func (h *SourceControlHandler) HandleCreateBinding(w http.ResponseWriter, r *http.Request) {
	traced(w, r, "create_ci_binding", func(req *http.Request) error {
		sub, err := subjectFrom(req)
		if err != nil {
			return err
		}
		var body createBindingBody
		if st, code, dErr := middleware.DecodeStrictJSON(req, &body); dErr != nil {
			return decodeValidationErr(st, code, dErr)
		}
		binding, err := h.svc.CreateBinding(req.Context(), contracts.CreateBinding{
			Ref:      contracts.Ref{TenantID: sub.TenantID, Actor: sub.ID, PublicID: req.PathValue("id")},
			CISystem: body.CISystem, PipelineRef: body.PipelineRef, Endpoint: body.Endpoint,
			CredentialRef: body.CredentialRef, DefaultRef: body.DefaultRef,
		})
		if err != nil {
			return err
		}
		middleware.WriteVersionedSuccessEnvelope(w, req, http.StatusCreated, viewBinding(binding), int64(binding.Version))
		return nil
	})
}

func (h *SourceControlHandler) HandleListBindings(w http.ResponseWriter, r *http.Request) {
	traced(w, r, "list_ci_bindings", func(req *http.Request) error {
		sub, err := subjectFrom(req)
		if err != nil {
			return err
		}
		if err := validateQueryParams(req, "limit", "cursor"); err != nil {
			return err
		}
		pageReq, err := h.parsePage(req, middleware.BuildFilterHash(listBindingsFilter, "repo="+req.PathValue("id")))
		if err != nil {
			return err
		}
		limit := pageReq.Limit
		items, err := h.svc.ListBindings(req.Context(), contracts.ListQuery{
			TenantID: sub.TenantID, AfterID: pageReq.LastID, Limit: limit + 1, ParentID: req.PathValue("id"),
		})
		if err != nil {
			return err
		}
		page, trimmed := paginateBindings(items, pageReq, limit)
		views := make([]bindingView, 0, len(trimmed))
		for _, item := range trimmed {
			views = append(views, viewBinding(item))
		}
		middleware.WriteVersionedSuccessEnvelope(w, middleware.WithPageMeta(req, page), http.StatusOK, views, 0)
		return nil
	})
}

func paginateBindings(items []contracts.CIBinding, pageReq middleware.PageRequest, limit int) (*types.PageMeta, []contracts.CIBinding) {
	page := &types.PageMeta{HasMore: len(items) > limit}
	if page.HasMore {
		items = items[:limit]
		page.NextCursor = middleware.EncodeCursor(pageReq.Tenant, pageReq.FilterHash, pageReq.SortKey, items[len(items)-1].PublicID)
	}
	return page, items
}

func (h *SourceControlHandler) HandleTriggerRun(w http.ResponseWriter, r *http.Request) {
	traced(w, r, "trigger_ci_run", func(req *http.Request) error {
		sub, err := subjectFrom(req)
		if err != nil {
			return err
		}
		var body triggerRunBody
		if st, code, dErr := middleware.DecodeStrictJSON(req, &body); dErr != nil {
			return decodeValidationErr(st, code, dErr)
		}
		run, err := h.svc.TriggerRun(req.Context(), contracts.TriggerRun{
			TenantID: sub.TenantID, Actor: sub.ID, BindingID: req.PathValue("id"), Ref: body.Ref, CommitSHA: body.CommitSHA,
		})
		if err != nil {
			return err
		}
		middleware.WriteVersionedSuccessEnvelope(w, req, http.StatusCreated, viewRun(run), int64(run.Version))
		return nil
	})
}

func (h *SourceControlHandler) HandleListRuns(w http.ResponseWriter, r *http.Request) {
	traced(w, r, "list_ci_runs", func(req *http.Request) error {
		sub, err := subjectFrom(req)
		if err != nil {
			return err
		}
		if err := validateQueryParams(req, "limit", "cursor"); err != nil {
			return err
		}
		pageReq, err := h.parsePage(req, middleware.BuildFilterHash(listRunsFilter, "binding="+req.PathValue("id")))
		if err != nil {
			return err
		}
		limit := pageReq.Limit
		items, err := h.svc.ListRuns(req.Context(), contracts.ListQuery{
			TenantID: sub.TenantID, AfterID: pageReq.LastID, Limit: limit + 1, ParentID: req.PathValue("id"),
		})
		if err != nil {
			return err
		}
		page, trimmed := paginateRuns(items, pageReq, limit)
		views := make([]runView, 0, len(trimmed))
		for _, item := range trimmed {
			views = append(views, viewRun(item))
		}
		middleware.WriteVersionedSuccessEnvelope(w, middleware.WithPageMeta(req, page), http.StatusOK, views, 0)
		return nil
	})
}

func paginateRuns(items []contracts.CIRun, pageReq middleware.PageRequest, limit int) (*types.PageMeta, []contracts.CIRun) {
	page := &types.PageMeta{HasMore: len(items) > limit}
	if page.HasMore {
		items = items[:limit]
		page.NextCursor = middleware.EncodeCursor(pageReq.Tenant, pageReq.FilterHash, pageReq.SortKey, items[len(items)-1].PublicID)
	}
	return page, items
}

func (h *SourceControlHandler) HandleGetRun(w http.ResponseWriter, r *http.Request) {
	traced(w, r, "get_ci_run", func(req *http.Request) error {
		sub, err := subjectFrom(req)
		if err != nil {
			return err
		}
		run, err := h.svc.GetRun(req.Context(), contracts.Ref{TenantID: sub.TenantID, Actor: sub.ID, PublicID: req.PathValue("id")})
		if err != nil {
			return err
		}
		middleware.WriteVersionedSuccessEnvelope(w, req, http.StatusOK, viewRun(run), int64(run.Version))
		return nil
	})
}

/*
ALGORITHM & ARCHITECTURE BLUEPRINT: GCP PROJECT ONBOARDING HTTP ADAPTER (V.3 role 11, I-04..I-15, I-145..I-147)

 1. Role:
    - Production HTTP/REST client for GCP Resource Manager v3, Service Usage v1, and Cloud Billing v1
    wrapped with ResilienceExecutor (bulkhead, circuit breaker, bounded retry with jitter).
 2. Invariants:
    - Fail-closed when unconfigured, erroring, or kill-switched (I-06, I-15).
    - Blocks HTTP redirects (I-146) and caps response body to 4 MiB (I-147).
    - Zero inline comments below this header; <= 30 lines per function.
*/
package adapters

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/environment-management/internal/contracts"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/constants"
	"internal-developer-platform/src/shared/errors"
)

const (
	resourceManagerIntegrationID = "environment-management-gcp-resourcemanager"
	serviceUsageIntegrationID    = "environment-management-gcp-serviceusage"
	cloudBillingIntegrationID    = "environment-management-gcp-billing"
	maxGCPResponseBytes          = 4 * 1024 * 1024
	defaultGCPHTTPTimeout        = 15 * time.Second
)

type GCPHTTPProvisionerAdapter struct {
	resourceManagerBaseURL string
	serviceUsageBaseURL    string
	cloudBillingBaseURL    string
	bearerToken            string
	endpoints              map[string]string
	tokenProvider          func(context.Context, string) (string, error)
	client                 *http.Client
	executor               *resilience.ResilienceExecutor
	disabled               atomic.Bool
}

func NewGCPHTTPProvisionerAdapter(rmBase, suBase, cbBase, bearerToken string, timeout time.Duration) *GCPHTTPProvisionerAdapter {
	if timeout <= 0 {
		timeout = defaultGCPHTTPTimeout
	}
	return &GCPHTTPProvisionerAdapter{
		resourceManagerBaseURL: strings.TrimRight(strings.TrimSpace(rmBase), "/"),
		serviceUsageBaseURL:    strings.TrimRight(strings.TrimSpace(suBase), "/"),
		cloudBillingBaseURL:    strings.TrimRight(strings.TrimSpace(cbBase), "/"),
		bearerToken:            strings.TrimSpace(bearerToken),
		endpoints:              make(map[string]string),
		executor:               resilience.NewResilienceExecutor(resilience.DefaultResilienceConfig()),
		client: resilience.NewHTTPClient(resilience.HTTPClientConfig{
			Timeout:            timeout,
			BlockRedirects:     true,
			RedirectErrMessage: "GCP HTTP redirect blocked per I-146",
		}),
	}
}

func (a *GCPHTTPProvisionerAdapter) SetEndpoints(endpoints map[string]string) {
	if endpoints != nil {
		a.endpoints = endpoints
	}
}

func (a *GCPHTTPProvisionerAdapter) SetTokenProvider(fn func(context.Context, string) (string, error)) {
	a.tokenProvider = fn
}

func (a *GCPHTTPProvisionerAdapter) endpointURL(baseURL, key string, args ...any) (string, error) {
	path, err := resolveConfiguredEndpoint(a.endpoints, key, args...)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(baseURL) == "" {
		return "", errors.NewDownstreamUnavailableError("GCP base URL not configured for " + key)
	}
	return baseURL + path, nil
}

func (a *GCPHTTPProvisionerAdapter) SetDisabled(disabled bool) {
	a.disabled.Store(disabled)
}

type gcpHTTPCall struct {
	integrationID string
	op            string
	method        string
	fullURL       string
	rawBody       []byte
	saRole        string
	tokenOverride string
	headers       map[string]string
}

type gcpTypedSpec[Req any, Resp any] struct {
	integrationID string
	op            string
	method        string
	fullURL       string
	reqBody       *Req
	dest          *Resp
	saRole        string
	tokenOverride string
	headers       map[string]string
}

func doGCPTypedJSON[Req any, Resp any](ctx context.Context, a *GCPHTTPProvisionerAdapter, spec gcpTypedSpec[Req, Resp]) error {
	var rawBody []byte
	if spec.reqBody != nil {
		raw, err := json.Marshal(spec.reqBody)
		if err != nil {
			return errors.NewInternalError(err.Error())
		}
		rawBody = raw
	}
	payload, err := a.doJSON(ctx, gcpHTTPCall{
		integrationID: spec.integrationID, op: spec.op, method: spec.method,
		fullURL: spec.fullURL, rawBody: rawBody, saRole: spec.saRole,
		tokenOverride: spec.tokenOverride, headers: spec.headers,
	})
	if err != nil || spec.dest == nil || len(payload) == 0 {
		return err
	}
	if uErr := json.Unmarshal(payload, spec.dest); uErr != nil {
		return errors.NewDownstreamUnavailableError("invalid GCP JSON response: " + uErr.Error())
	}
	return nil
}

func (a *GCPHTTPProvisionerAdapter) resolveCallToken(ctx context.Context, call gcpHTTPCall) (string, error) {
	if call.tokenOverride != "" {
		return call.tokenOverride, nil
	}
	if a.tokenProvider != nil && call.saRole != "" {
		return a.tokenProvider(ctx, call.saRole)
	}
	return a.bearerToken, nil
}

func (a *GCPHTTPProvisionerAdapter) doJSON(ctx context.Context, call gcpHTTPCall) ([]byte, error) {
	start := time.Now()
	idempotent := call.method == http.MethodGet || call.method == http.MethodPut
	var out []byte
	err := instrument.ClientSpan(ctx, "environment_management."+call.op, func(spanCtx context.Context) error {
		if a.disabled.Load() {
			return errors.NewDownstreamUnavailableError(call.integrationID + " disabled by runtime kill switch")
		}
		if strings.HasPrefix(call.fullURL, "/") || call.fullURL == "" {
			return errors.NewDownstreamUnavailableError(call.integrationID + " endpoint not configured: fail-closed")
		}
		tok, tErr := a.resolveCallToken(spanCtx, call)
		if tErr != nil {
			return tErr
		}
		attempt := 0
		return a.executor.Execute(spanCtx, idempotent, func(execCtx context.Context) error {
			attempt++
			return tracedAttempt(execCtx, attempt, call, func(attemptCtx context.Context) error {
				res, execErr := executeBoundedHTTPJSON(attemptCtx, a.client, tok, call)
				out = res
				return execErr
			})
		})
	}, attribute.String("integration.id", call.integrationID))
	recordGCPMetric(call, start, err)
	return out, err
}

func tracedAttempt(ctx context.Context, attempt int, call gcpHTTPCall, fn func(context.Context) error) error {
	return instrument.ClientSpan(ctx, call.method+" "+call.integrationID+" "+call.op, fn, attribute.Int(contracts.AttrAttemptNumber, attempt))
}

func recordGCPMetric(call gcpHTTPCall, start time.Time, err error) {
	if err != nil {
		observability.RecordIntegrationCall(call.integrationID, call.op, "error", "unavailable", time.Since(start))
		return
	}
	observability.RecordIntegrationCall(call.integrationID, call.op, "success", "", time.Since(start))
}

func executeBoundedHTTPJSON(ctx context.Context, client *http.Client, token string, call gcpHTTPCall) ([]byte, error) {
	req, err := buildJSONRequest(ctx, token, call)
	if err != nil {
		return nil, err
	}
	resp, dErr := client.Do(req)
	if dErr != nil {
		return nil, errors.NewDownstreamUnavailableError(dErr.Error())
	}
	defer func() { _ = resp.Body.Close() }()
	if statusErr := mapHTTPStatusError(resp.StatusCode, resp.Status); statusErr != nil {
		return nil, statusErr
	}
	return decodeBoundedResponse(resp.Body)
}

func buildJSONRequest(ctx context.Context, token string, call gcpHTTPCall) (*http.Request, error) {
	var bodyReader io.Reader
	if len(call.rawBody) > 0 {
		bodyReader = bytes.NewReader(call.rawBody)
	}
	req, rErr := http.NewRequestWithContext(ctx, call.method, call.fullURL, bodyReader)
	if rErr != nil {
		return nil, errors.NewInternalError(rErr.Error())
	}
	req.Header.Set("Content-Type", "application/json")
	instrument.InjectHTTPHeaders(ctx, req.Header)
	for k, v := range call.headers {
		req.Header.Set(k, v)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	return req, nil
}

func mapHTTPStatusError(code int, status string) error {
	if code == http.StatusTooManyRequests {
		return errors.NewDownstreamRateLimitedError("GCP API rate limited (429)")
	}
	if code == http.StatusNotFound {
		return errors.NewNotFoundError("GCP resource not found")
	}
	if code == http.StatusForbidden {
		return errors.NewForbiddenError("GCP IAM permission denied")
	}
	if code >= 400 {
		return errors.NewDownstreamUnavailableError("GCP API HTTP error: " + status)
	}
	return nil
}

func decodeBoundedResponse(body io.Reader) ([]byte, error) {
	limited := io.LimitReader(body, maxGCPResponseBytes+1)
	payload, readErr := io.ReadAll(limited)
	if readErr != nil {
		return nil, errors.NewDownstreamUnavailableError(readErr.Error())
	}
	if len(payload) > maxGCPResponseBytes {
		return nil, errors.NewDownstreamUnavailableError("GCP API response exceeded 4 MiB cap (I-147)")
	}
	return payload, nil
}

type createProjectReq struct {
	ProjectID   string `json:"projectId"`
	DisplayName string `json:"displayName"`
	Parent      string `json:"parent"`
}

type gcpLROOp struct {
	Name  string `json:"name"`
	Done  bool   `json:"done"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

func (a *GCPHTTPProvisionerAdapter) CreateProject(ctx context.Context, projectID string, parentResource string) error {
	createURL, uErr := a.endpointURL(a.resourceManagerBaseURL, constants.ExtEndpointKeyGCPProjectsCreate)
	if uErr != nil {
		return uErr
	}
	body := createProjectReq{ProjectID: projectID, DisplayName: projectID, Parent: parentResource}
	var op gcpLROOp
	if err := doGCPTypedJSON(ctx, a, gcpTypedSpec[createProjectReq, gcpLROOp]{
		integrationID: resourceManagerIntegrationID, op: "create_project", method: http.MethodPost,
		fullURL: createURL, reqBody: &body, dest: &op, saRole: constants.RoleSAProjectFactory,
	}); err != nil {
		return err
	}
	if op.Name != "" && !op.Done {
		return a.WaitOperation(ctx, op.Name)
	}
	return nil
}

func (a *GCPHTTPProvisionerAdapter) WaitOperation(ctx context.Context, operationName string) error {
	clean := strings.TrimPrefix(strings.TrimPrefix(operationName, "/"), "v3/")
	pollURL, uErr := a.endpointURL(a.resourceManagerBaseURL, constants.ExtEndpointKeyGCPOperationPoll, clean)
	if uErr != nil {
		return uErr
	}
	for attempt := 0; attempt < 5; attempt++ {
		var op gcpLROOp
		if err := doGCPTypedJSON(ctx, a, gcpTypedSpec[struct{}, gcpLROOp]{
			integrationID: resourceManagerIntegrationID, op: "poll_lro", method: http.MethodGet,
			fullURL: pollURL, dest: &op, saRole: constants.RoleSAProjectFactory,
		}); err != nil {
			return err
		}
		if op.Error != nil && op.Error.Message != "" {
			return errors.NewDownstreamUnavailableError("GCP LRO failed: " + op.Error.Message)
		}
		if op.Done {
			return nil
		}
	}
	return errors.NewDownstreamUnavailableError("GCP LRO deadline exceeded: " + operationName)
}

type iamGetPolicyReq struct {
	Options struct {
		RequestedPolicyVersion int `json:"requestedPolicyVersion"`
	} `json:"options"`
}

type iamSetPolicyReq struct {
	Policy iamPolicyPayload `json:"policy"`
}

func (a *GCPHTTPProvisionerAdapter) SetIAMBindingETag(ctx context.Context, projectID, member, role string) error {
	for attempt := 0; attempt < 3; attempt++ {
		err := a.trySetIAMBindingOnce(ctx, projectID, member, role)
		if err == nil {
			return nil
		}
		if !strings.Contains(err.Error(), "409") {
			return err
		}
	}
	return errors.NewConflictError("setIamPolicy etag conflict persisted across retries")
}

type testIAMPermissionsPayload struct {
	Permissions []string `json:"permissions"`
}

type billingLinkReq struct {
	BillingAccountName string `json:"billingAccountName"`
	BillingEnabled     bool   `json:"billingEnabled"`
}

type batchEnableAPIsReq struct {
	ServiceIDs []string `json:"serviceIds"`
}

func (a *GCPHTTPProvisionerAdapter) trySetIAMBindingOnce(ctx context.Context, projectID, member, role string) error {
	getURL, uErr := a.endpointURL(a.resourceManagerBaseURL, constants.ExtEndpointKeyGCPProjectGetIAMPolicy, projectID)
	if uErr != nil {
		return uErr
	}
	setURL, uErr := a.endpointURL(a.resourceManagerBaseURL, constants.ExtEndpointKeyGCPProjectSetIAMPolicy, projectID)
	if uErr != nil {
		return uErr
	}
	var iamReq iamGetPolicyReq
	iamReq.Options.RequestedPolicyVersion = 3
	var policy iamPolicyPayload
	if err := doGCPTypedJSON(ctx, a, gcpTypedSpec[iamGetPolicyReq, iamPolicyPayload]{
		integrationID: resourceManagerIntegrationID, op: "get_iam_policy", method: http.MethodPost,
		fullURL: getURL, reqBody: &iamReq, dest: &policy, saRole: constants.RoleSAIAMBinder,
	}); err != nil {
		return err
	}
	policy.Version = 3
	policy.Bindings = append(policy.Bindings, struct {
		Role    string   `json:"role"`
		Members []string `json:"members"`
	}{Role: role, Members: []string{member}})
	setReq := iamSetPolicyReq{Policy: policy}
	return doGCPTypedJSON(ctx, a, gcpTypedSpec[iamSetPolicyReq, struct{}]{
		integrationID: resourceManagerIntegrationID, op: "set_iam_policy", method: http.MethodPost,
		fullURL: setURL, reqBody: &setReq, saRole: constants.RoleSAIAMBinder,
	})
}

func (a *GCPHTTPProvisionerAdapter) VerifyExistingProject(ctx context.Context, projectID string) error {
	getURL, uErr := a.endpointURL(a.resourceManagerBaseURL, constants.ExtEndpointKeyGCPProjectGet, projectID)
	if uErr != nil {
		return uErr
	}
	if err := doGCPTypedJSON(ctx, a, gcpTypedSpec[struct{}, struct{}]{
		integrationID: resourceManagerIntegrationID, op: "get_project", method: http.MethodGet,
		fullURL: getURL, saRole: constants.RoleSAVerifier,
	}); err != nil {
		return err
	}
	testURL, uErr := a.endpointURL(a.resourceManagerBaseURL, constants.ExtEndpointKeyGCPProjectTestIAM, projectID)
	if uErr != nil {
		return uErr
	}
	permReq := testIAMPermissionsPayload{Permissions: []string{"resourcemanager.projects.get", "serviceusage.services.enable"}}
	var permResp testIAMPermissionsPayload
	if err := doGCPTypedJSON(ctx, a, gcpTypedSpec[testIAMPermissionsPayload, testIAMPermissionsPayload]{
		integrationID: resourceManagerIntegrationID, op: "test_iam_permissions", method: http.MethodPost,
		fullURL: testURL, reqBody: &permReq, dest: &permResp, saRole: constants.RoleSAVerifier,
	}); err != nil {
		return err
	}
	if len(permResp.Permissions) < 2 {
		return errors.NewForbiddenError("existing GCP project missing required orchestrator IAM permissions (resourcemanager.projects.get, serviceusage.services.enable)")
	}
	return nil
}

func (a *GCPHTTPProvisionerAdapter) LinkBillingAccount(ctx context.Context, projectID string, billingAccountID string) error {
	billURL, uErr := a.endpointURL(a.cloudBillingBaseURL, constants.ExtEndpointKeyGCPProjectBilling, projectID)
	if uErr != nil {
		return uErr
	}
	body := billingLinkReq{
		BillingAccountName: "billingAccounts/" + strings.TrimPrefix(billingAccountID, "billingAccounts/"),
		BillingEnabled:     true,
	}
	return doGCPTypedJSON(ctx, a, gcpTypedSpec[billingLinkReq, struct{}]{
		integrationID: cloudBillingIntegrationID, op: "link_billing", method: http.MethodPut,
		fullURL: billURL, reqBody: &body, saRole: constants.RoleSABillingLinker,
	})
}

func (a *GCPHTTPProvisionerAdapter) BatchEnableAPIs(ctx context.Context, projectID string, apis []string) error {
	suURL, uErr := a.endpointURL(a.serviceUsageBaseURL, constants.ExtEndpointKeyGCPServiceUsageBatch, projectID)
	if uErr != nil {
		return uErr
	}
	body := batchEnableAPIsReq{ServiceIDs: apis}
	return doGCPTypedJSON(ctx, a, gcpTypedSpec[batchEnableAPIsReq, struct{}]{
		integrationID: serviceUsageIntegrationID, op: "batch_enable_apis", method: http.MethodPost,
		fullURL: suURL, reqBody: &body, saRole: constants.RoleSAAPIEnabler,
	})
}

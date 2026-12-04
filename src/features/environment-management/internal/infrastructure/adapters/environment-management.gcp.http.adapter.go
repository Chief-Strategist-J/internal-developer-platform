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

	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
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
		executor:               resilience.NewResilienceExecutor(resilience.DefaultResilienceConfig()),
		client: &http.Client{
			Timeout: timeout,
			CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
				return errors.NewDownstreamUnavailableError("GCP HTTP redirect blocked per I-146")
			},
		},
	}
}

func (a *GCPHTTPProvisionerAdapter) SetDisabled(disabled bool) {
	a.disabled.Store(disabled)
}

type gcpHTTPCall struct {
	integrationID string
	op            string
	method        string
	fullURL       string
	reqBody       any
	dest          any
}

func (a *GCPHTTPProvisionerAdapter) doJSON(ctx context.Context, call gcpHTTPCall) error {
	start := time.Now()
	idempotent := call.method == http.MethodGet || call.method == http.MethodPut
	err := observability.WithClientSpan(ctx, "environment_management."+call.op, func(spanCtx context.Context) error {
		if a.disabled.Load() {
			return errors.NewDownstreamUnavailableError(call.integrationID + " disabled by runtime kill switch")
		}
		if strings.HasPrefix(call.fullURL, "/") || call.fullURL == "" {
			return errors.NewDownstreamUnavailableError(call.integrationID + " endpoint not configured: fail-closed")
		}
		return a.executor.Execute(spanCtx, idempotent, func(execCtx context.Context) error {
			return executeBoundedHTTPJSON(execCtx, a.client, a.bearerToken, call)
		})
	}, attribute.String("integration.id", call.integrationID))
	if err != nil {
		observability.RecordIntegrationCall(call.integrationID, call.op, "error", "unavailable", time.Since(start))
		return err
	}
	observability.RecordIntegrationCall(call.integrationID, call.op, "success", "", time.Since(start))
	return nil
}

func executeBoundedHTTPJSON(ctx context.Context, client *http.Client, token string, call gcpHTTPCall) error {
	req, err := buildJSONRequest(ctx, token, call)
	if err != nil {
		return err
	}
	resp, dErr := client.Do(req)
	if dErr != nil {
		return errors.NewDownstreamUnavailableError(dErr.Error())
	}
	defer func() { _ = resp.Body.Close() }()
	if statusErr := mapHTTPStatusError(resp.StatusCode, resp.Status); statusErr != nil {
		return statusErr
	}
	return decodeBoundedResponse(resp.Body, call.dest)
}

func buildJSONRequest(ctx context.Context, token string, call gcpHTTPCall) (*http.Request, error) {
	var bodyReader io.Reader
	if call.reqBody != nil {
		raw, mErr := json.Marshal(call.reqBody)
		if mErr != nil {
			return nil, errors.NewInternalError(mErr.Error())
		}
		bodyReader = bytes.NewReader(raw)
	}
	req, rErr := http.NewRequestWithContext(ctx, call.method, call.fullURL, bodyReader)
	if rErr != nil {
		return nil, errors.NewInternalError(rErr.Error())
	}
	req.Header.Set("Content-Type", "application/json")
	instrument.InjectHTTPHeaders(ctx, req.Header)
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

func decodeBoundedResponse(body io.Reader, dest any) error {
	limited := io.LimitReader(body, maxGCPResponseBytes+1)
	payload, readErr := io.ReadAll(limited)
	if readErr != nil {
		return errors.NewDownstreamUnavailableError(readErr.Error())
	}
	if len(payload) > maxGCPResponseBytes {
		return errors.NewDownstreamUnavailableError("GCP API response exceeded 4 MiB cap (I-147)")
	}
	if dest != nil && len(payload) > 0 {
		if err := json.Unmarshal(payload, dest); err != nil {
			return errors.NewDownstreamUnavailableError("invalid GCP JSON response: " + err.Error())
		}
	}
	return nil
}

func (a *GCPHTTPProvisionerAdapter) CreateProject(ctx context.Context, projectID string, parentResource string) error {
	body := map[string]string{"projectId": projectID, "displayName": projectID, "parent": parentResource}
	var op struct {
		Name string `json:"name"`
		Done bool   `json:"done"`
	}
	if err := a.doJSON(ctx, gcpHTTPCall{
		integrationID: resourceManagerIntegrationID, op: "create_project", method: http.MethodPost,
		fullURL: a.resourceManagerBaseURL + "/v3/projects", reqBody: body, dest: &op,
	}); err != nil {
		return err
	}
	if op.Name != "" && !op.Done {
		return a.WaitOperation(ctx, op.Name)
	}
	return nil
}

func (a *GCPHTTPProvisionerAdapter) WaitOperation(ctx context.Context, operationName string) error {
	clean := strings.TrimPrefix(strings.TrimPrefix(operationName, "/v3/"), "/")
	for attempt := 0; attempt < 5; attempt++ {
		var op struct {
			Done  bool `json:"done"`
			Error *struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := a.doJSON(ctx, gcpHTTPCall{
			integrationID: resourceManagerIntegrationID, op: "poll_lro", method: http.MethodGet,
			fullURL: a.resourceManagerBaseURL + "/v3/" + clean, dest: &op,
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

func (a *GCPHTTPProvisionerAdapter) SetIAMBindingETag(ctx context.Context, projectID, member, role string) error {
	for attempt := 0; attempt < 3; attempt++ {
		var policy iamPolicyPayload
		if err := a.doJSON(ctx, gcpHTTPCall{
			integrationID: resourceManagerIntegrationID, op: "get_iam_policy", method: http.MethodPost,
			fullURL: a.resourceManagerBaseURL + "/v3/projects/" + projectID + ":getIamPolicy",
			reqBody: map[string]any{"options": map[string]int{"requestedPolicyVersion": 3}}, dest: &policy,
		}); err != nil {
			return err
		}
		policy.Version = 3
		policy.Bindings = append(policy.Bindings, struct {
			Role    string   `json:"role"`
			Members []string `json:"members"`
		}{Role: role, Members: []string{member}})
		err := a.doJSON(ctx, gcpHTTPCall{
			integrationID: resourceManagerIntegrationID, op: "set_iam_policy", method: http.MethodPost,
			fullURL: a.resourceManagerBaseURL + "/v3/projects/" + projectID + ":setIamPolicy",
			reqBody: map[string]any{"policy": policy},
		})
		if err == nil {
			return nil
		}
		if !strings.Contains(err.Error(), "409") {
			return err
		}
	}
	return errors.NewConflictError("setIamPolicy etag conflict persisted across retries")
}

func (a *GCPHTTPProvisionerAdapter) VerifyExistingProject(ctx context.Context, projectID string) error {
	if err := a.doJSON(ctx, gcpHTTPCall{
		integrationID: resourceManagerIntegrationID, op: "get_project", method: http.MethodGet,
		fullURL: a.resourceManagerBaseURL + "/v3/projects/" + projectID,
	}); err != nil {
		return err
	}
	permReq := map[string]any{"permissions": []string{"resourcemanager.projects.get", "serviceusage.services.enable"}}
	var permResp struct {
		Permissions []string `json:"permissions"`
	}
	if err := a.doJSON(ctx, gcpHTTPCall{
		integrationID: resourceManagerIntegrationID, op: "test_iam_permissions", method: http.MethodPost,
		fullURL: a.resourceManagerBaseURL + "/v3/projects/" + projectID + ":testIamPermissions", reqBody: permReq, dest: &permResp,
	}); err != nil {
		return err
	}
	if len(permResp.Permissions) < 2 {
		return errors.NewForbiddenError("existing GCP project missing required orchestrator IAM permissions (resourcemanager.projects.get, serviceusage.services.enable)")
	}
	return nil
}

func (a *GCPHTTPProvisionerAdapter) LinkBillingAccount(ctx context.Context, projectID string, billingAccountID string) error {
	body := map[string]any{
		"billingAccountName": "billingAccounts/" + strings.TrimPrefix(billingAccountID, "billingAccounts/"),
		"billingEnabled":     true,
	}
	return a.doJSON(ctx, gcpHTTPCall{
		integrationID: cloudBillingIntegrationID, op: "link_billing", method: http.MethodPut,
		fullURL: a.cloudBillingBaseURL + "/v1/projects/" + projectID + "/billingInfo", reqBody: body,
	})
}

func (a *GCPHTTPProvisionerAdapter) BatchEnableAPIs(ctx context.Context, projectID string, apis []string) error {
	return a.doJSON(ctx, gcpHTTPCall{
		integrationID: serviceUsageIntegrationID, op: "batch_enable_apis", method: http.MethodPost,
		fullURL: a.serviceUsageBaseURL + "/v1/projects/" + projectID + "/services:batchEnable", reqBody: map[string]any{"serviceIds": apis},
	})
}

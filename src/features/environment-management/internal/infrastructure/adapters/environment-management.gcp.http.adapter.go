/*
ALGORITHM & ARCHITECTURE BLUEPRINT: GCP PROJECT ONBOARDING HTTP ADAPTER (V.3 role 09, I-04..I-15, I-145..I-147)

 1. Role:
    - Production HTTP/REST client for GCP Resource Manager v3, Service Usage v1, and Cloud Billing v1
      to create or attach tenant projects and enable APIs without manual configuration.
 2. Invariants:
    - Fail-closed when unconfigured, erroring, or kill-switched (I-06, I-15).
    - Blocks HTTP redirects (I-146) and caps response body to 4 MiB (I-147).
    - Emits OTel client spans and integration_* Prometheus telemetry (I-120).
    - Zero inline comments below this header.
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

func (a *GCPHTTPProvisionerAdapter) doJSON(ctx context.Context, integrationID, op, method, fullURL string, reqBody any, dest any) error {
	start := time.Now()
	err := observability.WithClientSpan(ctx, "environment_management."+op, func(spanCtx context.Context) error {
		if a.disabled.Load() {
			return errors.NewDownstreamUnavailableError(integrationID + " disabled by runtime kill switch")
		}
		if strings.HasPrefix(fullURL, "/") || fullURL == "" {
			return errors.NewDownstreamUnavailableError(integrationID + " endpoint not configured: fail-closed")
		}
		if err := resilience.ValidateDeadlineBudget(spanCtx, 50*time.Millisecond, 100*time.Millisecond); err != nil {
			return err
		}
		var bodyReader io.Reader
		if reqBody != nil {
			raw, mErr := json.Marshal(reqBody)
			if mErr != nil {
				return errors.NewInternalError(mErr.Error())
			}
			bodyReader = bytes.NewReader(raw)
		}
		req, rErr := http.NewRequestWithContext(spanCtx, method, fullURL, bodyReader)
		if rErr != nil {
			return errors.NewInternalError(rErr.Error())
		}
		req.Header.Set("Content-Type", "application/json")
		if a.bearerToken != "" {
			req.Header.Set("Authorization", "Bearer "+a.bearerToken)
		}
		resp, dErr := a.client.Do(req)
		if dErr != nil {
			return errors.NewDownstreamUnavailableError(dErr.Error())
		}
		defer func() { _ = resp.Body.Close() }()
		if resp.StatusCode == http.StatusTooManyRequests {
			return errors.NewDownstreamRateLimitedError("GCP API rate limited (429)")
		}
		if resp.StatusCode == http.StatusNotFound {
			return errors.NewNotFoundError("GCP resource not found")
		}
		if resp.StatusCode == http.StatusForbidden {
			return errors.NewForbiddenError("GCP IAM permission denied")
		}
		if resp.StatusCode >= 400 {
			return errors.NewDownstreamUnavailableError("GCP API HTTP error: " + resp.Status)
		}
		limited := io.LimitReader(resp.Body, maxGCPResponseBytes+1)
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
	}, attribute.String("integration.id", integrationID))
	if err != nil {
		observability.RecordIntegrationCall(integrationID, op, "error", "unavailable", time.Since(start))
		return err
	}
	observability.RecordIntegrationCall(integrationID, op, "success", "", time.Since(start))
	return nil
}

func (a *GCPHTTPProvisionerAdapter) CreateProject(ctx context.Context, projectID string, parentResource string) error {
	body := map[string]string{
		"projectId":   projectID,
		"displayName": projectID,
		"parent":      parentResource,
	}
	return a.doJSON(ctx, resourceManagerIntegrationID, "create_project", http.MethodPost, a.resourceManagerBaseURL+"/v3/projects", body, nil)
}

func (a *GCPHTTPProvisionerAdapter) VerifyExistingProject(ctx context.Context, projectID string) error {
	if err := a.doJSON(ctx, resourceManagerIntegrationID, "get_project", http.MethodGet, a.resourceManagerBaseURL+"/v3/projects/"+projectID, nil, nil); err != nil {
		return err
	}
	permReq := map[string]any{
		"permissions": []string{
			"resourcemanager.projects.get",
			"serviceusage.services.enable",
		},
	}
	var permResp struct {
		Permissions []string `json:"permissions"`
	}
	if err := a.doJSON(ctx, resourceManagerIntegrationID, "test_iam_permissions", http.MethodPost, a.resourceManagerBaseURL+"/v3/projects/"+projectID+":testIamPermissions", permReq, &permResp); err != nil {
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
	return a.doJSON(ctx, cloudBillingIntegrationID, "link_billing", http.MethodPut, a.cloudBillingBaseURL+"/v1/projects/"+projectID+"/billingInfo", body, nil)
}

func (a *GCPHTTPProvisionerAdapter) BatchEnableAPIs(ctx context.Context, projectID string, apis []string) error {
	body := map[string]any{
		"serviceIds": apis,
	}
	return a.doJSON(ctx, serviceUsageIntegrationID, "batch_enable_apis", http.MethodPost, a.serviceUsageBaseURL+"/v1/projects/"+projectID+"/services:batchEnable", body, nil)
}

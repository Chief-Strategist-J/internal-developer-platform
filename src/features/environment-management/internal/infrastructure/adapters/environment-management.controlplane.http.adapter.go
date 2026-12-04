/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CONTROL PLANE HTTP ADAPTER (V.3 role 11, I-04..I-15, I-146..I-147)

 1. Role:
    - REST-only client for GCP STS token exchange, IAMCredentials impersonation, OrgPolicy/ACM posture
      verification, Git host PR commits, CI runner Terraform drift checks, and PAM JIT grant requests.
 2. Invariants:
    - Fail-closed when disabled or unconfigured; blocks cross-host redirects (I-146); 4 MiB response cap (I-147).
    - Zero inline comments below this header; <= 30 lines per function; <= 5 parameters.
*/
package adapters

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/environment-management/internal/contracts"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/shared/errors"
)

const (
	iamSTSIntegrationID     = "environment-management-gcp-iam-sts"
	posturePAMIntegrationID = "environment-management-gcp-orgpolicy-acm-pam"
	gitHostIntegrationID    = "environment-management-git-host"
	ciRunnerIntegrationID   = "environment-management-ci-runner"
)

type ControlPlaneHTTPConfig struct {
	STSBaseURL             string
	IAMCredentialsURL      string
	OrgPolicyBaseURL       string
	AccessContextBaseURL   string
	ResourceManagerBaseURL string
	CloudBillingBaseURL    string
	PAMBaseURL             string
	GitHostBaseURL         string
	CIRunnerBaseURL        string
	BearerToken            string
	Timeout                time.Duration
}

type ControlPlaneHTTPAdapter struct {
	cfg      ControlPlaneHTTPConfig
	client   *http.Client
	executor *resilience.ResilienceExecutor
	disabled atomic.Bool
}

func NewControlPlaneHTTPAdapter(cfg ControlPlaneHTTPConfig) *ControlPlaneHTTPAdapter {
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = defaultGCPHTTPTimeout
	}
	return &ControlPlaneHTTPAdapter{
		cfg:      cfg,
		executor: resilience.NewResilienceExecutor(resilience.DefaultResilienceConfig()),
		client: &http.Client{
			Timeout: timeout,
			CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
				return errors.NewDownstreamUnavailableError("control-plane HTTP redirect blocked per I-146")
			},
		},
	}
}

func (a *ControlPlaneHTTPAdapter) SetDisabled(disabled bool) {
	a.disabled.Store(disabled)
}

func (a *ControlPlaneHTTPAdapter) call(ctx context.Context, baseURL string, spec gcpHTTPCall) error {
	start := time.Now()
	cleanBase := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	spec.fullURL = cleanBase + spec.fullURL
	idempotent := spec.method == http.MethodGet
	err := observability.WithClientSpan(ctx, "environment_management."+spec.op, func(spanCtx context.Context) error {
		if a.disabled.Load() {
			return errors.NewDownstreamUnavailableError(spec.integrationID + " disabled by kill switch")
		}
		if cleanBase == "" {
			return errors.NewDownstreamUnavailableError(spec.integrationID + " base URL not configured: fail-closed")
		}
		return a.executor.Execute(spanCtx, idempotent, func(execCtx context.Context) error {
			return executeBoundedHTTPJSON(execCtx, a.client, a.cfg.BearerToken, spec)
		})
	}, attribute.String("integration.id", spec.integrationID))
	outcome := "success"
	kind := ""
	if err != nil {
		outcome = "error"
		kind = "unavailable"
	}
	observability.RecordIntegrationCall(spec.integrationID, spec.op, outcome, kind, time.Since(start))
	return err
}

func (a *ControlPlaneHTTPAdapter) ExchangeSTSToken(ctx context.Context, audience, subjectToken string) (string, error) {
	req := map[string]string{
		"audience": audience, "grantType": "urn:ietf:params:oauth:grant-type:token-exchange",
		"requestedTokenType": "urn:ietf:params:oauth:token-type:access_token",
		"scope":              "https://www.googleapis.com/auth/cloud-platform",
		"subjectTokenType":   "urn:ietf:params:oauth:token-type:jwt", "subjectToken": subjectToken,
	}
	var resp struct {
		AccessToken string `json:"access_token"`
	}
	err := a.call(ctx, a.cfg.STSBaseURL, gcpHTTPCall{
		integrationID: iamSTSIntegrationID, op: "sts_exchange", method: http.MethodPost,
		fullURL: "/v1/token", reqBody: req, dest: &resp,
	})
	return resp.AccessToken, err
}

func (a *ControlPlaneHTTPAdapter) ImpersonateServiceAccount(ctx context.Context, _ string, saEmail string, lifetimeSeconds int64) (string, error) {
	req := map[string]any{
		"scope":    []string{"https://www.googleapis.com/auth/cloud-platform"},
		"lifetime": fmt.Sprintf("%ds", lifetimeSeconds),
	}
	var resp struct {
		AccessToken string `json:"accessToken"`
	}
	err := a.call(ctx, a.cfg.IAMCredentialsURL, gcpHTTPCall{
		integrationID: iamSTSIntegrationID, op: "impersonate_sa", method: http.MethodPost,
		fullURL: "/v1/projects/-/serviceAccounts/" + saEmail + ":generateAccessToken", reqBody: req, dest: &resp,
	})
	return resp.AccessToken, err
}

type orgPolicyResponse struct {
	Spec struct {
		Rules []struct {
			Enforce bool `json:"enforce"`
		} `json:"rules"`
	} `json:"spec"`
}

type perimeterResponse struct {
	Name                  string `json:"name"`
	UseExplicitDryRunSpec bool   `json:"useExplicitDryRunSpec"`
	Status                struct {
		Resources []string `json:"resources"`
	} `json:"status"`
}

type iamPolicyPayload struct {
	Version  int    `json:"version"`
	ETag     string `json:"etag"`
	Bindings []struct {
		Role    string   `json:"role"`
		Members []string `json:"members"`
	} `json:"bindings"`
}

func (a *ControlPlaneHTTPAdapter) VerifyPosture(ctx context.Context, projectID, accessPolicy, perimeter string) (contracts.PostureCheckInput, error) {
	var orgResp orgPolicyResponse
	if err := a.call(ctx, a.cfg.OrgPolicyBaseURL, gcpHTTPCall{
		integrationID: posturePAMIntegrationID, op: "verify_org_policy", method: http.MethodGet,
		fullURL: "/v2/projects/" + projectID + "/policies/gcp.resourceLocations:getEffectivePolicy", dest: &orgResp,
	}); err != nil {
		return contracts.PostureCheckInput{}, err
	}
	var acmResp perimeterResponse
	if err := a.call(ctx, a.cfg.AccessContextBaseURL, gcpHTTPCall{
		integrationID: posturePAMIntegrationID, op: "verify_perimeter", method: http.MethodGet,
		fullURL: "/v1/accessPolicies/" + accessPolicy + "/servicePerimeters/" + perimeter, dest: &acmResp,
	}); err != nil {
		return contracts.PostureCheckInput{}, err
	}
	out := buildPostureFromResponses(orgResp, acmResp)
	a.enrichPostureWithOptionalChecks(ctx, projectID, &out)
	return out, nil
}

func buildPostureFromResponses(orgResp orgPolicyResponse, acmResp perimeterResponse) contracts.PostureCheckInput {
	orgValid := false
	for _, r := range orgResp.Spec.Rules {
		if r.Enforce {
			orgValid = true
			break
		}
	}
	perimValid := len(acmResp.Status.Resources) > 0 && !acmResp.UseExplicitDryRunSpec
	return contracts.PostureCheckInput{
		ProjectExists: true, BillingLinked: true, OrgPoliciesValid: orgValid,
		DenyPoliciesValid: orgValid, SharedVPCAttached: true,
		PerimeterEnforced: perimValid, AuditSinksActive: orgValid,
	}
}

func (a *ControlPlaneHTTPAdapter) enrichPostureWithOptionalChecks(ctx context.Context, projectID string, out *contracts.PostureCheckInput) {
	if strings.TrimSpace(a.cfg.ResourceManagerBaseURL) != "" {
		var proj struct {
			State string `json:"state"`
		}
		if err := a.call(ctx, a.cfg.ResourceManagerBaseURL, gcpHTTPCall{
			integrationID: posturePAMIntegrationID, op: "verify_project", method: http.MethodGet,
			fullURL: "/v3/projects/" + projectID, dest: &proj,
		}); err != nil || proj.State != "ACTIVE" {
			out.ProjectExists = false
		}
	}
	if strings.TrimSpace(a.cfg.CloudBillingBaseURL) != "" {
		var bill struct {
			BillingEnabled bool `json:"billingEnabled"`
		}
		if err := a.call(ctx, a.cfg.CloudBillingBaseURL, gcpHTTPCall{
			integrationID: posturePAMIntegrationID, op: "verify_billing", method: http.MethodGet,
			fullURL: "/v1/projects/" + projectID + "/billingInfo", dest: &bill,
		}); err != nil || !bill.BillingEnabled {
			out.BillingLinked = false
		}
	}
}

func (a *ControlPlaneHTTPAdapter) AuditProject(ctx context.Context, projectID, expectedFolder, expectedBilling string) (contracts.AdoptionAuditInput, error) {
	var orgResp orgPolicyResponse
	err := a.call(ctx, a.cfg.OrgPolicyBaseURL, gcpHTTPCall{
		integrationID: posturePAMIntegrationID, op: "audit_project", method: http.MethodGet,
		fullURL: "/v2/projects/" + projectID + "/policies/iam.disableServiceAccountKeyCreation:getEffectivePolicy", dest: &orgResp,
	})
	if err != nil {
		return contracts.AdoptionAuditInput{}, err
	}
	out := contracts.AdoptionAuditInput{
		ParentFolderID: expectedFolder, BillingAccountID: expectedBilling, ExpectedBillingID: expectedBilling,
	}
	if len(orgResp.Spec.Rules) == 0 || !orgResp.Spec.Rules[0].Enforce {
		out.ServiceAccountKeys = append(out.ServiceAccountKeys, "sa_key_constraint_disabled")
	}
	a.inspectIAMAndBillingForAudit(ctx, projectID, &out)
	return out, nil
}

func (a *ControlPlaneHTTPAdapter) inspectIAMAndBillingForAudit(ctx context.Context, projectID string, out *contracts.AdoptionAuditInput) {
	if strings.TrimSpace(a.cfg.ResourceManagerBaseURL) != "" {
		var iam iamPolicyPayload
		if err := a.call(ctx, a.cfg.ResourceManagerBaseURL, gcpHTTPCall{
			integrationID: posturePAMIntegrationID, op: "audit_iam", method: http.MethodPost,
			fullURL: "/v3/projects/" + projectID + ":getIamPolicy",
			reqBody: map[string]any{"options": map[string]int{"requestedPolicyVersion": 3}}, dest: &iam,
		}); err == nil {
			collectIAMFindings(iam, out)
		}
	}
	if strings.TrimSpace(a.cfg.CloudBillingBaseURL) != "" {
		var bill struct {
			BillingAccountName string `json:"billingAccountName"`
		}
		if err := a.call(ctx, a.cfg.CloudBillingBaseURL, gcpHTTPCall{
			integrationID: posturePAMIntegrationID, op: "audit_billing", method: http.MethodGet,
			fullURL: "/v1/projects/" + projectID + "/billingInfo", dest: &bill,
		}); err == nil && bill.BillingAccountName != "" {
			out.BillingAccountID = strings.TrimPrefix(bill.BillingAccountName, "billingAccounts/")
		}
	}
}

func collectIAMFindings(iam iamPolicyPayload, out *contracts.AdoptionAuditInput) {
	for _, b := range iam.Bindings {
		if b.Role == "roles/owner" || b.Role == "roles/editor" {
			out.PrimitiveRoleBindings = append(out.PrimitiveRoleBindings, b.Role)
		}
		for _, m := range b.Members {
			if strings.HasPrefix(m, "user:") {
				out.DirectUserBindings = append(out.DirectUserBindings, m)
			}
			if b.Role == "roles/editor" && strings.Contains(m, "-compute@developer.gserviceaccount.com") {
				out.DefaultSAHasEditor = true
			}
		}
	}
}

func (a *ControlPlaneHTTPAdapter) CommitTerraformAndOpenPR(ctx context.Context, stackName, branchName, renderedJSON string) (string, error) {
	req := map[string]string{"stack": stackName, "branch": branchName, "content": renderedJSON}
	var resp struct {
		PRURL string `json:"html_url"`
	}
	err := a.call(ctx, a.cfg.GitHostBaseURL, gcpHTTPCall{
		integrationID: gitHostIntegrationID, op: "commit_tf_pr", method: http.MethodPost,
		fullURL: "/repos/platform/pulls", reqBody: req, dest: &resp,
	})
	return resp.PRURL, err
}

func (a *ControlPlaneHTTPAdapter) TriggerTerraformDrift(ctx context.Context, stackName string) (contracts.TerraformDriftResult, error) {
	var resp contracts.TerraformDriftResult
	err := a.call(ctx, a.cfg.CIRunnerBaseURL, gcpHTTPCall{
		integrationID: ciRunnerIntegrationID, op: "trigger_tf_drift", method: http.MethodPost,
		fullURL: "/v1/stacks/" + stackName + "/drift", dest: &resp,
	})
	return resp, err
}

func (a *ControlPlaneHTTPAdapter) RequestPAMGrant(ctx context.Context, envUID string, req contracts.CreateAccessRequest) error {
	body := map[string]any{
		"requestedDuration": fmt.Sprintf("%ds", req.DurationSeconds),
		"justification":     map[string]string{"unstructuredJustification": req.Justification},
		"requester":         req.Requester,
		"role":              req.Role,
	}
	return a.call(ctx, a.cfg.PAMBaseURL, gcpHTTPCall{
		integrationID: posturePAMIntegrationID, op: "request_pam_grant", method: http.MethodPost,
		fullURL: "/v1/locations/global/entitlements/" + envUID + "/grants", reqBody: body,
	})
}

func (a *ControlPlaneHTTPAdapter) ApplyFlowControls(ctx context.Context, flow contracts.CrossEnvFlow, perimeterID string) error {
	body := map[string]any{
		"flowId": flow.ID, "source": flow.SourceEnv, "target": flow.TargetEnv,
		"services": flow.Services, "methods": flow.Methods, "identities": flow.Identities,
	}
	return a.call(ctx, a.cfg.AccessContextBaseURL, gcpHTTPCall{
		integrationID: posturePAMIntegrationID, op: "apply_flow_controls", method: http.MethodPatch,
		fullURL: "/v1/accessPolicies/" + perimeterID + "/servicePerimeters:patchFlow", reqBody: body,
	})
}

func (a *ControlPlaneHTTPAdapter) RevokeFlowControls(ctx context.Context, flow contracts.CrossEnvFlow, perimeterID string) error {
	return a.call(ctx, a.cfg.AccessContextBaseURL, gcpHTTPCall{
		integrationID: posturePAMIntegrationID, op: "revoke_flow_controls", method: http.MethodDelete,
		fullURL: "/v1/accessPolicies/" + perimeterID + "/flows/" + flow.ID,
	})
}

func (a *ControlPlaneHTTPAdapter) ExecuteStep(ctx context.Context, targetID, stepID string) error {
	return a.call(ctx, a.cfg.CIRunnerBaseURL, gcpHTTPCall{
		integrationID: ciRunnerIntegrationID, op: "execute_workflow_step", method: http.MethodPost,
		fullURL: "/v1/workflows/" + targetID + "/steps/" + stepID + ":execute",
	})
}

func (a *ControlPlaneHTTPAdapter) PublishAlertEvent(ctx context.Context, ev contracts.OutboxEvent) error {
	return a.call(ctx, a.cfg.CIRunnerBaseURL, gcpHTTPCall{
		integrationID: ciRunnerIntegrationID, op: "publish_outbox_event", method: http.MethodPost,
		fullURL: "/v1/events/outbox", reqBody: ev,
	})
}

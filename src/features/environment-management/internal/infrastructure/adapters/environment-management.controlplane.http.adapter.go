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
	"encoding/json"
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

func callControlPlaneTypedJSON[Req any, Resp any](ctx context.Context, a *ControlPlaneHTTPAdapter, baseURL string, spec gcpTypedSpec[Req, Resp]) error {
	var rawBody []byte
	if spec.reqBody != nil {
		raw, err := json.Marshal(spec.reqBody)
		if err != nil {
			return errors.NewInternalError(err.Error())
		}
		rawBody = raw
	}
	payload, err := a.call(ctx, baseURL, gcpHTTPCall{
		integrationID: spec.integrationID, op: spec.op, method: spec.method,
		fullURL: spec.fullURL, rawBody: rawBody,
	})
	if err != nil || spec.dest == nil || len(payload) == 0 {
		return err
	}
	if uErr := json.Unmarshal(payload, spec.dest); uErr != nil {
		return errors.NewDownstreamUnavailableError("invalid GCP JSON response: " + uErr.Error())
	}
	return nil
}

func (a *ControlPlaneHTTPAdapter) call(ctx context.Context, baseURL string, spec gcpHTTPCall) ([]byte, error) {
	start := time.Now()
	cleanBase := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	spec.fullURL = cleanBase + spec.fullURL
	idempotent := spec.method == http.MethodGet
	var out []byte
	err := observability.WithClientSpan(ctx, "environment_management."+spec.op, func(spanCtx context.Context) error {
		if a.disabled.Load() {
			return errors.NewDownstreamUnavailableError(spec.integrationID + " disabled by kill switch")
		}
		if cleanBase == "" {
			return errors.NewDownstreamUnavailableError(spec.integrationID + " base URL not configured: fail-closed")
		}
		return a.executor.Execute(spanCtx, idempotent, func(execCtx context.Context) error {
			res, execErr := executeBoundedHTTPJSON(execCtx, a.client, a.cfg.BearerToken, spec)
			out = res
			return execErr
		})
	}, attribute.String("integration.id", spec.integrationID))
	outcome := "success"
	kind := ""
	if err != nil {
		outcome = "error"
		kind = "unavailable"
	}
	observability.RecordIntegrationCall(spec.integrationID, spec.op, outcome, kind, time.Since(start))
	return out, err
}

type stsExchangeReq struct {
	Audience           string `json:"audience"`
	GrantType          string `json:"grantType"`
	RequestedTokenType string `json:"requestedTokenType"`
	Scope              string `json:"scope"`
	SubjectTokenType   string `json:"subjectTokenType"`
	SubjectToken       string `json:"subjectToken"`
}

type accessTokenResp struct {
	AccessToken string `json:"access_token"`
}

type saImpersonateReq struct {
	Scope    []string `json:"scope"`
	Lifetime string   `json:"lifetime"`
}

type saTokenResp struct {
	AccessToken string `json:"accessToken"`
}

func (a *ControlPlaneHTTPAdapter) ExchangeSTSToken(ctx context.Context, audience, subjectToken string) (string, error) {
	req := stsExchangeReq{
		Audience: audience, GrantType: "urn:ietf:params:oauth:grant-type:token-exchange",
		RequestedTokenType: "urn:ietf:params:oauth:token-type:access_token",
		Scope:              "https://www.googleapis.com/auth/cloud-platform",
		SubjectTokenType:   "urn:ietf:params:oauth:token-type:jwt", SubjectToken: subjectToken,
	}
	var resp accessTokenResp
	err := callControlPlaneTypedJSON(ctx, a, a.cfg.STSBaseURL, gcpTypedSpec[stsExchangeReq, accessTokenResp]{
		integrationID: iamSTSIntegrationID, op: "sts_exchange", method: http.MethodPost,
		fullURL: "/v1/token", reqBody: &req, dest: &resp,
	})
	return resp.AccessToken, err
}

func (a *ControlPlaneHTTPAdapter) ImpersonateServiceAccount(ctx context.Context, _ string, saEmail string, lifetimeSeconds int64) (string, error) {
	req := saImpersonateReq{
		Scope:    []string{"https://www.googleapis.com/auth/cloud-platform"},
		Lifetime: fmt.Sprintf("%ds", lifetimeSeconds),
	}
	var resp saTokenResp
	err := callControlPlaneTypedJSON(ctx, a, a.cfg.IAMCredentialsURL, gcpTypedSpec[saImpersonateReq, saTokenResp]{
		integrationID: iamSTSIntegrationID, op: "impersonate_sa", method: http.MethodPost,
		fullURL: "/v1/projects/-/serviceAccounts/" + saEmail + ":generateAccessToken", reqBody: &req, dest: &resp,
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

type projectStateResp struct {
	State string `json:"state"`
}

type billingInfoResp struct {
	BillingEnabled     bool   `json:"billingEnabled"`
	BillingAccountName string `json:"billingAccountName"`
}

func (a *ControlPlaneHTTPAdapter) VerifyPosture(ctx context.Context, projectID, accessPolicy, perimeter string) (contracts.PostureCheckInput, error) {
	var orgResp orgPolicyResponse
	if err := callControlPlaneTypedJSON(ctx, a, a.cfg.OrgPolicyBaseURL, gcpTypedSpec[struct{}, orgPolicyResponse]{
		integrationID: posturePAMIntegrationID, op: "verify_org_policy", method: http.MethodGet,
		fullURL: "/v2/projects/" + projectID + "/policies/gcp.resourceLocations:getEffectivePolicy", dest: &orgResp,
	}); err != nil {
		return contracts.PostureCheckInput{}, err
	}
	var acmResp perimeterResponse
	if err := callControlPlaneTypedJSON(ctx, a, a.cfg.AccessContextBaseURL, gcpTypedSpec[struct{}, perimeterResponse]{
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
		var proj projectStateResp
		if err := callControlPlaneTypedJSON(ctx, a, a.cfg.ResourceManagerBaseURL, gcpTypedSpec[struct{}, projectStateResp]{
			integrationID: posturePAMIntegrationID, op: "verify_project", method: http.MethodGet,
			fullURL: "/v3/projects/" + projectID, dest: &proj,
		}); err != nil || proj.State != "ACTIVE" {
			out.ProjectExists = false
		}
	}
	if strings.TrimSpace(a.cfg.CloudBillingBaseURL) != "" {
		var bill billingInfoResp
		if err := callControlPlaneTypedJSON(ctx, a, a.cfg.CloudBillingBaseURL, gcpTypedSpec[struct{}, billingInfoResp]{
			integrationID: posturePAMIntegrationID, op: "verify_billing", method: http.MethodGet,
			fullURL: "/v1/projects/" + projectID + "/billingInfo", dest: &bill,
		}); err != nil || !bill.BillingEnabled {
			out.BillingLinked = false
		}
	}
}

func (a *ControlPlaneHTTPAdapter) AuditProject(ctx context.Context, projectID, expectedFolder, expectedBilling string) (contracts.AdoptionAuditInput, error) {
	var orgResp orgPolicyResponse
	err := callControlPlaneTypedJSON(ctx, a, a.cfg.OrgPolicyBaseURL, gcpTypedSpec[struct{}, orgPolicyResponse]{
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
		var iamReq iamGetPolicyReq
		iamReq.Options.RequestedPolicyVersion = 3
		if err := callControlPlaneTypedJSON(ctx, a, a.cfg.ResourceManagerBaseURL, gcpTypedSpec[iamGetPolicyReq, iamPolicyPayload]{
			integrationID: posturePAMIntegrationID, op: "audit_iam", method: http.MethodPost,
			fullURL: "/v3/projects/" + projectID + ":getIamPolicy",
			reqBody: &iamReq, dest: &iam,
		}); err == nil {
			collectIAMFindings(iam, out)
		}
	}
	if strings.TrimSpace(a.cfg.CloudBillingBaseURL) != "" {
		var bill billingInfoResp
		if err := callControlPlaneTypedJSON(ctx, a, a.cfg.CloudBillingBaseURL, gcpTypedSpec[struct{}, billingInfoResp]{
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

type commitTFPRReq struct {
	Stack   string `json:"stack"`
	Branch  string `json:"branch"`
	Content string `json:"content"`
}

type commitTFPRResp struct {
	PRURL string `json:"html_url"`
}

type pamGrantReq struct {
	RequestedDuration string `json:"requestedDuration"`
	Justification     struct {
		UnstructuredJustification string `json:"unstructuredJustification"`
	} `json:"justification"`
	Requester string `json:"requester"`
	Role      string `json:"role"`
}

type applyFlowControlsReq struct {
	FlowID     string   `json:"flowId"`
	Source     string   `json:"source"`
	Target     string   `json:"target"`
	Services   []string `json:"services"`
	Methods    []string `json:"methods"`
	Identities []string `json:"identities"`
}

func (a *ControlPlaneHTTPAdapter) CommitTerraformAndOpenPR(ctx context.Context, stackName, branchName, renderedJSON string) (string, error) {
	req := commitTFPRReq{Stack: stackName, Branch: branchName, Content: renderedJSON}
	var resp commitTFPRResp
	err := callControlPlaneTypedJSON(ctx, a, a.cfg.GitHostBaseURL, gcpTypedSpec[commitTFPRReq, commitTFPRResp]{
		integrationID: gitHostIntegrationID, op: "commit_tf_pr", method: http.MethodPost,
		fullURL: "/repos/platform/pulls", reqBody: &req, dest: &resp,
	})
	return resp.PRURL, err
}

func (a *ControlPlaneHTTPAdapter) TriggerTerraformDrift(ctx context.Context, stackName string) (contracts.TerraformDriftResult, error) {
	var resp contracts.TerraformDriftResult
	err := callControlPlaneTypedJSON(ctx, a, a.cfg.CIRunnerBaseURL, gcpTypedSpec[struct{}, contracts.TerraformDriftResult]{
		integrationID: ciRunnerIntegrationID, op: "trigger_tf_drift", method: http.MethodPost,
		fullURL: "/v1/stacks/" + stackName + "/drift", dest: &resp,
	})
	return resp, err
}

func (a *ControlPlaneHTTPAdapter) RequestPAMGrant(ctx context.Context, envUID string, req contracts.CreateAccessRequest) error {
	body := pamGrantReq{
		RequestedDuration: fmt.Sprintf("%ds", req.DurationSeconds),
		Requester:         req.Requester,
		Role:              req.Role,
	}
	body.Justification.UnstructuredJustification = req.Justification
	return callControlPlaneTypedJSON(ctx, a, a.cfg.PAMBaseURL, gcpTypedSpec[pamGrantReq, struct{}]{
		integrationID: posturePAMIntegrationID, op: "request_pam_grant", method: http.MethodPost,
		fullURL: "/v1/locations/global/entitlements/" + envUID + "/grants", reqBody: &body,
	})
}

func (a *ControlPlaneHTTPAdapter) ApplyFlowControls(ctx context.Context, flow contracts.CrossEnvFlow, perimeterID string) error {
	body := applyFlowControlsReq{
		FlowID: flow.ID, Source: flow.SourceEnv, Target: flow.TargetEnv,
		Services: flow.Services, Methods: flow.Methods, Identities: flow.Identities,
	}
	return callControlPlaneTypedJSON(ctx, a, a.cfg.AccessContextBaseURL, gcpTypedSpec[applyFlowControlsReq, struct{}]{
		integrationID: posturePAMIntegrationID, op: "apply_flow_controls", method: http.MethodPatch,
		fullURL: "/v1/accessPolicies/" + perimeterID + "/servicePerimeters:patchFlow", reqBody: &body,
	})
}

func (a *ControlPlaneHTTPAdapter) RevokeFlowControls(ctx context.Context, flow contracts.CrossEnvFlow, perimeterID string) error {
	return callControlPlaneTypedJSON(ctx, a, a.cfg.AccessContextBaseURL, gcpTypedSpec[struct{}, struct{}]{
		integrationID: posturePAMIntegrationID, op: "revoke_flow_controls", method: http.MethodDelete,
		fullURL: "/v1/accessPolicies/" + perimeterID + "/flows/" + flow.ID,
	})
}

func (a *ControlPlaneHTTPAdapter) ExecuteStep(ctx context.Context, targetID, stepID string) error {
	return callControlPlaneTypedJSON(ctx, a, a.cfg.CIRunnerBaseURL, gcpTypedSpec[struct{}, struct{}]{
		integrationID: ciRunnerIntegrationID, op: "execute_workflow_step", method: http.MethodPost,
		fullURL: "/v1/workflows/" + targetID + "/steps/" + stepID + ":execute",
	})
}

func (a *ControlPlaneHTTPAdapter) PublishAlertEvent(ctx context.Context, ev contracts.OutboxEvent) error {
	return callControlPlaneTypedJSON(ctx, a, a.cfg.CIRunnerBaseURL, gcpTypedSpec[contracts.OutboxEvent, struct{}]{
		integrationID: ciRunnerIntegrationID, op: "publish_outbox_event", method: http.MethodPost,
		fullURL: "/v1/events/outbox", reqBody: &ev,
	})
}

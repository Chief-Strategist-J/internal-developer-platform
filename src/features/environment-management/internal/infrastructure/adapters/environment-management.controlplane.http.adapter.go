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
	"sync"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel/attribute"
	networkingv1 "k8s.io/api/networking/v1"
	k8serrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"internal-developer-platform/src/features/environment-management/internal/contracts"
	"internal-developer-platform/src/features/environment-management/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/clients/argocd"
	"internal-developer-platform/src/infra/clients/kubernetes"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/constants"
	"internal-developer-platform/src/shared/errors"
)

const (
	iamSTSIntegrationID     = "environment-management-gcp-iam-sts"
	posturePAMIntegrationID = "environment-management-gcp-orgpolicy-acm-pam"
	gitHostIntegrationID    = "environment-management-git-host"
	ciRunnerIntegrationID   = "environment-management-ci-runner"
)

type ControlPlaneHTTPConfig struct {
	STSBaseURL              string
	IAMCredentialsURL       string
	OrgPolicyBaseURL        string
	AccessContextBaseURL    string
	ResourceManagerBaseURL  string
	CloudBillingBaseURL     string
	PAMBaseURL              string
	AssetInventoryBaseURL   string
	IAMDenyBaseURL          string
	ComputeBaseURL          string
	LoggingBaseURL          string
	IAMBaseURL              string
	MetadataServerBaseURL   string
	GCSBaseURL              string
	KMSBaseURL              string
	GKEBaseURL              string
	CloudDNSBaseURL         string
	IAPBaseURL              string
	GitHostBaseURL          string
	CIRunnerBaseURL         string
	GitProvider             string
	GitHubOwner             string
	GitHubRepo              string
	GitHubBaseBranch        string
	GitHubAppID             string
	GitHubAppInstallationID string
	GitHubAppPrivateKeyPEM  string
	GitLabProjectID         string
	CloudBuildProjectID     string
	WIFAudience             string
	RuntimeOIDCToken        string
	GitHostToken            string
	TFStateBucket           string
	TFStateKMSKey           string
	CloudDNSZone            string
	CloudDNSProjectID       string
	IAPBackendService       string
	EdgeSettings            func(ctx context.Context, tenantRef string) (contracts.EdgeSettings, error)
	ServiceAccounts         map[string]string
	BootstrapProfiles       map[string][]contracts.BootstrapSAProfile
	TokenLifetimeSeconds    int64
	FailMode                string
	BearerToken             string
	Endpoints               map[string]string
	Timeout                 time.Duration
	K8sClient               *kubernetes.KubernetesClient
	ArgoClient              *argocd.ArgoCDClient
}

func resolveConfiguredEndpoint(endpoints map[string]string, key string, args ...any) (string, error) {
	tmpl := strings.TrimSpace(endpoints[key])
	if tmpl == "" {
		return "", errors.NewDownstreamUnavailableError("endpoint template not configured in config/endpoints.yaml: " + key)
	}
	if len(args) == 0 {
		return tmpl, nil
	}
	return fmt.Sprintf(tmpl, args...), nil
}

type ControlPlaneHTTPAdapter struct {
	cfg             ControlPlaneHTTPConfig
	gitHost         ports.GitHostPort
	k8s             *kubernetes.KubernetesClient
	argo            *argocd.ArgoCDClient
	client          *http.Client
	executor        *resilience.ResilienceExecutor
	disabled        atomic.Bool
	gitTokenMu      sync.Mutex
	cachedGitToken  string
	cachedGitExpiry time.Time
}

func NewControlPlaneHTTPAdapter(cfg ControlPlaneHTTPConfig) *ControlPlaneHTTPAdapter {
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = defaultGCPHTTPTimeout
	}
	cp := &ControlPlaneHTTPAdapter{
		cfg:      cfg,
		k8s:      cfg.K8sClient,
		argo:     cfg.ArgoClient,
		executor: resilience.NewResilienceExecutor(resilience.DefaultResilienceConfig()),
		client: resilience.NewHTTPClient(resilience.HTTPClientConfig{
			Timeout:            timeout,
			BlockRedirects:     true,
			RedirectErrMessage: "control-plane HTTP redirect blocked per I-146",
		}),
	}
	cp.gitHost = NewGitHostAdapter(cfg, cp)
	return cp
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

func (a *ControlPlaneHTTPAdapter) resolveTokenForSpec(ctx context.Context, spec gcpHTTPCall) (string, error) {
	if spec.tokenOverride != "" {
		return spec.tokenOverride, nil
	}
	if spec.saRole != "" {
		return a.TokenForSARole(ctx, spec.saRole)
	}
	return a.cfg.BearerToken, nil
}

func (a *ControlPlaneHTTPAdapter) TokenForSARole(ctx context.Context, saRole string) (string, error) {
	saEmail := strings.TrimSpace(a.cfg.ServiceAccounts[saRole])
	if saEmail == "" {
		return a.cfg.BearerToken, nil
	}
	oidcToken, err := a.fetchRuntimeOIDCToken(ctx)
	if err != nil {
		return "", err
	}
	aud := strings.TrimSpace(a.cfg.WIFAudience)
	if aud == "" {
		return "", errors.NewDownstreamUnavailableError("wif_audience required for SA impersonation: fail-closed")
	}
	fedToken, err := a.ExchangeSTSToken(ctx, aud, oidcToken)
	if err != nil {
		return "", err
	}
	lifetime := a.cfg.TokenLifetimeSeconds
	if lifetime <= 0 || lifetime > 3600 {
		lifetime = 3600
	}
	return a.ImpersonateServiceAccount(ctx, fedToken, saEmail, lifetime)
}

func (a *ControlPlaneHTTPAdapter) fetchRuntimeOIDCToken(ctx context.Context) (string, error) {
	if tok := strings.TrimSpace(a.cfg.RuntimeOIDCToken); tok != "" {
		return tok, nil
	}
	metaPath, err := resolveConfiguredEndpoint(a.cfg.Endpoints, constants.ExtEndpointKeyGCPMetadataToken)
	if err != nil {
		return "", err
	}
	var resp accessTokenResp
	if err := callControlPlaneTypedJSON(ctx, a, a.cfg.MetadataServerBaseURL, gcpTypedSpec[struct{}, accessTokenResp]{
		integrationID: iamSTSIntegrationID, op: "metadata_oidc_token", method: http.MethodGet,
		fullURL: metaPath, dest: &resp, headers: map[string]string{"Metadata-Flavor": "Google"},
		tokenOverride: "skip-static",
	}); err != nil {
		return "", err
	}
	return resp.AccessToken, nil
}

func (a *ControlPlaneHTTPAdapter) call(ctx context.Context, baseURL string, spec gcpHTTPCall) ([]byte, error) {
	start := time.Now()
	cleanBase := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	spec.fullURL = cleanBase + spec.fullURL
	var out []byte
	err := instrument.ClientSpan(ctx, "environment_management."+spec.op, func(spanCtx context.Context) error {
		if a.disabled.Load() {
			return instrument.FromExternal(errors.NewDownstreamUnavailableError(spec.integrationID + " disabled by kill switch"))
		}
		if cleanBase == "" {
			return instrument.FromExternal(errors.NewDownstreamUnavailableError(spec.integrationID + " base URL not configured: fail-closed"))
		}
		tok, tErr := a.callToken(spanCtx, spec)
		if tErr != nil {
			return instrument.FromExternal(tErr)
		}
		attempt := 0
		execErr := a.executor.Execute(spanCtx, spec.method == http.MethodGet, func(execCtx context.Context) error {
			attempt++
			return tracedAttempt(execCtx, attempt, spec, func(attemptCtx context.Context) error {
				res, innerErr := executeBoundedHTTPJSON(attemptCtx, a.client, tok, spec)
				out = res
				return innerErr
			})
		})
		return instrument.FromExternal(execErr)
	}, attribute.String("app.feature", "environment-management"), attribute.String("app.role", "adapter"), attribute.String("integration.id", spec.integrationID))
	recordControlPlaneMetric(spec, start, err)
	return out, err
}

func (a *ControlPlaneHTTPAdapter) callToken(ctx context.Context, spec gcpHTTPCall) (string, error) {
	tok, err := a.resolveTokenForSpec(ctx, spec)
	if tok == "skip-static" {
		tok = ""
	}
	return tok, err
}

func recordControlPlaneMetric(spec gcpHTTPCall, start time.Time, err error) {
	outcome, kind := "success", ""
	if err != nil {
		outcome, kind = "error", "unavailable"
	}
	observability.RecordIntegrationCall(spec.integrationID, spec.op, outcome, kind, time.Since(start))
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
	scope, err := resolveConfiguredEndpoint(a.cfg.Endpoints, constants.ExtEndpointKeyGCPOAuthScope)
	if err != nil {
		return "", err
	}
	tokenPath, err := resolveConfiguredEndpoint(a.cfg.Endpoints, constants.ExtEndpointKeyGCPSTSToken)
	if err != nil {
		return "", err
	}
	req := stsExchangeReq{
		Audience: audience, GrantType: "urn:ietf:params:oauth:grant-type:token-exchange",
		RequestedTokenType: "urn:ietf:params:oauth:token-type:access_token",
		Scope:              scope,
		SubjectTokenType:   "urn:ietf:params:oauth:token-type:jwt", SubjectToken: subjectToken,
	}
	var resp accessTokenResp
	err = callControlPlaneTypedJSON(ctx, a, a.cfg.STSBaseURL, gcpTypedSpec[stsExchangeReq, accessTokenResp]{
		integrationID: iamSTSIntegrationID, op: "sts_exchange", method: http.MethodPost,
		fullURL: tokenPath, reqBody: &req, dest: &resp, tokenOverride: "skip-static",
	})
	return resp.AccessToken, err
}

func (a *ControlPlaneHTTPAdapter) ImpersonateServiceAccount(ctx context.Context, authToken string, saEmail string, lifetimeSeconds int64) (string, error) {
	scope, err := resolveConfiguredEndpoint(a.cfg.Endpoints, constants.ExtEndpointKeyGCPOAuthScope)
	if err != nil {
		return "", err
	}
	impPath, err := resolveConfiguredEndpoint(a.cfg.Endpoints, constants.ExtEndpointKeyGCPSAImpersonate, saEmail)
	if err != nil {
		return "", err
	}
	req := saImpersonateReq{
		Scope:    []string{scope},
		Lifetime: fmt.Sprintf("%ds", lifetimeSeconds),
	}
	var resp saTokenResp
	err = callControlPlaneTypedJSON(ctx, a, a.cfg.IAMCredentialsURL, gcpTypedSpec[saImpersonateReq, saTokenResp]{
		integrationID: iamSTSIntegrationID, op: "impersonate_sa", method: http.MethodPost,
		fullURL: impPath, reqBody: &req, dest: &resp, tokenOverride: authToken,
	})
	return resp.AccessToken, err
}

type orgPolicyResponse struct {
	Spec struct {
		Rules []struct {
			Enforce bool `json:"enforce"`
			DenyAll bool `json:"denyAll"`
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

type iamBindingCondition struct {
	Title      string `json:"title,omitempty"`
	Expression string `json:"expression,omitempty"`
}

type iamConditionalBinding struct {
	Role      string               `json:"role"`
	Members   []string             `json:"members"`
	Condition *iamBindingCondition `json:"condition,omitempty"`
}

type iamConditionalPolicyPayload struct {
	Version  int                     `json:"version"`
	ETag     string                  `json:"etag"`
	Bindings []iamConditionalBinding `json:"bindings"`
}

type projectStateResp struct {
	State  string `json:"state"`
	Parent string `json:"parent"`
}

type billingInfoResp struct {
	BillingEnabled     bool   `json:"billingEnabled"`
	BillingAccountName string `json:"billingAccountName"`
}

type denyPoliciesResp struct {
	Policies []struct {
		Name string `json:"name"`
	} `json:"policies"`
}

type xpnHostResp struct {
	Name string `json:"name"`
}

type loggingSinksResp struct {
	Sinks []struct {
		Name        string `json:"name"`
		Destination string `json:"destination"`
	} `json:"sinks"`
}

type assetSearchResp struct {
	Results []struct {
		Name        string `json:"name"`
		DisplayName string `json:"displayName"`
		AssetType   string `json:"assetType"`
		Location    string `json:"location"`
		State       string `json:"state"`
	} `json:"results"`
}

type serviceAccountsResp struct {
	Accounts []struct {
		Name  string `json:"name"`
		Email string `json:"email"`
	} `json:"accounts"`
}

type saKeysResp struct {
	Keys []struct {
		Name string `json:"name"`
	} `json:"keys"`
}

func (a *ControlPlaneHTTPAdapter) VerifyPosture(ctx context.Context, projectID, accessPolicy, perimeter string) (contracts.PostureCheckInput, error) {
	orgOK, hasExtIP, err := a.verifyOrgPolicies(ctx, projectID)
	if err != nil {
		return contracts.PostureCheckInput{}, err
	}
	perimOK, err := a.verifyPerimeter(ctx, accessPolicy, perimeter)
	if err != nil {
		return contracts.PostureCheckInput{}, err
	}
	denyOK, sharedVPC, sinkOK, err := a.verifyNetworkDenyAndSinks(ctx, projectID)
	if err != nil {
		return contracts.PostureCheckInput{}, err
	}
	projOK, billOK, err := a.verifyProjectAndBilling(ctx, projectID)
	if err != nil {
		return contracts.PostureCheckInput{}, err
	}
	return contracts.PostureCheckInput{
		ProjectExists: projOK, BillingLinked: billOK, OrgPoliciesValid: orgOK,
		DenyPoliciesValid: denyOK, SharedVPCAttached: sharedVPC, HasExternalIPs: hasExtIP,
		PerimeterEnforced: perimOK, AuditSinksActive: sinkOK,
	}, nil
}

func (a *ControlPlaneHTTPAdapter) verifyOrgPolicies(ctx context.Context, projectID string) (bool, bool, error) {
	locOK, err := a.checkOrgPolicyEnforced(ctx, projectID, "gcp.resourceLocations")
	if err != nil {
		return false, true, err
	}
	keyOK, err := a.checkOrgPolicyEnforced(ctx, projectID, "iam.disableServiceAccountKeyCreation")
	if err != nil {
		return false, true, err
	}
	extBlocked, err := a.checkOrgPolicyEnforced(ctx, projectID, "compute.vmExternalIpAccess")
	if err != nil {
		return false, true, err
	}
	return locOK && keyOK && extBlocked, !extBlocked, nil
}

func (a *ControlPlaneHTTPAdapter) checkOrgPolicyEnforced(ctx context.Context, projectID, policy string) (bool, error) {
	path, err := resolveConfiguredEndpoint(a.cfg.Endpoints, constants.ExtEndpointKeyGCPOrgEffectivePolicy, projectID, policy)
	if err != nil {
		return false, err
	}
	var resp orgPolicyResponse
	if err := callControlPlaneTypedJSON(ctx, a, a.cfg.OrgPolicyBaseURL, gcpTypedSpec[struct{}, orgPolicyResponse]{
		integrationID: posturePAMIntegrationID, op: "verify_org_policy", method: http.MethodGet,
		fullURL: path, dest: &resp, saRole: constants.RoleSAVerifier,
	}); err != nil {
		return false, err
	}
	for _, r := range resp.Spec.Rules {
		if r.Enforce || r.DenyAll {
			return true, nil
		}
	}
	return false, nil
}

func (a *ControlPlaneHTTPAdapter) verifyPerimeter(ctx context.Context, accessPolicy, perimeter string) (bool, error) {
	cleanPerim := strings.TrimPrefix(perimeter, "/")
	var path string
	var err error
	if strings.HasPrefix(cleanPerim, "accessPolicies/") {
		path, err = resolveConfiguredEndpoint(a.cfg.Endpoints, constants.ExtEndpointKeyGCPACMPerimeterDirect, cleanPerim)
	} else {
		ap := strings.TrimPrefix(strings.TrimPrefix(accessPolicy, "/"), "accessPolicies/")
		path, err = resolveConfiguredEndpoint(a.cfg.Endpoints, constants.ExtEndpointKeyGCPACMPerimeter, ap, perimeter)
	}
	if err != nil {
		return false, err
	}
	var acmResp perimeterResponse
	if err := callControlPlaneTypedJSON(ctx, a, a.cfg.AccessContextBaseURL, gcpTypedSpec[struct{}, perimeterResponse]{
		integrationID: posturePAMIntegrationID, op: "verify_perimeter", method: http.MethodGet,
		fullURL: path, dest: &acmResp, saRole: constants.RoleSAVerifier,
	}); err != nil {
		return false, err
	}
	return len(acmResp.Status.Resources) > 0 && !acmResp.UseExplicitDryRunSpec, nil
}

func (a *ControlPlaneHTTPAdapter) verifyNetworkDenyAndSinks(ctx context.Context, projectID string) (bool, bool, bool, error) {
	denyOK, err := a.verifyIAMDenyPolicies(ctx, projectID)
	if err != nil {
		return false, false, false, err
	}
	vpcOK, err := a.verifySharedVPC(ctx, projectID)
	if err != nil {
		return false, false, false, err
	}
	sinkOK, err := a.verifyLoggingSinks(ctx, projectID)
	return denyOK, vpcOK, sinkOK, err
}

func (a *ControlPlaneHTTPAdapter) verifyIAMDenyPolicies(ctx context.Context, projectID string) (bool, error) {
	path, err := resolveConfiguredEndpoint(a.cfg.Endpoints, constants.ExtEndpointKeyGCPIAMDenyPolicies, projectID)
	if err != nil {
		return false, err
	}
	var deny denyPoliciesResp
	err = callControlPlaneTypedJSON(ctx, a, a.cfg.IAMDenyBaseURL, gcpTypedSpec[struct{}, denyPoliciesResp]{
		integrationID: posturePAMIntegrationID, op: "verify_iam_deny", method: http.MethodGet,
		fullURL: path, dest: &deny, saRole: constants.RoleSAVerifier,
	})
	return len(deny.Policies) > 0, err
}

func (a *ControlPlaneHTTPAdapter) verifySharedVPC(ctx context.Context, projectID string) (bool, error) {
	path, err := resolveConfiguredEndpoint(a.cfg.Endpoints, constants.ExtEndpointKeyGCPComputeXPNHost, projectID)
	if err != nil {
		return false, err
	}
	var xpn xpnHostResp
	err = callControlPlaneTypedJSON(ctx, a, a.cfg.ComputeBaseURL, gcpTypedSpec[struct{}, xpnHostResp]{
		integrationID: posturePAMIntegrationID, op: "verify_shared_vpc", method: http.MethodGet,
		fullURL: path, dest: &xpn, saRole: constants.RoleSAVerifier,
	})
	return strings.TrimSpace(xpn.Name) != "", err
}

func (a *ControlPlaneHTTPAdapter) verifyLoggingSinks(ctx context.Context, projectID string) (bool, error) {
	path, err := resolveConfiguredEndpoint(a.cfg.Endpoints, constants.ExtEndpointKeyGCPLoggingSinks, projectID)
	if err != nil {
		return false, err
	}
	var sinks loggingSinksResp
	err = callControlPlaneTypedJSON(ctx, a, a.cfg.LoggingBaseURL, gcpTypedSpec[struct{}, loggingSinksResp]{
		integrationID: posturePAMIntegrationID, op: "verify_logging_sinks", method: http.MethodGet,
		fullURL: path, dest: &sinks, saRole: constants.RoleSAVerifier,
	})
	return hasValidLoggingSink(sinks), err
}

func hasValidLoggingSink(sinks loggingSinksResp) bool {
	for _, s := range sinks.Sinks {
		if strings.TrimSpace(s.Name) != "" && strings.TrimSpace(s.Destination) != "" {
			return true
		}
	}
	return false
}

func (a *ControlPlaneHTTPAdapter) verifyProjectAndBilling(ctx context.Context, projectID string) (bool, bool, error) {
	projPath, err := resolveConfiguredEndpoint(a.cfg.Endpoints, constants.ExtEndpointKeyGCPProjectGet, projectID)
	if err != nil {
		return false, false, err
	}
	var proj projectStateResp
	if err := callControlPlaneTypedJSON(ctx, a, a.cfg.ResourceManagerBaseURL, gcpTypedSpec[struct{}, projectStateResp]{
		integrationID: posturePAMIntegrationID, op: "verify_project", method: http.MethodGet,
		fullURL: projPath, dest: &proj, saRole: constants.RoleSAVerifier,
	}); err != nil {
		return false, false, err
	}
	billPath, err := resolveConfiguredEndpoint(a.cfg.Endpoints, constants.ExtEndpointKeyGCPProjectBilling, projectID)
	if err != nil {
		return false, false, err
	}
	var bill billingInfoResp
	if err := callControlPlaneTypedJSON(ctx, a, a.cfg.CloudBillingBaseURL, gcpTypedSpec[struct{}, billingInfoResp]{
		integrationID: posturePAMIntegrationID, op: "verify_billing", method: http.MethodGet,
		fullURL: billPath, dest: &bill, saRole: constants.RoleSAVerifier,
	}); err != nil {
		return false, false, err
	}
	return proj.State == "ACTIVE", bill.BillingEnabled, nil
}

func (a *ControlPlaneHTTPAdapter) AuditProject(ctx context.Context, projectID, expectedFolder, expectedBilling string) (contracts.AdoptionAuditInput, error) {
	saConstraintOK, err := a.checkOrgPolicyEnforced(ctx, projectID, "iam.disableServiceAccountKeyCreation")
	if err != nil {
		return contracts.AdoptionAuditInput{}, err
	}
	out := contracts.AdoptionAuditInput{
		ParentFolderID: expectedFolder, BillingAccountID: "", ExpectedBillingID: expectedBilling,
	}
	if !saConstraintOK {
		out.ServiceAccountKeys = append(out.ServiceAccountKeys, "sa_key_constraint_disabled")
	}
	if err := a.inspectProjectIAMAndBilling(ctx, projectID, &out); err != nil {
		return contracts.AdoptionAuditInput{}, err
	}
	if err := a.inspectAssetsAndSAKeys(ctx, projectID, &out); err != nil {
		return contracts.AdoptionAuditInput{}, err
	}
	hasTF, err := a.checkExistingGCSState(ctx, projectID)
	if err != nil {
		return contracts.AdoptionAuditInput{}, err
	}
	out.HasExistingTFState = hasTF
	return out, nil
}

func (a *ControlPlaneHTTPAdapter) inspectProjectIAMAndBilling(ctx context.Context, projectID string, out *contracts.AdoptionAuditInput) error {
	projPath, err := resolveConfiguredEndpoint(a.cfg.Endpoints, constants.ExtEndpointKeyGCPProjectGet, projectID)
	if err != nil {
		return err
	}
	var proj projectStateResp
	if err := callControlPlaneTypedJSON(ctx, a, a.cfg.ResourceManagerBaseURL, gcpTypedSpec[struct{}, projectStateResp]{
		integrationID: posturePAMIntegrationID, op: "audit_project_meta", method: http.MethodGet,
		fullURL: projPath, dest: &proj, saRole: constants.RoleSAVerifier,
	}); err != nil {
		return err
	}
	if strings.TrimSpace(proj.Parent) != "" {
		out.ParentFolderID = strings.TrimSpace(proj.Parent)
	}
	return a.fetchAuditIAMAndBilling(ctx, projectID, out)
}

func (a *ControlPlaneHTTPAdapter) fetchAuditIAMAndBilling(ctx context.Context, projectID string, out *contracts.AdoptionAuditInput) error {
	iamPath, err := resolveConfiguredEndpoint(a.cfg.Endpoints, constants.ExtEndpointKeyGCPProjectGetIAMPolicy, projectID)
	if err != nil {
		return err
	}
	var iam iamPolicyPayload
	var iamReq iamGetPolicyReq
	iamReq.Options.RequestedPolicyVersion = 3
	if err := callControlPlaneTypedJSON(ctx, a, a.cfg.ResourceManagerBaseURL, gcpTypedSpec[iamGetPolicyReq, iamPolicyPayload]{
		integrationID: posturePAMIntegrationID, op: "audit_iam", method: http.MethodPost,
		fullURL: iamPath, reqBody: &iamReq, dest: &iam, saRole: constants.RoleSAVerifier,
	}); err != nil {
		return err
	}
	collectIAMFindings(iam, out)
	return a.fetchAuditBilling(ctx, projectID, out)
}

func (a *ControlPlaneHTTPAdapter) fetchAuditBilling(ctx context.Context, projectID string, out *contracts.AdoptionAuditInput) error {
	billPath, err := resolveConfiguredEndpoint(a.cfg.Endpoints, constants.ExtEndpointKeyGCPProjectBilling, projectID)
	if err != nil {
		return err
	}
	var bill billingInfoResp
	if err := callControlPlaneTypedJSON(ctx, a, a.cfg.CloudBillingBaseURL, gcpTypedSpec[struct{}, billingInfoResp]{
		integrationID: posturePAMIntegrationID, op: "audit_billing", method: http.MethodGet,
		fullURL: billPath, dest: &bill, saRole: constants.RoleSAVerifier,
	}); err != nil {
		return err
	}
	out.BillingAccountID = strings.TrimPrefix(bill.BillingAccountName, "billingAccounts/")
	return nil
}

func (a *ControlPlaneHTTPAdapter) inspectAssetsAndSAKeys(ctx context.Context, projectID string, out *contracts.AdoptionAuditInput) error {
	assetPath, err := resolveConfiguredEndpoint(a.cfg.Endpoints, constants.ExtEndpointKeyGCPAssetSearch, projectID)
	if err != nil {
		return err
	}
	var assets assetSearchResp
	if err := callControlPlaneTypedJSON(ctx, a, a.cfg.AssetInventoryBaseURL, gcpTypedSpec[struct{}, assetSearchResp]{
		integrationID: posturePAMIntegrationID, op: "audit_cloud_assets", method: http.MethodGet,
		fullURL: assetPath, dest: &assets, saRole: constants.RoleSAVerifier,
	}); err != nil {
		return err
	}
	collectAssetFindings(assets, out)
	return a.inspectServiceAccountKeys(ctx, projectID, out)
}

func (a *ControlPlaneHTTPAdapter) inspectServiceAccountKeys(ctx context.Context, projectID string, out *contracts.AdoptionAuditInput) error {
	saListPath, err := resolveConfiguredEndpoint(a.cfg.Endpoints, constants.ExtEndpointKeyGCPIAMServiceAccounts, projectID)
	if err != nil {
		return err
	}
	var sas serviceAccountsResp
	if err := callControlPlaneTypedJSON(ctx, a, a.cfg.IAMBaseURL, gcpTypedSpec[struct{}, serviceAccountsResp]{
		integrationID: posturePAMIntegrationID, op: "audit_service_accounts", method: http.MethodGet,
		fullURL: saListPath, dest: &sas, saRole: constants.RoleSAVerifier,
	}); err != nil {
		return err
	}
	for _, sa := range sas.Accounts {
		if err := a.collectKeysForSA(ctx, projectID, sa.Name, sa.Email, out); err != nil {
			return err
		}
	}
	return nil
}

func (a *ControlPlaneHTTPAdapter) collectKeysForSA(ctx context.Context, projectID, name, email string, out *contracts.AdoptionAuditInput) error {
	saPath := strings.TrimPrefix(name, "/")
	if saPath == "" {
		saPath = "projects/" + projectID + "/serviceAccounts/" + email
	}
	keysPath, err := resolveConfiguredEndpoint(a.cfg.Endpoints, constants.ExtEndpointKeyGCPIAMSAKeys, saPath)
	if err != nil {
		return err
	}
	var keys saKeysResp
	if err := callControlPlaneTypedJSON(ctx, a, a.cfg.IAMBaseURL, gcpTypedSpec[struct{}, saKeysResp]{
		integrationID: posturePAMIntegrationID, op: "audit_sa_keys", method: http.MethodGet,
		fullURL: keysPath, dest: &keys, saRole: constants.RoleSAVerifier,
	}); err != nil {
		return err
	}
	for _, k := range keys.Keys {
		out.ServiceAccountKeys = append(out.ServiceAccountKeys, k.Name)
	}
	return nil
}

func collectAssetFindings(assets assetSearchResp, out *contracts.AdoptionAuditInput) {
	for _, r := range assets.Results {
		if r.AssetType == "compute.googleapis.com/Address" || r.AssetType == "compute.googleapis.com/ForwardingRule" {
			out.ExternalIPs = append(out.ExternalIPs, r.Name)
		}
		if r.AssetType == "run.googleapis.com/Service" || r.AssetType == "cloudfunctions.googleapis.com/Function" {
			out.PublicEndpoints = append(out.PublicEndpoints, r.Name)
		}
		if r.AssetType == "storage.googleapis.com/Bucket" && (strings.Contains(strings.ToLower(r.Name), "public") || strings.Contains(strings.ToLower(r.DisplayName), "public") || strings.EqualFold(r.State, "PUBLIC")) {
			out.PublicBuckets = append(out.PublicBuckets, r.Name)
		}
		if r.AssetType == "accesscontextmanager.googleapis.com/ServicePerimeter" && strings.TrimSpace(r.Name) != "" {
			out.ExistingPerimeter = strings.TrimSpace(r.Name)
		}
	}
}

func (a *ControlPlaneHTTPAdapter) UpsertAdditiveIAMBinding(ctx context.Context, projectID, member, role, conditionExpr string) error {
	for attempt := 0; attempt < 3; attempt++ {
		err := a.tryAdditiveIAMOnce(ctx, projectID, member, role, conditionExpr)
		if err == nil {
			return nil
		}
		if !strings.Contains(err.Error(), "409") {
			return err
		}
	}
	return errors.NewConflictError("setIamPolicy etag conflict persisted after 3 attempts")
}

func (a *ControlPlaneHTTPAdapter) tryAdditiveIAMOnce(ctx context.Context, projectID, member, role, conditionExpr string) error {
	getPath, setPath, err := a.resolveIAMPolicyPaths(projectID)
	if err != nil {
		return err
	}
	var iamReq iamGetPolicyReq
	iamReq.Options.RequestedPolicyVersion = 3
	var policy iamConditionalPolicyPayload
	if err := callControlPlaneTypedJSON(ctx, a, a.cfg.ResourceManagerBaseURL, gcpTypedSpec[iamGetPolicyReq, iamConditionalPolicyPayload]{
		integrationID: iamSTSIntegrationID, op: "get_iam_policy_flow", method: http.MethodPost,
		fullURL: getPath, reqBody: &iamReq, dest: &policy, saRole: constants.RoleSAIAMBinder,
	}); err != nil {
		return err
	}
	policy.Version = 3
	binding := iamConditionalBinding{Role: role, Members: []string{member}}
	if strings.TrimSpace(conditionExpr) != "" {
		binding.Condition = &iamBindingCondition{Title: "time-bounded-flow", Expression: conditionExpr}
	}
	policy.Bindings = append(policy.Bindings, binding)
	return a.writeConditionalIAMPolicy(ctx, "set_iam_policy_flow", setPath, policy)
}

func (a *ControlPlaneHTTPAdapter) resolveIAMPolicyPaths(projectID string) (string, string, error) {
	getPath, err := resolveConfiguredEndpoint(a.cfg.Endpoints, constants.ExtEndpointKeyGCPProjectGetIAMPolicy, projectID)
	if err != nil {
		return "", "", err
	}
	setPath, err := resolveConfiguredEndpoint(a.cfg.Endpoints, constants.ExtEndpointKeyGCPProjectSetIAMPolicy, projectID)
	return getPath, setPath, err
}

func (a *ControlPlaneHTTPAdapter) writeConditionalIAMPolicy(ctx context.Context, op, setPath string, policy iamConditionalPolicyPayload) error {
	req := struct {
		Policy iamConditionalPolicyPayload `json:"policy"`
	}{Policy: policy}
	return callControlPlaneTypedJSON(ctx, a, a.cfg.ResourceManagerBaseURL, gcpTypedSpec[struct {
		Policy iamConditionalPolicyPayload `json:"policy"`
	}, struct{}]{
		integrationID: iamSTSIntegrationID, op: op, method: http.MethodPost,
		fullURL: setPath, reqBody: &req, saRole: constants.RoleSAIAMBinder,
	})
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
			if m == "allUsers" || m == "allAuthenticatedUsers" {
				out.ExternalPrincipals = append(out.ExternalPrincipals, m)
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

type cloudBuildStep struct {
	Name string   `json:"name"`
	Args []string `json:"args"`
}

type cloudBuildCreateReq struct {
	Steps []cloudBuildStep `json:"steps"`
	Tags  []string         `json:"tags,omitempty"`
}

type cloudBuildBuild struct {
	ID       string   `json:"id"`
	Status   string   `json:"status"`
	ExitCode int      `json:"exitCode"`
	Findings []string `json:"findings"`
	PlanHash string   `json:"planHash,omitempty"`
	PlanJSON string   `json:"planJson,omitempty"`
}

type cloudBuildOpResp struct {
	Name     string   `json:"name"`
	ID       string   `json:"id"`
	Status   string   `json:"status"`
	ExitCode int      `json:"exitCode"`
	Findings []string `json:"findings"`
	PlanHash string   `json:"planHash,omitempty"`
	PlanJSON string   `json:"planJson,omitempty"`
	Metadata struct {
		Build cloudBuildBuild `json:"build"`
	} `json:"metadata"`
}

func (a *ControlPlaneHTTPAdapter) CommitTerraformAndOpenPR(ctx context.Context, stackName, branchName, renderedJSON string) (string, error) {
	return a.gitHost.CommitAndOpenPR(ctx, stackName, branchName, renderedJSON)
}

func (a *ControlPlaneHTTPAdapter) TriggerTerraformDrift(ctx context.Context, stackName string) (contracts.TerraformDriftResult, error) {
	steps := []cloudBuildStep{{
		Name: "hashicorp/terraform:1.8",
		Args: []string{"plan", "-detailed-exitcode", "-no-color", "-chdir=environments/" + stackName},
	}}
	build, err := a.submitAndWaitCloudBuild(ctx, "trigger_tf_drift", steps, []string{stackName, "drift"}, true)
	if err != nil {
		return contracts.TerraformDriftResult{}, err
	}
	return contracts.TerraformDriftResult{
		Stack: stackName, ExitCode: build.ExitCode, DriftDetected: build.ExitCode == 2, Findings: build.Findings,
	}, nil
}

func (a *ControlPlaneHTTPAdapter) RequestPAMGrant(ctx context.Context, envUID string, req contracts.CreateAccessRequest) error {
	grantPath, err := resolveConfiguredEndpoint(a.cfg.Endpoints, constants.ExtEndpointKeyGCPPAMGrants, envUID)
	if err != nil {
		return err
	}
	body := pamGrantReq{
		RequestedDuration: fmt.Sprintf("%ds", req.DurationSeconds),
		Requester:         req.Requester,
		Role:              req.Role,
	}
	body.Justification.UnstructuredJustification = req.Justification
	return callControlPlaneTypedJSON(ctx, a, a.cfg.PAMBaseURL, gcpTypedSpec[pamGrantReq, struct{}]{
		integrationID: posturePAMIntegrationID, op: "request_pam_grant", method: http.MethodPost,
		fullURL: grantPath, reqBody: &body, saRole: constants.RoleSAPAMManager,
	})
}

func (a *ControlPlaneHTTPAdapter) ApplyFlowControls(ctx context.Context, flow contracts.CrossEnvFlow, perimeterID string) error {
	patchPath, err := resolveConfiguredEndpoint(a.cfg.Endpoints, constants.ExtEndpointKeyGCPACMFlowPatch, perimeterID)
	if err != nil {
		return err
	}
	body := applyFlowControlsReq{
		FlowID: flow.ID, Source: flow.SourceEnv, Target: flow.TargetEnv,
		Services: flow.Services, Methods: flow.Methods, Identities: flow.Identities,
	}
	if err := callControlPlaneTypedJSON(ctx, a, a.cfg.AccessContextBaseURL, gcpTypedSpec[applyFlowControlsReq, struct{}]{
		integrationID: posturePAMIntegrationID, op: "apply_flow_controls", method: http.MethodPatch,
		fullURL: patchPath, reqBody: &body, saRole: constants.RoleSAPerimeterManager,
	}); err != nil {
		return err
	}
	if flow.TargetEnv != "" && len(flow.Identities) > 0 {
		condExpr := fmt.Sprintf("request.time < timestamp('%s')", flow.ExpiresAt.UTC().Format(time.RFC3339))
		if err := a.UpsertAdditiveIAMBinding(ctx, flow.TargetEnv, flow.Identities[0], "roles/viewer", condExpr); err != nil {
			return err
		}
	}
	return a.syncMeshPolicyForFlow(ctx, flow, false)
}

func (a *ControlPlaneHTTPAdapter) RevokeFlowControls(ctx context.Context, flow contracts.CrossEnvFlow, perimeterID string) error {
	revokePath, err := resolveConfiguredEndpoint(a.cfg.Endpoints, constants.ExtEndpointKeyGCPACMFlowRevoke, perimeterID, flow.ID)
	if err != nil {
		return err
	}
	if err := callControlPlaneTypedJSON(ctx, a, a.cfg.AccessContextBaseURL, gcpTypedSpec[struct{}, struct{}]{
		integrationID: posturePAMIntegrationID, op: "revoke_flow_controls", method: http.MethodDelete,
		fullURL: revokePath, saRole: constants.RoleSAPerimeterManager,
	}); err != nil {
		return err
	}
	if flow.TargetEnv != "" && len(flow.Identities) > 0 && strings.TrimSpace(a.cfg.ResourceManagerBaseURL) != "" {
		if err := a.removeConditionalIAMBinding(ctx, flow.TargetEnv, flow.Identities[0], "roles/viewer"); err != nil {
			return err
		}
	}
	return a.syncMeshPolicyForFlow(ctx, flow, true)
}

func (a *ControlPlaneHTTPAdapter) ExecuteStep(ctx context.Context, targetID, stepID string) error {
	if a.argo != nil && (stepID == "argocd_canary_apply" || stepID == "argocd_automated_rollback") {
		return instrument.ClientSpan(ctx, contracts.SpanMeshArgoSync, func(ctx context.Context) error {
			_, err := a.argo.TriggerSync(ctx, targetID, "HEAD", stepID == "argocd_automated_rollback", false)
			return instrument.FromExternal(err)
		})
	}
	steps := resolveCloudBuildStepForID(targetID, stepID)
	if len(steps) == 0 {
		return nil
	}
	_, err := a.submitAndWaitCloudBuild(ctx, "execute_workflow_step", steps, []string{targetID, stepID}, false)
	return err
}

func resolveCloudBuildStepForID(targetID, stepID string) []cloudBuildStep {
	dirFlag := "-chdir=environments/" + targetID
	switch stepID {
	case "init", "terraform_init":
		return []cloudBuildStep{{Name: "hashicorp/terraform:1.8", Args: []string{"init", "-input=false", dirFlag}}}
	case "terraform_generate", "validate", "terraform_validate":
		return []cloudBuildStep{
			{Name: "hashicorp/terraform:1.8", Args: []string{"init", "-backend=false", dirFlag}},
			{Name: "hashicorp/terraform:1.8", Args: []string{"validate", dirFlag}},
		}
	case "apply", "terraform_apply":
		return []cloudBuildStep{
			{Name: "hashicorp/terraform:1.8", Args: []string{"init", "-input=false", dirFlag}},
			{Name: "hashicorp/terraform:1.8", Args: []string{"apply", "-auto-approve", "-input=false", dirFlag}},
		}
	case "destroy", "terraform_destroy":
		return []cloudBuildStep{{Name: "hashicorp/terraform:1.8", Args: []string{"destroy", "-auto-approve", "-input=false", dirFlag}}}
	default:
		return []cloudBuildStep{{Name: "hashicorp/terraform:1.8", Args: []string{"init", "-backend=false", dirFlag}}}
	}
}

func (a *ControlPlaneHTTPAdapter) submitAndWaitCloudBuild(ctx context.Context, op string, steps []cloudBuildStep, tags []string, allowExitTwo bool) (cloudBuildBuild, error) {
	proj := strings.TrimSpace(a.cfg.CloudBuildProjectID)
	if proj == "" {
		return cloudBuildBuild{}, errors.NewDownstreamUnavailableError("cloud_build_project_id not configured: fail-closed")
	}
	createPath, err := resolveConfiguredEndpoint(a.cfg.Endpoints, constants.ExtEndpointKeyGCPCloudBuildCreate, proj)
	if err != nil {
		return cloudBuildBuild{}, err
	}
	req := cloudBuildCreateReq{Steps: steps, Tags: tags}
	var opResp cloudBuildOpResp
	if err := callControlPlaneTypedJSON(ctx, a, a.cfg.CIRunnerBaseURL, gcpTypedSpec[cloudBuildCreateReq, cloudBuildOpResp]{
		integrationID: ciRunnerIntegrationID, op: op, method: http.MethodPost,
		fullURL: createPath, reqBody: &req, dest: &opResp, saRole: constants.RoleSAProjectFactory,
	}); err != nil {
		return cloudBuildBuild{}, err
	}
	b := normalizeBuildFromOp(opResp)
	if isTerminalBuild(b.Status) {
		return validateBuildTerminal(b, allowExitTwo)
	}
	return a.pollCloudBuild(ctx, proj, b.ID, op, allowExitTwo)
}

func (a *ControlPlaneHTTPAdapter) pollCloudBuild(ctx context.Context, proj, buildID, op string, allowExitTwo bool) (cloudBuildBuild, error) {
	pollPath, err := resolveConfiguredEndpoint(a.cfg.Endpoints, constants.ExtEndpointKeyGCPCloudBuildGet, proj, buildID)
	if err != nil {
		return cloudBuildBuild{}, err
	}
	for attempt := 0; attempt < 5; attempt++ {
		var b cloudBuildBuild
		if err := callControlPlaneTypedJSON(ctx, a, a.cfg.CIRunnerBaseURL, gcpTypedSpec[struct{}, cloudBuildBuild]{
			integrationID: ciRunnerIntegrationID, op: op + "_poll", method: http.MethodGet,
			fullURL: pollPath, dest: &b, saRole: constants.RoleSAProjectFactory,
		}); err != nil {
			return cloudBuildBuild{}, err
		}
		if isTerminalBuild(b.Status) {
			return validateBuildTerminal(b, allowExitTwo)
		}
	}
	return cloudBuildBuild{}, errors.NewDownstreamUnavailableError("cloud build polling deadline exceeded: " + buildID)
}

func normalizeBuildFromOp(op cloudBuildOpResp) cloudBuildBuild {
	b := op.Metadata.Build
	if b.ID == "" {
		b.ID = op.ID
	}
	if b.Status == "" {
		b.Status = op.Status
	}
	if b.ExitCode == 0 {
		b.ExitCode = op.ExitCode
	}
	if len(b.Findings) == 0 {
		b.Findings = op.Findings
	}
	if b.PlanHash == "" {
		b.PlanHash = op.PlanHash
	}
	if b.PlanJSON == "" {
		b.PlanJSON = op.PlanJSON
	}
	return b
}

func isTerminalBuild(status string) bool {
	switch status {
	case "SUCCESS", "FAILURE", "INTERNAL_ERROR", "TIMEOUT", "CANCELLED":
		return true
	}
	return false
}

func validateBuildTerminal(b cloudBuildBuild, allowExitTwo bool) (cloudBuildBuild, error) {
	if b.Status == "SUCCESS" || (allowExitTwo && b.ExitCode == 2) {
		return b, nil
	}
	return cloudBuildBuild{}, errors.NewDownstreamUnavailableError("cloud build failed: " + b.Status)
}

func (a *ControlPlaneHTTPAdapter) syncMeshPolicyForFlow(ctx context.Context, flow contracts.CrossEnvFlow, revoke bool) error {
	if a.k8s != nil && a.k8s.Clientset() != nil {
		ns := flow.TargetEnv
		name := "flow-" + flow.ID
		policies := a.k8s.Clientset().NetworkingV1().NetworkPolicies(ns)
		if err := instrument.ClientSpan(ctx, contracts.SpanMeshPolicySync, func(ctx context.Context) error {
			if !revoke {
				return instrument.FromExternal(upsertFlowNetworkPolicy(ctx, policies, flow, name))
			}
			if err := policies.Delete(ctx, name, metav1.DeleteOptions{}); err != nil && !k8serrors.IsNotFound(err) {
				return instrument.FromExternal(err)
			}
			return nil
		}); err != nil {
			return err
		}
	}
	if a.argo != nil {
		return instrument.ClientSpan(ctx, contracts.SpanMeshArgoSync, func(ctx context.Context) error {
			_, err := a.argo.TriggerSync(ctx, "mesh-"+flow.TargetEnv, "HEAD", false, false)
			return instrument.FromExternal(err)
		})
	}
	return nil
}

func upsertFlowNetworkPolicy(ctx context.Context, policies interface {
	Create(context.Context, *networkingv1.NetworkPolicy, metav1.CreateOptions) (*networkingv1.NetworkPolicy, error)
	Update(context.Context, *networkingv1.NetworkPolicy, metav1.UpdateOptions) (*networkingv1.NetworkPolicy, error)
}, flow contracts.CrossEnvFlow, name string) error {
	np := &networkingv1.NetworkPolicy{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: flow.TargetEnv, Labels: map[string]string{"flow-id": flow.ID}},
		Spec: networkingv1.NetworkPolicySpec{
			PolicyTypes: []networkingv1.PolicyType{networkingv1.PolicyTypeIngress},
			Ingress: []networkingv1.NetworkPolicyIngressRule{{
				From: []networkingv1.NetworkPolicyPeer{{
					NamespaceSelector: &metav1.LabelSelector{MatchLabels: map[string]string{"env-uid": flow.SourceEnv}},
				}},
			}},
		},
	}
	if _, err := policies.Create(ctx, np, metav1.CreateOptions{}); err != nil {
		if k8serrors.IsAlreadyExists(err) {
			_, uErr := policies.Update(ctx, np, metav1.UpdateOptions{})
			return uErr
		}
		return err
	}
	return nil
}

func (a *ControlPlaneHTTPAdapter) removeConditionalIAMBinding(ctx context.Context, projectID, member, role string) error {
	for attempt := 0; attempt < 3; attempt++ {
		err := a.tryRemoveIAMOnce(ctx, projectID, member, role)
		if err == nil {
			return nil
		}
		if !strings.Contains(err.Error(), "409") {
			return err
		}
	}
	return errors.NewConflictError("removeIamBinding etag conflict persisted after 3 attempts")
}

func (a *ControlPlaneHTTPAdapter) tryRemoveIAMOnce(ctx context.Context, projectID, member, role string) error {
	getPath, setPath, err := a.resolveIAMPolicyPaths(projectID)
	if err != nil {
		return err
	}
	var iamReq iamGetPolicyReq
	iamReq.Options.RequestedPolicyVersion = 3
	var policy iamConditionalPolicyPayload
	if err := callControlPlaneTypedJSON(ctx, a, a.cfg.ResourceManagerBaseURL, gcpTypedSpec[iamGetPolicyReq, iamConditionalPolicyPayload]{
		integrationID: iamSTSIntegrationID, op: "get_iam_policy_revoke", method: http.MethodPost,
		fullURL: getPath, reqBody: &iamReq, dest: &policy, saRole: constants.RoleSAIAMBinder,
	}); err != nil {
		return err
	}
	policy.Version = 3
	policy.Bindings = filterRemovedBindings(policy.Bindings, member, role)
	return a.writeConditionalIAMPolicy(ctx, "set_iam_policy_revoke", setPath, policy)
}

func filterRemovedBindings(bindings []iamConditionalBinding, member, role string) []iamConditionalBinding {
	kept := make([]iamConditionalBinding, 0, len(bindings))
	for _, b := range bindings {
		if b.Role == role && b.Condition != nil && len(b.Members) == 1 && b.Members[0] == member {
			continue
		}
		kept = append(kept, b)
	}
	return kept
}

func (a *ControlPlaneHTTPAdapter) PublishAlertEvent(ctx context.Context, ev contracts.OutboxEvent) error {
	outboxPath, err := resolveConfiguredEndpoint(a.cfg.Endpoints, constants.ExtEndpointKeyOutboxEventsPublish)
	if err != nil {
		return err
	}
	return callControlPlaneTypedJSON(ctx, a, a.cfg.CIRunnerBaseURL, gcpTypedSpec[contracts.OutboxEvent, struct{}]{
		integrationID: ciRunnerIntegrationID, op: "publish_outbox_event", method: http.MethodPost,
		fullURL: outboxPath, reqBody: &ev, saRole: constants.RoleSALogging,
	})
}

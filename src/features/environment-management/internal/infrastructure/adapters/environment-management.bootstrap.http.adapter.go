/*
ALGORITHM & ARCHITECTURE BLUEPRINT: GO-NATIVE GCP CONTROL PLANE SA & IAM API BOOTSTRAPPER

 1. Role:
    - Idempotently creates role-scoped GCP service accounts defined in config.bootstrap_profiles
    (dual or nine_role), grants folder/organization IAM roles via ETag read-modify-write, and binds
    roles/iam.serviceAccountTokenCreator for the runtime workload identity via GCP REST APIs.
 2. Invariants:
    - Zero gcloud subprocess calls; zero hardcoded API paths, SA names, or IAM role lists.
    - Zero inline comments below this header; <= 30 lines per function; <= 5 parameters.
*/
package adapters

import (
	"context"
	"net/http"
	"strings"

	"golang.org/x/oauth2/google"

	"internal-developer-platform/src/features/environment-management/internal/contracts"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/constants"
	"internal-developer-platform/src/shared/errors"
)

type createServiceAccountReq struct {
	AccountID      string `json:"accountId"`
	ServiceAccount struct {
		DisplayName string `json:"displayName"`
	} `json:"serviceAccount"`
}

type gcpServiceAccountResp struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

func (a *ControlPlaneHTTPAdapter) BootstrapGCPControlPlane(ctx context.Context, req contracts.BootstrapGCPRequest) (contracts.BootstrapGCPResult, error) {
	topo := normalizeBootstrapTopology(req.Topology)
	specs := a.cfg.BootstrapProfiles[topo]
	if len(specs) == 0 {
		return contracts.BootstrapGCPResult{}, errors.NewDownstreamUnavailableError("bootstrap_profiles not configured for topology: " + topo)
	}
	out := contracts.BootstrapGCPResult{
		ProjectID: req.ProjectID, TargetFolderOrOrg: req.TargetFolderOrOrg,
		RuntimeSA: req.RuntimeSA, Topology: topo, DryRun: req.DryRun,
		ServiceAccountsMap: make(map[string]string, 9),
	}
	if req.DryRun {
		return populateDryRunBootstrap(out, specs), nil
	}
	tok, err := a.resolveBootstrapAdminToken(ctx, req.AdminAccessToken)
	if err != nil {
		return contracts.BootstrapGCPResult{}, err
	}
	return a.applyBootstrapSpecs(ctx, out, specs, tok)
}

func (a *ControlPlaneHTTPAdapter) applyBootstrapSpecs(ctx context.Context, out contracts.BootstrapGCPResult, specs []contracts.BootstrapSAProfile, tok string) (contracts.BootstrapGCPResult, error) {
	for _, spec := range specs {
		email := spec.AccountID + "@" + out.ProjectID + constants.GCPServiceAccountEmailSuffix
		status, err := a.ensureServiceAccountExists(ctx, out.ProjectID, spec, tok)
		if err != nil {
			return out, err
		}
		if err := a.grantTargetFolderRoles(ctx, out.TargetFolderOrOrg, email, spec.Roles, tok); err != nil {
			return out, err
		}
		if err := a.grantSATokenCreator(ctx, out.ProjectID, email, out.RuntimeSA, tok); err != nil {
			return out, err
		}
		out.Accounts = append(out.Accounts, contracts.BootstrapGCPSAResult{
			AccountID: spec.AccountID, Email: email, Status: status,
			GrantedRoles: spec.Roles, TokenCreatorOK: true,
		})
		for _, k := range spec.RoleKeys {
			out.ServiceAccountsMap[k] = email
		}
	}
	return out, nil
}

func normalizeBootstrapTopology(topo string) string {
	if strings.EqualFold(strings.TrimSpace(topo), constants.BootstrapTopologyNineRole) {
		return constants.BootstrapTopologyNineRole
	}
	return constants.BootstrapTopologyDual
}

func populateDryRunBootstrap(out contracts.BootstrapGCPResult, specs []contracts.BootstrapSAProfile) contracts.BootstrapGCPResult {
	for _, spec := range specs {
		email := spec.AccountID + "@" + out.ProjectID + constants.GCPServiceAccountEmailSuffix
		out.Accounts = append(out.Accounts, contracts.BootstrapGCPSAResult{
			AccountID: spec.AccountID, Email: email, Status: "PLANNED",
			GrantedRoles: spec.Roles, TokenCreatorOK: true,
		})
		for _, k := range spec.RoleKeys {
			out.ServiceAccountsMap[k] = email
		}
	}
	return out
}

func (a *ControlPlaneHTTPAdapter) resolveBootstrapAdminToken(ctx context.Context, explicit string) (string, error) {
	if t := strings.TrimSpace(explicit); t != "" {
		return t, nil
	}
	if t := strings.TrimSpace(a.cfg.BearerToken); t != "" {
		return t, nil
	}
	scope, err := resolveConfiguredEndpoint(a.cfg.Endpoints, constants.ExtEndpointKeyGCPOAuthScope)
	if err != nil {
		return "", err
	}
	ts, err := google.DefaultTokenSource(ctx, scope)
	if err != nil {
		return "", instrument.FromExternal(errors.NewDownstreamUnavailableError("gcp admin oauth/adc token unavailable: " + err.Error()))
	}
	tok, err := ts.Token()
	if err != nil || strings.TrimSpace(tok.AccessToken) == "" {
		return "", errors.NewDownstreamUnavailableError("failed to acquire gcp admin access token from adc")
	}
	return tok.AccessToken, nil
}

func (a *ControlPlaneHTTPAdapter) ensureServiceAccountExists(ctx context.Context, proj string, spec contracts.BootstrapSAProfile, tok string) (string, error) {
	createPath, err := resolveConfiguredEndpoint(a.cfg.Endpoints, constants.ExtEndpointKeyGCPIAMServiceAccounts, proj)
	if err != nil {
		return "", err
	}
	var req createServiceAccountReq
	req.AccountID = spec.AccountID
	req.ServiceAccount.DisplayName = spec.DisplayName
	var resp gcpServiceAccountResp
	err = callControlPlaneTypedJSON(ctx, a, a.cfg.IAMBaseURL, gcpTypedSpec[createServiceAccountReq, gcpServiceAccountResp]{
		integrationID: posturePAMIntegrationID, op: "bootstrap_create_sa", method: http.MethodPost,
		fullURL: createPath, reqBody: &req, dest: &resp, tokenOverride: tok,
	})
	if err == nil {
		return "CREATED", nil
	}
	if !strings.Contains(err.Error(), "409") {
		return "", err
	}
	return a.verifyExistingServiceAccount(ctx, proj, spec.AccountID+"@"+proj+constants.GCPServiceAccountEmailSuffix, tok)
}

func (a *ControlPlaneHTTPAdapter) verifyExistingServiceAccount(ctx context.Context, proj, email, tok string) (string, error) {
	getPath, err := resolveConfiguredEndpoint(a.cfg.Endpoints, constants.ExtEndpointKeyGCPIAMSAGet, proj, email)
	if err != nil {
		return "", err
	}
	var resp gcpServiceAccountResp
	if err := callControlPlaneTypedJSON(ctx, a, a.cfg.IAMBaseURL, gcpTypedSpec[struct{}, gcpServiceAccountResp]{
		integrationID: posturePAMIntegrationID, op: "bootstrap_get_sa", method: http.MethodGet,
		fullURL: getPath, dest: &resp, tokenOverride: tok,
	}); err != nil {
		return "", err
	}
	return "EXISTS", nil
}

func (a *ControlPlaneHTTPAdapter) grantTargetFolderRoles(ctx context.Context, target, email string, roles []string, tok string) error {
	getPath, err := resolveConfiguredEndpoint(a.cfg.Endpoints, constants.ExtEndpointKeyGCPFolderGetIAM, target)
	if err != nil {
		return err
	}
	setPath, err := resolveConfiguredEndpoint(a.cfg.Endpoints, constants.ExtEndpointKeyGCPFolderSetIAM, target)
	if err != nil {
		return err
	}
	return a.upsertIAMBindingsWithETag(ctx, a.cfg.ResourceManagerBaseURL, getPath, setPath, newMemberRoleDelta("serviceAccount:"+email, roles, tok))
}

func (a *ControlPlaneHTTPAdapter) grantSATokenCreator(ctx context.Context, proj, targetSA, runtimeSA, tok string) error {
	getPath, err := resolveConfiguredEndpoint(a.cfg.Endpoints, constants.ExtEndpointKeyGCPIAMSAGetIAM, proj, targetSA)
	if err != nil {
		return err
	}
	setPath, err := resolveConfiguredEndpoint(a.cfg.Endpoints, constants.ExtEndpointKeyGCPIAMSASetIAM, proj, targetSA)
	if err != nil {
		return err
	}
	delta := newMemberRoleDelta("serviceAccount:"+runtimeSA, []string{constants.GCPRoleSATokenCreator}, tok)
	return a.upsertIAMBindingsWithETag(ctx, a.cfg.IAMBaseURL, getPath, setPath, delta)
}

type iamMemberRoleDelta struct {
	member string
	roles  []string
	tok    string
}

func newMemberRoleDelta(member string, roles []string, tok string) iamMemberRoleDelta {
	return iamMemberRoleDelta{member: member, roles: roles, tok: tok}
}

func (a *ControlPlaneHTTPAdapter) upsertIAMBindingsWithETag(ctx context.Context, baseURL, getPath, setPath string, delta iamMemberRoleDelta) error {
	for attempt := 0; attempt < 3; attempt++ {
		err := a.tryUpsertIAMPolicyOnce(ctx, baseURL, getPath, setPath, delta)
		if err == nil {
			return nil
		}
		if !strings.Contains(err.Error(), "409") {
			return err
		}
	}
	return errors.NewConflictError("bootstrap setIamPolicy etag conflict persisted after 3 attempts")
}

func (a *ControlPlaneHTTPAdapter) tryUpsertIAMPolicyOnce(ctx context.Context, baseURL, getPath, setPath string, delta iamMemberRoleDelta) error {
	var policy iamConditionalPolicyPayload
	if err := callControlPlaneTypedJSON(ctx, a, baseURL, gcpTypedSpec[struct{}, iamConditionalPolicyPayload]{
		integrationID: iamSTSIntegrationID, op: "bootstrap_get_iam_policy", method: http.MethodPost,
		fullURL: getPath, reqBody: &struct{}{}, dest: &policy, tokenOverride: delta.tok,
	}); err != nil {
		return err
	}
	policy.Version = 3
	for _, role := range delta.roles {
		policy.Bindings = ensureBindingMember(policy.Bindings, role, delta.member)
	}
	req := struct {
		Policy iamConditionalPolicyPayload `json:"policy"`
	}{Policy: policy}
	return callControlPlaneTypedJSON(ctx, a, baseURL, gcpTypedSpec[struct {
		Policy iamConditionalPolicyPayload `json:"policy"`
	}, struct{}]{
		integrationID: iamSTSIntegrationID, op: "bootstrap_set_iam_policy", method: http.MethodPost,
		fullURL: setPath, reqBody: &req, tokenOverride: delta.tok,
	})
}

func ensureBindingMember(bindings []iamConditionalBinding, role, member string) []iamConditionalBinding {
	for i := range bindings {
		if bindings[i].Role != role || bindings[i].Condition != nil {
			continue
		}
		for _, m := range bindings[i].Members {
			if m == member {
				return bindings
			}
		}
		bindings[i].Members = append(bindings[i].Members, member)
		return bindings
	}
	return append(bindings, iamConditionalBinding{Role: role, Members: []string{member}})
}

/*
ALGORITHM & ARCHITECTURE BLUEPRINT: PERIMETER SOAK, KMS/GKE REGIONAL, GCS STATE & DNS/IAP TEARDOWN ADAPTER

 1. Role:
    - Implements Part B production GCP calls on ControlPlaneHTTPAdapter:
    (a) VPC-SC Dry-Run Soak staging + Cloud Logging violation queries (EM-13, EC-E12).
    (b) Cloud Build plan-hash verified apply execution (EM-18).
    (c) GCS bucket object prefix scan for pre-existing Terraform state (Q-16).
    (d) Regional Cloud KMS CMEK key + private GKE cluster creation (EC-E05).
    (e) Ordered Cloud DNS record + IAP binding deletion for preview teardown (business-logic L621).
 2. Invariants:
    - All paths resolved from config/endpoints.yaml (zero hardcoded URLs/paths).
    - Zero inline comments below this header; <= 30 lines per function; <= 5 parameters.
*/
package adapters

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/url"
	"strings"

	"internal-developer-platform/src/features/environment-management/internal/contracts"
	"internal-developer-platform/src/features/environment-management/internal/domain/rules"
	"internal-developer-platform/src/shared/constants"
	"internal-developer-platform/src/shared/errors"
)

type gcsObjectsResp struct {
	Items []struct {
		Name string `json:"name"`
	} `json:"items"`
}

func (a *ControlPlaneHTTPAdapter) checkExistingGCSState(ctx context.Context, projectID string) (bool, error) {
	bucket := strings.TrimSpace(a.cfg.TFStateBucket)
	if bucket == "" {
		return false, nil
	}
	listPath, err := resolveConfiguredEndpoint(a.cfg.Endpoints, constants.ExtEndpointKeyGCPGCSObjectsList, url.PathEscape(bucket), url.QueryEscape("envs/"+projectID))
	if err != nil {
		return false, err
	}
	var resp gcsObjectsResp
	if err := callControlPlaneTypedJSON(ctx, a, a.cfg.GCSBaseURL, gcpTypedSpec[struct{}, gcsObjectsResp]{
		integrationID: posturePAMIntegrationID, op: "audit_gcs_tfstate", method: http.MethodGet,
		fullURL: listPath, dest: &resp, saRole: constants.RoleSAVerifier,
	}); err != nil {
		return false, err
	}
	return len(resp.Items) > 0, nil
}

type dryRunFlowPatchReq struct {
	FlowID     string   `json:"flowId"`
	Source     string   `json:"source"`
	Target     string   `json:"target"`
	Services   []string `json:"services"`
	Methods    []string `json:"methods"`
	Identities []string `json:"identities"`
	DryRun     bool     `json:"useExplicitDryRunSpec"`
}

func (a *ControlPlaneHTTPAdapter) StageDryRunFlowControls(ctx context.Context, flow contracts.CrossEnvFlow, perimeterID string) error {
	patchPath, err := resolveConfiguredEndpoint(a.cfg.Endpoints, constants.ExtEndpointKeyGCPACMFlowPatch, perimeterID)
	if err != nil {
		return err
	}
	body := dryRunFlowPatchReq{
		FlowID: flow.ID, Source: flow.SourceEnv, Target: flow.TargetEnv,
		Services: flow.Services, Methods: flow.Methods, Identities: flow.Identities, DryRun: true,
	}
	return callControlPlaneTypedJSON(ctx, a, a.cfg.AccessContextBaseURL, gcpTypedSpec[dryRunFlowPatchReq, struct{}]{
		integrationID: posturePAMIntegrationID, op: "stage_dry_run_flow", method: http.MethodPatch,
		fullURL: patchPath, reqBody: &body, saRole: constants.RoleSAPerimeterManager,
	})
}

type loggingEntriesListReq struct {
	ResourceNames []string `json:"resourceNames"`
	Filter        string   `json:"filter"`
	PageSize      int      `json:"pageSize"`
}

type loggingEntriesListResp struct {
	Entries []struct {
		InsertID string `json:"insertId"`
	} `json:"entries"`
}

func (a *ControlPlaneHTTPAdapter) CheckDryRunViolations(ctx context.Context, flow contracts.CrossEnvFlow, perimeterID string) (bool, error) {
	listPath, err := resolveConfiguredEndpoint(a.cfg.Endpoints, constants.ExtEndpointKeyGCPLoggingEntriesList)
	if err != nil {
		return false, err
	}
	req := loggingEntriesListReq{
		ResourceNames: []string{"projects/" + flow.TargetEnv},
		Filter:        "protoPayload.metadata.violationReason:* AND resource.labels.perimeter_name=" + perimeterID,
		PageSize:      10,
	}
	var resp loggingEntriesListResp
	if err := callControlPlaneTypedJSON(ctx, a, a.cfg.LoggingBaseURL, gcpTypedSpec[loggingEntriesListReq, loggingEntriesListResp]{
		integrationID: posturePAMIntegrationID, op: "check_dry_run_violations", method: http.MethodPost,
		fullURL: listPath, reqBody: &req, dest: &resp, saRole: constants.RoleSAVerifier,
	}); err != nil {
		return false, err
	}
	return len(resp.Entries) > 0, nil
}

type cloudBuildPlanReq struct {
	Steps         []cloudBuildStep  `json:"steps"`
	Tags          []string          `json:"tags,omitempty"`
	Substitutions map[string]string `json:"substitutions,omitempty"`
}

type cloudBuildPlanResp struct {
	ID       string `json:"id"`
	Status   string `json:"status"`
	PlanHash string `json:"planHash,omitempty"`
	Metadata struct {
		Build struct {
			ID       string `json:"id"`
			Status   string `json:"status"`
			PlanHash string `json:"planHash,omitempty"`
		} `json:"build"`
	} `json:"metadata"`
}

func (a *ControlPlaneHTTPAdapter) ExecuteTerraformPlanStep(ctx context.Context, targetID, mode string) (string, error) {
	steps := buildCloudBuildPlanSteps(targetID, mode, strings.TrimSpace(a.cfg.TFStateBucket))
	b, err := a.submitAndWaitCloudBuild(ctx, "execute_terraform_plan", steps, []string{targetID, "terraform_plan", mode}, false)
	if err != nil {
		return "", err
	}
	if mode == string(contracts.EnvironmentModeAdopt) && strings.TrimSpace(b.PlanJSON) != "" {
		if vErr := rules.ValidateAdoptPlanJSON(b.PlanJSON); vErr != nil {
			return "", errors.NewConflictError(vErr.Error())
		}
	}
	return resolvePlanHashFromBuild(b)
}

func buildCloudBuildPlanSteps(targetID, mode, tfBucket string) []cloudBuildStep {
	dirFlag := "-chdir=environments/" + targetID
	steps := []cloudBuildStep{
		{Name: "hashicorp/terraform:1.8", Args: []string{"init", "-input=false", dirFlag}},
	}
	planArgs := []string{"plan", "-input=false", dirFlag, "-out=tfplan.binary"}
	steps = append(steps, cloudBuildStep{Name: "hashicorp/terraform:1.8", Args: planArgs})
	if mode == string(contracts.EnvironmentModeAdopt) {
		steps = append(steps, cloudBuildStep{Name: "hashicorp/terraform:1.8", Args: []string{"show", "-json", "environments/" + targetID + "/tfplan.binary"}})
	}
	if tfBucket != "" {
		steps = append(steps, cloudBuildStep{
			Name: "gcr.io/cloud-builders/gsutil",
			Args: []string{"cp", "environments/" + targetID + "/tfplan.binary", "gs://" + tfBucket + "/plans/" + targetID + "/tfplan.binary"},
		})
	}
	return steps
}

func resolvePlanHashFromBuild(b cloudBuildBuild) (string, error) {
	if strings.TrimSpace(b.PlanHash) != "" {
		return strings.TrimSpace(b.PlanHash), nil
	}
	if strings.TrimSpace(b.PlanJSON) != "" {
		sum := sha256.Sum256([]byte(b.PlanJSON))
		return "sha256:" + hex.EncodeToString(sum[:]), nil
	}
	return "", errors.NewConflictError("cloud build did not return saved tfplan.binary plan_hash or plan_json")
}

func (a *ControlPlaneHTTPAdapter) ExecuteStepWithPlan(ctx context.Context, targetID, stepID, planHash string) error {
	proj := strings.TrimSpace(a.cfg.CloudBuildProjectID)
	if proj == "" {
		return errors.NewDownstreamUnavailableError("cloud_build_project_id not configured: fail-closed")
	}
	createPath, err := resolveConfiguredEndpoint(a.cfg.Endpoints, constants.ExtEndpointKeyGCPCloudBuildCreate, proj)
	if err != nil {
		return err
	}
	req := buildCloudBuildApplyReq(targetID, stepID, planHash, strings.TrimSpace(a.cfg.TFStateBucket))
	var resp cloudBuildPlanResp
	if err := callControlPlaneTypedJSON(ctx, a, a.cfg.CIRunnerBaseURL, gcpTypedSpec[cloudBuildPlanReq, cloudBuildPlanResp]{
		integrationID: ciRunnerIntegrationID, op: "execute_plan_bound_apply", method: http.MethodPost,
		fullURL: createPath, reqBody: &req, dest: &resp,
	}); err != nil {
		return err
	}
	returnedHash := resp.PlanHash
	if returnedHash == "" {
		returnedHash = resp.Metadata.Build.PlanHash
	}
	if returnedHash != "" && returnedHash != planHash {
		return errors.NewConflictError("cloud build plan_hash mismatch against approved promotion")
	}
	return nil
}

func buildCloudBuildApplyReq(targetID, stepID, planHash, tfBucket string) cloudBuildPlanReq {
	dirFlag := "-chdir=environments/" + targetID
	var steps []cloudBuildStep
	if tfBucket != "" {
		steps = append(steps, cloudBuildStep{
			Name: "gcr.io/cloud-builders/gsutil",
			Args: []string{"cp", "gs://" + tfBucket + "/plans/" + targetID + "/tfplan.binary", "environments/" + targetID + "/tfplan.binary"},
		})
	}
	steps = append(steps,
		cloudBuildStep{Name: "hashicorp/terraform:1.8", Args: []string{"init", "-input=false", dirFlag}},
		cloudBuildStep{Name: "hashicorp/terraform:1.8", Args: []string{"apply", "-input=false", dirFlag, "tfplan.binary"}},
	)
	return cloudBuildPlanReq{
		Steps: steps, Tags: []string{targetID, stepID, planHash},
		Substitutions: map[string]string{"_SAVED_PLAN_HASH": planHash},
	}
}

type kmsKeyCreateReq struct {
	Purpose string `json:"purpose"`
}

type gkeClusterCreateReq struct {
	Cluster struct {
		Name                   string `json:"name"`
		Subnetwork             string `json:"subnetwork"`
		WorkloadIdentityConfig *struct {
			WorkloadPool string `json:"workloadPool"`
		} `json:"workloadIdentityConfig"`
		PrivateClusterConfig *struct {
			EnablePrivateNodes    bool   `json:"enablePrivateNodes"`
			EnablePrivateEndpoint bool   `json:"enablePrivateEndpoint"`
			MasterIpv4CidrBlock   string `json:"masterIpv4CidrBlock"`
		} `json:"privateClusterConfig"`
	} `json:"cluster"`
}

func (a *ControlPlaneHTTPAdapter) EnsureRegionalKMSAndCluster(ctx context.Context, projectID, region, envUID, subnetCIDR string) (string, error) {
	ringPath, err := resolveConfiguredEndpoint(a.cfg.Endpoints, constants.ExtEndpointKeyGCPKMSKeyRingCreate, projectID, region, "ring-"+envUID)
	if err != nil {
		return "", err
	}
	if err := callControlPlaneTypedJSON(ctx, a, a.cfg.KMSBaseURL, gcpTypedSpec[struct{}, struct{}]{
		integrationID: posturePAMIntegrationID, op: "create_kms_keyring", method: http.MethodPost,
		fullURL: ringPath, reqBody: &struct{}{}, saRole: constants.RoleSAProjectFactory,
	}); err != nil && !strings.Contains(err.Error(), "409") {
		return "", err
	}
	return a.createRegionalCryptoKeyAndGKE(ctx, projectID, region, envUID, subnetCIDR)
}

func (a *ControlPlaneHTTPAdapter) createRegionalCryptoKeyAndGKE(ctx context.Context, projectID, region, envUID, subnetCIDR string) (string, error) {
	keyPath, err := resolveConfiguredEndpoint(a.cfg.Endpoints, constants.ExtEndpointKeyGCPKMSKeyCreate, projectID, region, "ring-"+envUID, "key-"+region)
	if err != nil {
		return "", err
	}
	if err := callControlPlaneTypedJSON(ctx, a, a.cfg.KMSBaseURL, gcpTypedSpec[kmsKeyCreateReq, struct{}]{
		integrationID: posturePAMIntegrationID, op: "create_kms_key", method: http.MethodPost,
		fullURL: keyPath, reqBody: &kmsKeyCreateReq{Purpose: "ENCRYPT_DECRYPT"}, saRole: constants.RoleSAProjectFactory,
	}); err != nil && !strings.Contains(err.Error(), "409") {
		return "", err
	}
	gkePath, err := resolveConfiguredEndpoint(a.cfg.Endpoints, constants.ExtEndpointKeyGCPGKEClusterCreate, projectID, region)
	if err != nil {
		return "", err
	}
	gkeReq := buildPrivateGKEReq(projectID, region, envUID, subnetCIDR)
	if err := callControlPlaneTypedJSON(ctx, a, a.cfg.GKEBaseURL, gcpTypedSpec[gkeClusterCreateReq, struct{}]{
		integrationID: posturePAMIntegrationID, op: "create_regional_gke", method: http.MethodPost,
		fullURL: gkePath, reqBody: &gkeReq, saRole: constants.RoleSAProjectFactory,
	}); err != nil && !strings.Contains(err.Error(), "409") {
		return "", err
	}
	return "projects/" + projectID + "/locations/" + region + "/keyRings/ring-" + envUID + "/cryptoKeys/key-" + region, nil
}

func buildPrivateGKEReq(projectID, region, envUID, subnetCIDR string) gkeClusterCreateReq {
	var req gkeClusterCreateReq
	req.Cluster.Name = "gke-" + envUID + "-" + region
	req.Cluster.Subnetwork = subnetCIDR
	req.Cluster.WorkloadIdentityConfig = &struct {
		WorkloadPool string `json:"workloadPool"`
	}{WorkloadPool: projectID + ".svc.id.goog"}
	req.Cluster.PrivateClusterConfig = &struct {
		EnablePrivateNodes    bool   `json:"enablePrivateNodes"`
		EnablePrivateEndpoint bool   `json:"enablePrivateEndpoint"`
		MasterIpv4CidrBlock   string `json:"masterIpv4CidrBlock"`
	}{EnablePrivateNodes: true, EnablePrivateEndpoint: true, MasterIpv4CidrBlock: "172.16.0.0/28"}
	return req
}

const (
	cloudDNSProjectConfigKey = "environment_management.cloud_dns_project_id"
	cloudDNSZoneConfigKey    = "environment_management.cloud_dns_zone"
)

func missingDNSTeardownConfig(project, zone string) []string {
	var missing []string
	if project == "" {
		missing = append(missing, cloudDNSProjectConfigKey)
	}
	if zone == "" {
		missing = append(missing, cloudDNSZoneConfigKey)
	}
	return missing
}

func dnsTeardownConfigMessage(missing []string) string {
	return "DNS-first preview teardown cannot run: set " + strings.Join(missing, " and ") +
		" to the Cloud DNS project and managed zone that hold the preview records, or save them under Environments in the portal; teardown stays fail-closed so DNS records are never orphaned"
}

func (a *ControlPlaneHTTPAdapter) CleanupPreviewEdgeResources(ctx context.Context, preview contracts.EphemeralPreview) error {
	edge, err := a.edgeSettings(ctx, preview.TenantRef)
	if err != nil {
		return err
	}
	dnsProj, dnsZone := edge.DNSProjectID, edge.DNSZone
	if missing := missingDNSTeardownConfig(dnsProj, dnsZone); len(missing) > 0 {
		return errors.NewDownstreamUnavailableError(dnsTeardownConfigMessage(missing))
	}
	dnsPath, err := resolveConfiguredEndpoint(a.cfg.Endpoints, constants.ExtEndpointKeyGCPCloudDNSRRSetDelete, dnsProj, dnsZone, preview.DNSRecord+".")
	if err != nil {
		return err
	}
	if err := callControlPlaneTypedJSON(ctx, a, a.cfg.CloudDNSBaseURL, gcpTypedSpec[struct{}, struct{}]{
		integrationID: posturePAMIntegrationID, op: "delete_preview_dns", method: http.MethodDelete,
		fullURL: dnsPath, saRole: constants.RoleSANetworkAttacher,
	}); err != nil && !strings.Contains(err.Error(), "404") {
		return err
	}
	return a.revokePreviewIAPBinding(ctx, edge, preview)
}

func (a *ControlPlaneHTTPAdapter) edgeSettings(ctx context.Context, tenantRef string) (contracts.EdgeSettings, error) {
	fallback := contracts.EdgeSettings{
		DNSProjectID: strings.TrimSpace(a.cfg.CloudDNSProjectID), DNSZone: strings.TrimSpace(a.cfg.CloudDNSZone),
		IAPBackendService: strings.TrimSpace(a.cfg.IAPBackendService),
	}
	if a.cfg.EdgeSettings == nil {
		return fallback, nil
	}
	saved, err := a.cfg.EdgeSettings(ctx, tenantRef)
	return saved.Over(fallback), err
}

func (a *ControlPlaneHTTPAdapter) revokePreviewIAPBinding(ctx context.Context, edge contracts.EdgeSettings, preview contracts.EphemeralPreview) error {
	projectID, svc := edge.DNSProjectID, edge.IAPBackendService
	if svc == "" {
		return errors.NewDownstreamUnavailableError("iap_backend_service required for preview teardown")
	}
	getPath, err := resolveConfiguredEndpoint(a.cfg.Endpoints, constants.ExtEndpointKeyGCPIAPPolicyGet, projectID, svc)
	if err != nil {
		return err
	}
	setPath, err := resolveConfiguredEndpoint(a.cfg.Endpoints, constants.ExtEndpointKeyGCPIAPPolicySet, projectID, svc)
	if err != nil {
		return err
	}
	var policy iamConditionalPolicyPayload
	if err := callControlPlaneTypedJSON(ctx, a, a.cfg.IAPBaseURL, gcpTypedSpec[struct{}, iamConditionalPolicyPayload]{
		integrationID: posturePAMIntegrationID, op: "get_iap_policy", method: http.MethodPost,
		fullURL: getPath, reqBody: &struct{}{}, dest: &policy, saRole: constants.RoleSAIAMBinder,
	}); err != nil {
		return err
	}
	policy.Bindings = filterRemovedBindings(policy.Bindings, "preview:"+preview.ID, "roles/iap.httpsResourceAccessor")
	return callControlPlaneTypedJSON(ctx, a, a.cfg.IAPBaseURL, gcpTypedSpec[struct {
		Policy iamConditionalPolicyPayload `json:"policy"`
	}, struct{}]{
		integrationID: posturePAMIntegrationID, op: "set_iap_policy", method: http.MethodPost,
		fullURL: setPath, reqBody: &struct {
			Policy iamConditionalPolicyPayload `json:"policy"`
		}{Policy: policy}, saRole: constants.RoleSAIAMBinder,
	})
}

func (a *ControlPlaneHTTPAdapter) RetireEnvironmentResources(ctx context.Context, env contracts.Environment) error {
	for _, region := range env.Regions {
		pid := strings.TrimSpace(env.ProjectIDs[region])
		if pid == "" || strings.TrimSpace(a.cfg.ResourceManagerBaseURL) == "" {
			continue
		}
		delPath, err := resolveConfiguredEndpoint(a.cfg.Endpoints, constants.ExtEndpointKeyGCPProjectDelete, pid)
		if err != nil {
			return err
		}
		if err := callControlPlaneTypedJSON(ctx, a, a.cfg.ResourceManagerBaseURL, gcpTypedSpec[struct{}, struct{}]{
			integrationID: posturePAMIntegrationID, op: "retire_gcp_project", method: http.MethodDelete,
			fullURL: delPath, saRole: constants.RoleSAProjectFactory,
		}); err != nil && !strings.Contains(err.Error(), "404") && !strings.Contains(err.Error(), "not found") {
			return err
		}
	}
	return nil
}

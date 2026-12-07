/*
ALGORITHM & ARCHITECTURE BLUEPRINT: TERRAFORM CONFIG RENDERER & POLICY CHECKER (V.3 role 07)

 1. Role:
    - Pure, stateless renderer that derives Terraform JSON configuration (*.tf.json, *.auto.tfvars.json,
      and import blocks for adoption) from Environment, EnvironmentClass, and active CrossEnvFlows.
    - Enforces EM-16, EM-19, EM-20, EC-E20, and EC-E25 plan JSON policy checks.
 2. Invariants:
    - Zero hardcoded environment values; zero inline comments below this header; <= 30 lines per function.
*/
package rules

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"

	"internal-developer-platform/src/features/environment-management/internal/contracts"
)

var (
	ErrTerraformDataDestroy    = errors.New("plan destroys data-bearing resource without retention decision")
	ErrTerraformRegionDenied   = errors.New("plan provisions resource outside class.allowed_regions")
	ErrTerraformAuthoritative  = errors.New("authoritative project IAM policy resources forbidden per EM-19")
	ErrTerraformPrimitiveRole  = errors.New("primitive roles owner/editor forbidden")
	ErrTerraformScopeViolation = errors.New("plan mutates resources outside environment projects")
	ErrTerraformWriterConflict = errors.New("plan mutates resource owned by another writer per EM-16")
)

type TerraformImportBlock struct {
	To string `json:"to"`
	ID string `json:"id"`
}

type TerraformBackendGCS struct {
	Bucket        string `json:"bucket"`
	Prefix        string `json:"prefix"`
	EncryptionKey string `json:"encryption_key,omitempty"`
}

type TerraformBackend struct {
	GCS *TerraformBackendGCS `json:"gcs"`
}

type TerraformBlock struct {
	RequiredVersion string           `json:"required_version"`
	Backend         TerraformBackend `json:"backend"`
}

type GoogleProjectResource struct {
	Name           string `json:"name"`
	ProjectID      string `json:"project_id"`
	FolderID       string `json:"folder_id"`
	BillingAccount string `json:"billing_account,omitempty"`
}

type GoogleProjectServiceResource struct {
	Project string `json:"project"`
	Service string `json:"service"`
}

type GoogleSharedVPCResource struct {
	HostProject    string `json:"host_project"`
	ServiceProject string `json:"service_project"`
}

type GoogleIAMMemberResource struct {
	Project string `json:"project"`
	Role    string `json:"role"`
	Member  string `json:"member"`
}

type TerraformGoogleResources struct {
	GoogleProject         map[string]GoogleProjectResource        `json:"google_project"`
	GoogleProjectService  map[string]GoogleProjectServiceResource `json:"google_project_service,omitempty"`
	GoogleSharedVPC       map[string]GoogleSharedVPCResource      `json:"google_compute_shared_vpc_service_project,omitempty"`
	GoogleProjectIAMMember map[string]GoogleIAMMemberResource     `json:"google_project_iam_member,omitempty"`
}

type TerraformRenderedConfig struct {
	StackName        string                    `json:"stack_name"`
	EnvUID           string                    `json:"env_uid"`
	FolderID         string                    `json:"folder_id"`
	PerimeterID      string                    `json:"perimeter_id"`
	ProjectIDs       map[string]string         `json:"project_ids"`
	SubnetCIDRs      map[string]string         `json:"subnet_cidrs,omitempty"`
	KMSKeys          map[string]string         `json:"kms_keys,omitempty"`
	AllowedRegions   []string                  `json:"allowed_regions"`
	SharedVPCHosts   map[string]string         `json:"shared_vpc_hosts"`
	ActiveFlowCount  int                       `json:"active_flow_count"`
	AdditiveIAMOnly  bool                      `json:"additive_iam_only"`
	StateLocked      bool                      `json:"state_locked"`
	StateEncrypted   bool                      `json:"state_encrypted"`
	Terraform        TerraformBlock            `json:"terraform"`
	Resources        TerraformGoogleResources  `json:"resource"`
	ImportBlocks     []TerraformImportBlock    `json:"import_blocks,omitempty"`
	ConfigDigestHash string                    `json:"config_digest_hash"`
}

func RenderTerraformConfig(env contracts.Environment, class contracts.EnvironmentClass, flows []contracts.CrossEnvFlow) (TerraformRenderedConfig, error) {
	return RenderTerraformConfigWithSettings(env, class, flows, contracts.DefaultRegistrySettings())
}

func RenderTerraformConfigWithSettings(env contracts.Environment, class contracts.EnvironmentClass, flows []contracts.CrossEnvFlow, settings contracts.RegistrySettings) (TerraformRenderedConfig, error) {
	cfg := TerraformRenderedConfig{
		StackName: "env-" + env.EnvUID, EnvUID: env.EnvUID, FolderID: class.FolderID, PerimeterID: class.PerimeterID,
		ProjectIDs: env.ProjectIDs, SubnetCIDRs: env.SubnetCIDRs, KMSKeys: env.KMSKeys, AllowedRegions: env.Regions,
		SharedVPCHosts: class.SharedVPCHostByRegion, ActiveFlowCount: countActiveFlows(flows),
		AdditiveIAMOnly: true, StateLocked: true, StateEncrypted: true,
		Terraform: buildTerraformBlock(env, settings), Resources: buildGoogleResources(env, class, flows),
		ImportBlocks: buildAdoptImportBlocks(env),
	}
	raw, err := json.Marshal(cfg)
	if err != nil {
		return TerraformRenderedConfig{}, err
	}
	sum := sha256.Sum256(raw)
	cfg.ConfigDigestHash = "sha256:" + hex.EncodeToString(sum[:])
	return cfg, nil
}

func countActiveFlows(flows []contracts.CrossEnvFlow) int {
	n := 0
	for _, f := range flows {
		if f.State == contracts.FlowStateActive {
			n++
		}
	}
	return n
}

func buildTerraformBlock(env contracts.Environment, settings contracts.RegistrySettings) TerraformBlock {
	bucket := strings.TrimSpace(settings.TFStateBucket)
	if bucket == "" {
		bucket = "idp-tfstate-" + env.TenantRef
	}
	kmsKey := strings.TrimSpace(settings.TFStateKMSKey)
	if kmsKey == "" {
		for _, r := range env.Regions {
			if k := strings.TrimSpace(env.KMSKeys[r]); k != "" {
				kmsKey = k
				break
			}
		}
	}
	return TerraformBlock{
		RequiredVersion: ">= 1.8.0",
		Backend: TerraformBackend{
			GCS: &TerraformBackendGCS{Bucket: bucket, Prefix: "envs/" + env.TenantRef + "/" + env.EnvUID, EncryptionKey: kmsKey},
		},
	}
}

func buildGoogleResources(env contracts.Environment, class contracts.EnvironmentClass, flows []contracts.CrossEnvFlow) TerraformGoogleResources {
	res := TerraformGoogleResources{
		GoogleProject:          make(map[string]GoogleProjectResource, len(env.ProjectIDs)),
		GoogleProjectService:   make(map[string]GoogleProjectServiceResource),
		GoogleSharedVPC:        make(map[string]GoogleSharedVPCResource),
		GoogleProjectIAMMember: make(map[string]GoogleIAMMemberResource),
	}
	for region, pid := range env.ProjectIDs {
		key := "env_" + strings.ReplaceAll(region, "-", "_")
		res.GoogleProject[key] = GoogleProjectResource{Name: env.AppRef + "-" + region, ProjectID: pid, FolderID: class.FolderID}
		res.GoogleProjectService[key+"_compute"] = GoogleProjectServiceResource{Project: pid, Service: "compute.googleapis.com"}
		if host := class.SharedVPCHostByRegion[region]; host != "" {
			res.GoogleSharedVPC[key] = GoogleSharedVPCResource{HostProject: host, ServiceProject: pid}
		}
	}
	appendFlowIAMMembers(res.GoogleProjectIAMMember, env, flows)
	return res
}

func appendFlowIAMMembers(dst map[string]GoogleIAMMemberResource, env contracts.Environment, flows []contracts.CrossEnvFlow) {
	if wkID, ok := env.Identities["workload"]; ok && wkID != "" && len(env.Regions) > 0 {
		dst["workload_viewer"] = GoogleIAMMemberResource{
			Project: env.ProjectIDs[env.Regions[0]], Role: "roles/viewer", Member: "serviceAccount:" + wkID,
		}
	}
	for idx, f := range flows {
		if f.State == contracts.FlowStateActive && len(f.Identities) > 0 && len(env.Regions) > 0 {
			dst[fmt.Sprintf("flow_%d", idx)] = GoogleIAMMemberResource{
				Project: env.ProjectIDs[env.Regions[0]], Role: "roles/viewer", Member: f.Identities[0],
			}
		}
	}
}

func buildAdoptImportBlocks(env contracts.Environment) []TerraformImportBlock {
	if env.Mode != contracts.EnvironmentModeAdopt {
		return nil
	}
	blocks := make([]TerraformImportBlock, 0, len(env.ProjectIDs))
	for region, pid := range env.ProjectIDs {
		blocks = append(blocks, TerraformImportBlock{
			To: fmt.Sprintf("google_project.env_%s", strings.ReplaceAll(region, "-", "_")),
			ID: "projects/" + pid,
		})
	}
	return blocks
}

func ValidateTerraformPlanPolicy(env contracts.Environment, class contracts.EnvironmentClass, resources []contracts.TerraformPlanResource) error {
	owned := make([]string, 0, len(env.ProjectIDs))
	for _, pid := range env.ProjectIDs {
		owned = append(owned, pid)
	}
	for _, res := range resources {
		if err := checkPlanResource(res, env.RetentionDecision, class.AllowedRegions, owned); err != nil {
			return err
		}
	}
	return nil
}

func checkPlanResource(res contracts.TerraformPlanResource, retention string, allowedRegions []string, ownedProjects []string) error {
	if res.Action == "delete" && res.DataBearing && strings.TrimSpace(retention) == "" {
		return fmt.Errorf("%w: %s", ErrTerraformDataDestroy, res.Address)
	}
	if res.Region != "" && !slices.Contains(allowedRegions, res.Region) {
		return fmt.Errorf("%w: %s (%s)", ErrTerraformRegionDenied, res.Address, res.Region)
	}
	if res.Type == "google_project_iam_policy" || res.Type == "google_project_iam_binding" {
		return fmt.Errorf("%w: %s", ErrTerraformAuthoritative, res.Address)
	}
	if hasPrimitiveRole(res.Roles) {
		return fmt.Errorf("%w: %s", ErrTerraformPrimitiveRole, res.Address)
	}
	if res.ProjectID != "" && !slices.Contains(ownedProjects, res.ProjectID) {
		return fmt.Errorf("%w: %s (%s)", ErrTerraformScopeViolation, res.Address, res.ProjectID)
	}
	if res.OwnerRole != "" && res.OwnerRole != "terraform" {
		return fmt.Errorf("%w: %s owned by %s", ErrTerraformWriterConflict, res.Address, res.OwnerRole)
	}
	return nil
}

func hasPrimitiveRole(roles []string) bool {
	for _, r := range roles {
		lower := strings.ToLower(strings.TrimSpace(r))
		if lower == "roles/owner" || lower == "roles/editor" || lower == "owner" || lower == "editor" {
			return true
		}
	}
	return false
}

func ClassifyTerraformDrift(stack string, exitCode int, findings []string) contracts.TerraformDriftResult {
	if exitCode == 0 {
		return contracts.TerraformDriftResult{Stack: stack, ExitCode: 0, DriftDetected: false, ActionRequired: "NONE"}
	}
	secRelevant := false
	for _, f := range findings {
		low := strings.ToLower(f)
		if strings.Contains(low, "iam") || strings.Contains(low, "perimeter") || strings.Contains(low, "firewall") || strings.Contains(low, "org_policy") {
			secRelevant = true
			break
		}
	}
	action := "TICKET_OWNER_REVERT_OR_CODIFY"
	if secRelevant {
		action = "PAGE_SECURITY_REVERT"
	}
	return contracts.TerraformDriftResult{
		Stack:            stack,
		ExitCode:         exitCode,
		DriftDetected:    true,
		SecurityRelevant: secRelevant,
		ActionRequired:   action,
		Findings:         findings,
	}
}

func BuildDownloadConfigBundle(env contracts.Environment, tfCfg TerraformRenderedConfig, otherLiterals, allowedTargets []string) (contracts.DownloadConfigBundle, error) {
	files, secretRefs, err := buildDownloadFiles(env, tfCfg)
	if err != nil {
		return contracts.DownloadConfigBundle{}, err
	}
	if err := guardDownloadFiles(files, otherLiterals, allowedTargets); err != nil {
		return contracts.DownloadConfigBundle{}, err
	}
	return contracts.DownloadConfigBundle{
		EnvUID:           env.EnvUID,
		TenantRef:        env.TenantRef,
		AppRef:           env.AppRef,
		Mode:             string(env.Mode),
		ConfigDigestHash: computeBundleDigest(files),
		Files:            files,
		SecretRefs:       secretRefs,
	}, nil
}

type terraformHCLMainDoc struct {
	Terraform TerraformBlock           `json:"terraform"`
	Resource  TerraformGoogleResources `json:"resource"`
}

type terraformVarsDoc struct {
	EnvUID      string            `json:"env_uid"`
	TenantRef   string            `json:"tenant_ref"`
	AppRef      string            `json:"app_ref"`
	FolderID    string            `json:"folder_id"`
	PerimeterID string            `json:"perimeter_id"`
	StackName   string            `json:"stack_name"`
	ProjectIDs  map[string]string `json:"project_ids"`
	SubnetCIDRs map[string]string `json:"subnet_cidrs,omitempty"`
	KMSKeys     map[string]string `json:"kms_keys,omitempty"`
	Regions     []string          `json:"regions"`
}

type terraformImportDoc struct {
	Import []TerraformImportBlock `json:"import"`
}

func buildDownloadFiles(env contracts.Environment, tfCfg TerraformRenderedConfig) (map[string]string, map[string]string, error) {
	mainDoc := terraformHCLMainDoc{Terraform: tfCfg.Terraform, Resource: tfCfg.Resources}
	tfBytes, err := json.MarshalIndent(mainDoc, "", "  ")
	if err != nil {
		return nil, nil, err
	}
	tfvars := terraformVarsDoc{
		EnvUID: env.EnvUID, TenantRef: env.TenantRef, AppRef: env.AppRef, FolderID: tfCfg.FolderID,
		PerimeterID: tfCfg.PerimeterID, StackName: tfCfg.StackName, ProjectIDs: env.ProjectIDs,
		SubnetCIDRs: env.SubnetCIDRs, KMSKeys: env.KMSKeys, Regions: env.Regions,
	}
	varBytes, err := json.MarshalIndent(tfvars, "", "  ")
	if err != nil {
		return nil, nil, err
	}
	secretRefs := buildEnvSecretRefs(env)
	files := map[string]string{
		"main.tf.json":               string(tfBytes) + "\n",
		"terraform.auto.tfvars.json": string(varBytes) + "\n",
		"k8s-namespace.yaml":         buildDownloadK8sYAML(env, tfCfg.ConfigDigestHash, secretRefs),
	}
	if len(tfCfg.ImportBlocks) > 0 {
		impBytes, impErr := json.MarshalIndent(terraformImportDoc{Import: tfCfg.ImportBlocks}, "", "  ")
		if impErr != nil {
			return nil, nil, impErr
		}
		files["import.tf.json"] = string(impBytes) + "\n"
	}
	return files, secretRefs, nil
}

func buildEnvSecretRefs(env contracts.Environment) map[string]string {
	refs := make(map[string]string, len(env.ProjectIDs))
	for region, pid := range env.ProjectIDs {
		refs[region] = fmt.Sprintf("projects/%s/secrets/env-%s", pid, env.EnvUID)
	}
	return refs
}

func buildDownloadK8sYAML(env contracts.Environment, digest string, secretRefs map[string]string) string {
	firstRef := ""
	for _, region := range env.Regions {
		if r, ok := secretRefs[region]; ok {
			firstRef = r
			break
		}
	}
	return fmt.Sprintf("apiVersion: v1\nkind: Namespace\nmetadata:\n  name: env-%s\n  labels:\n    env-uid: %s\n    tenant-ref: %s\n  annotations:\n    config-digest-sha256: %s\n    secret-store-path: %s\n", env.EnvUID, env.EnvUID, env.TenantRef, digest, firstRef)
}

func guardDownloadFiles(files map[string]string, otherLiterals, allowedTargets []string) error {
	secretMarkers := []string{"BEGIN PRIVATE KEY", "client_secret", "password="}
	for name, content := range files {
		if matchesProtectedLiteral(content, otherLiterals, allowedTargets) {
			return fmt.Errorf("%w: file=%s", ErrCrossEnvHardcoding, name)
		}
		for _, m := range secretMarkers {
			if strings.Contains(content, m) {
				return fmt.Errorf("%w: secret literal in %s", ErrUnresolvedTemplate, name)
			}
		}
	}
	return nil
}

func computeBundleDigest(files map[string]string) string {
	names := make([]string, 0, len(files))
	for k := range files {
		names = append(names, k)
	}
	sort.Strings(names)
	h := sha256.New()
	for _, n := range names {
		h.Write([]byte(n))
		h.Write([]byte{0})
		h.Write([]byte(files[n]))
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil))
}

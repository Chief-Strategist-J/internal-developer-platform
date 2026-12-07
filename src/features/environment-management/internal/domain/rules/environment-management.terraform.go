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

type TerraformRenderedConfig struct {
	StackName        string                 `json:"stack_name"`
	EnvUID           string                 `json:"env_uid"`
	FolderID         string                 `json:"folder_id"`
	PerimeterID      string                 `json:"perimeter_id"`
	ProjectIDs       map[string]string      `json:"project_ids"`
	AllowedRegions   []string               `json:"allowed_regions"`
	SharedVPCHosts   map[string]string      `json:"shared_vpc_hosts"`
	ActiveFlowCount  int                    `json:"active_flow_count"`
	AdditiveIAMOnly  bool                   `json:"additive_iam_only"`
	StateLocked      bool                   `json:"state_locked"`
	StateEncrypted   bool                   `json:"state_encrypted"`
	ImportBlocks     []TerraformImportBlock `json:"import_blocks,omitempty"`
	ConfigDigestHash string                 `json:"config_digest_hash"`
}

func RenderTerraformConfig(env contracts.Environment, class contracts.EnvironmentClass, flows []contracts.CrossEnvFlow) (TerraformRenderedConfig, error) {
	activeFlows := 0
	for _, f := range flows {
		if f.State == contracts.FlowStateActive {
			activeFlows++
		}
	}
	cfg := TerraformRenderedConfig{
		StackName:       "env-" + env.EnvUID,
		EnvUID:          env.EnvUID,
		FolderID:        class.FolderID,
		PerimeterID:     class.PerimeterID,
		ProjectIDs:      env.ProjectIDs,
		AllowedRegions:  env.Regions,
		SharedVPCHosts:  class.SharedVPCHostByRegion,
		ActiveFlowCount: activeFlows,
		AdditiveIAMOnly: true,
		StateLocked:     true,
		StateEncrypted:  true,
		ImportBlocks:    buildAdoptImportBlocks(env),
	}
	raw, err := json.Marshal(cfg)
	if err != nil {
		return TerraformRenderedConfig{}, err
	}
	sum := sha256.Sum256(raw)
	cfg.ConfigDigestHash = "sha256:" + hex.EncodeToString(sum[:])
	return cfg, nil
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

func buildDownloadFiles(env contracts.Environment, tfCfg TerraformRenderedConfig) (map[string]string, map[string]string, error) {
	tfBytes, err := json.MarshalIndent(tfCfg, "", "  ")
	if err != nil {
		return nil, nil, err
	}
	tfvars := map[string]any{
		"env_uid": env.EnvUID, "tenant_ref": env.TenantRef, "app_ref": env.AppRef,
		"folder_id": tfCfg.FolderID, "perimeter_id": tfCfg.PerimeterID,
		"stack_name": tfCfg.StackName, "project_ids": env.ProjectIDs, "regions": env.Regions,
	}
	varBytes, err := json.MarshalIndent(tfvars, "", "  ")
	if err != nil {
		return nil, nil, err
	}
	secretRefs := buildEnvSecretRefs(env)
	files := map[string]string{
		"main.tf.json":             string(tfBytes) + "\n",
		"terraform.auto.tfvars.json": string(varBytes) + "\n",
		"k8s-namespace.yaml":       buildDownloadK8sYAML(env, tfCfg.ConfigDigestHash, secretRefs),
	}
	if len(tfCfg.ImportBlocks) > 0 {
		impBytes, impErr := json.MarshalIndent(map[string]any{"import": tfCfg.ImportBlocks}, "", "  ")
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

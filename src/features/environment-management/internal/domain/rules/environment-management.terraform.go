/*
ALGORITHM & ARCHITECTURE BLUEPRINT: TERRAFORM CONFIG RENDERER (V.3 role 05)

 1. Role:
    - Pure, stateless renderer that derives Terraform JSON configuration from
      Environment, EnvironmentClass, and active CrossEnvFlows (EM-08, EM-19, EM-20).
 2. Invariants:
    - Zero hardcoded environment values; zero inline comments below this header.
*/
package rules

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"

	"internal-developer-platform/src/features/environment-management/internal/contracts"
)

type TerraformRenderedConfig struct {
	EnvUID           string            `json:"env_uid"`
	FolderID         string            `json:"folder_id"`
	PerimeterID      string            `json:"perimeter_id"`
	ProjectIDs       map[string]string `json:"project_ids"`
	AllowedRegions   []string          `json:"allowed_regions"`
	SharedVPCHosts   map[string]string `json:"shared_vpc_hosts"`
	ActiveFlowCount  int               `json:"active_flow_count"`
	AdditiveIAMOnly  bool              `json:"additive_iam_only"`
	StateLocked      bool              `json:"state_locked"`
	ConfigDigestHash string            `json:"config_digest_hash"`
}

func RenderTerraformConfig(env contracts.Environment, class contracts.EnvironmentClass, flows []contracts.CrossEnvFlow) (TerraformRenderedConfig, error) {
	activeFlows := 0
	for _, f := range flows {
		if f.State == contracts.FlowStateActive {
			activeFlows++
		}
	}
	cfg := TerraformRenderedConfig{
		EnvUID:          env.EnvUID,
		FolderID:        class.FolderID,
		PerimeterID:     class.PerimeterID,
		ProjectIDs:      env.ProjectIDs,
		AllowedRegions:  env.Regions,
		SharedVPCHosts:  class.SharedVPCHostByRegion,
		ActiveFlowCount: activeFlows,
		AdditiveIAMOnly: true,
		StateLocked:     true,
	}
	raw, err := json.Marshal(cfg)
	if err != nil {
		return TerraformRenderedConfig{}, err
	}
	sum := sha256.Sum256(raw)
	cfg.ConfigDigestHash = "sha256:" + hex.EncodeToString(sum[:])
	return cfg, nil
}

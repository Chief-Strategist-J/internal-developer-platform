/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INFRASTRUCTURE AS CODE CONFIG GENERATION AND STATIC SCAN RULES (V.3 role 07, Invariant B)

1. Purpose:
   - Step 2 GENERATE: renders the stack JSON (module call, per-cloud state backend, required tags) from registry values only,
     then statically scans it (IAC-05 one cloud per stack, IAC-06 module-only, IAC-02 locked CMEK backend).
   - D-IAC-ENGINE: each stack kind runs opentofu or terraform; a module may pin it, otherwise the configured default applies.
     One stack shares one state file, so modules of a kind that pin different engines are rejected.
2. Invariants:
   - Tenant input is only ever a module input value; providers and raw resources can never be emitted.
   - Zero clock reads, zero IO, zero inline comments below this header.
*/

package rules

import (
	"encoding/json"
	"errors"
	"fmt"

	"internal-developer-platform/src/features/infrastructure-as-code/internal/contracts"
)

const (
	keyTerraform = "terraform"
	keyBackend   = "backend"
	keyModule    = "module"
	keyBucket    = "bucket"
	backendS3    = "s3"
	stateObject  = "terraform.tfstate"
)

var errScan = errors.New("static scan rejected generated config")

func ScanFailure(err error) bool {
	return errors.Is(err, errScan)
}

func backendFor(p contracts.Policy, run contracts.Run) (contracts.Backend, error) {
	b, ok := p.Backends[run.Cloud]
	if !ok || b.Type == "" || b.Bucket == "" || b.KMSKey == "" || !b.Lock {
		return b, fmt.Errorf("%w: no locked customer-key state backend registered for cloud %s", errScan, run.Cloud)
	}
	return b, nil
}

// EngineFor returns the engine that owns the state of every stack of this kind.
func EngineFor(p contracts.Policy, stackKind string) (string, error) {
	engine := ""
	for _, m := range p.Catalog {
		if m.StackKind != stackKind || m.Engine == "" {
			continue
		}
		if engine != "" && engine != m.Engine {
			return "", fmt.Errorf("%w: %s stacks pin both %s and %s", errScan, stackKind, engine, m.Engine)
		}
		engine = m.Engine
	}
	if engine == "" {
		engine = p.Engine
	}
	return engine, ValidateEngine(engine)
}

func ValidateEngine(engine string) error {
	if engine != contracts.EngineOpenTofu && engine != contracts.EngineTerraform {
		return fmt.Errorf("%w: engine %q is not %s or %s", errScan, engine, contracts.EngineOpenTofu, contracts.EngineTerraform)
	}
	return nil
}

func backendBlock(b contracts.Backend, stackKey string) map[string]any {
	path := b.KeyRoot + "/" + stackKey
	if b.Type == backendS3 {
		return map[string]any{keyBucket: b.Bucket, "key": path + "/" + stateObject, "encrypt": true, "kms_key_id": b.KMSKey, "use_lockfile": b.Lock}
	}
	return map[string]any{keyBucket: b.Bucket, "prefix": path, "kms_encryption_key": b.KMSKey}
}

func RenderStackConfig(p contracts.Policy, run contracts.Run, m contracts.Module) (string, error) {
	b, err := backendFor(p, run)
	if err != nil {
		return "", err
	}
	if _, err := EngineFor(p, run.StackKind); err != nil {
		return "", err
	}
	tags := map[string]string{"env": run.Env, "tenant": run.TenantID, "request-id": run.PublicID, "owner": run.RequesterID, "cost-center": run.TenantID}
	doc := map[string]any{
		keyTerraform: map[string]any{keyBackend: map[string]any{b.Type: backendBlock(b, run.StackKey)}},
		keyModule:    map[string]any{run.Module: map[string]any{"source": run.Cloud + "/" + m.Name, "version": m.Version, "inputs": run.Inputs, "tags": tags}},
	}
	raw, mErr := json.Marshal(doc)
	return string(raw), mErr
}

func scanBackend(p contracts.Policy, run contracts.Run, tf map[string]any) error {
	backend, _ := tf[keyBackend].(map[string]any)
	want := p.Backends[run.Cloud].Type
	if _, ok := backend[want]; !ok || len(backend) != 1 {
		return fmt.Errorf("%w: backend must be exactly %s for cloud %s", errScan, want, run.Cloud)
	}
	return nil
}

func scanModule(p contracts.Policy, run contracts.Run, mods map[string]any) error {
	call, ok := mods[run.Module].(map[string]any)
	if !ok || len(mods) != 1 {
		return fmt.Errorf("%w: exactly one catalog module call is allowed", errScan)
	}
	tags, _ := call["tags"].(map[string]any)
	for _, tag := range p.RequiredTags {
		if v, _ := tags[tag].(string); v == "" {
			return fmt.Errorf("%w: required tag %s missing", errScan, tag)
		}
	}
	return nil
}

func ScanConfig(p contracts.Policy, run contracts.Run, raw string) error {
	var doc map[string]any
	if err := json.Unmarshal([]byte(raw), &doc); err != nil {
		return fmt.Errorf("%w: not valid JSON", errScan)
	}
	tf, _ := doc[keyTerraform].(map[string]any)
	mods, _ := doc[keyModule].(map[string]any)
	if len(doc) != 2 || tf == nil || mods == nil {
		return fmt.Errorf("%w: only terraform backend and module blocks are allowed", errScan)
	}
	if err := scanBackend(p, run, tf); err != nil {
		return err
	}
	return scanModule(p, run, mods)
}

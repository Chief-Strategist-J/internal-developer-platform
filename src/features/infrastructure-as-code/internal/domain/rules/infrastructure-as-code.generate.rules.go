/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INFRASTRUCTURE AS CODE CONFIG GENERATION AND STATIC SCAN RULES (V.3 role 07, Invariant B)

1. Purpose:
   - Step 2 GENERATE: renders the stack JSON (module call, per-cloud state backend, required tags) from registry values only,
     then statically scans it (IAC-05 one cloud per stack, IAC-06 module-only, IAC-02 locked CMEK backend).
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

func RenderStackConfig(p contracts.Policy, run contracts.Run, m contracts.Module) (string, error) {
	b, err := backendFor(p, run)
	if err != nil {
		return "", err
	}
	tags := map[string]string{"env": run.Env, "tenant": run.TenantID, "request-id": run.PublicID, "owner": run.RequesterID, "cost-center": run.TenantID}
	doc := map[string]any{
		keyTerraform: map[string]any{keyBackend: map[string]any{b.Type: map[string]any{
			"bucket": b.Bucket, "prefix": b.KeyRoot + "/" + run.StackKey, "kms_key": b.KMSKey, "use_lockfile": b.Lock,
		}}},
		keyModule: map[string]any{run.Module: map[string]any{"source": run.Cloud + "/" + m.Name, "version": m.Version, "inputs": run.Inputs, "tags": tags}},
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

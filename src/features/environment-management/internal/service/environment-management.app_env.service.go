/*
ALGORITHM & ARCHITECTURE BLUEPRINT: APP ENVIRONMENT VARIABLES & CONFIG SERVICE (V.3 role 07, G-11)

 1. Role:
    - Coordinates app environment variable listing, atomic replacement, single-key deletion,
    secret rotation via secrets-management port, and typed environment config updates.
 2. Invariants:
    - Uses injected s.clock and s.ids (no time.Now or uuid.New in service/).
    - Every function <= 28 lines; <= 5 parameters; zero inline comments below header.
*/
package service

import (
	"context"
	"crypto/rand"
	"fmt"
	"math/big"
	"strings"

	"internal-developer-platform/src/features/environment-management/internal/contracts"
	"internal-developer-platform/src/features/environment-management/internal/domain/rules"
	"internal-developer-platform/src/features/environment-management/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

func (s *EnvironmentRegistryService) ConfigureAppEnv(
	repo ports.AppEnvRepositoryPort,
	sec ports.AppEnvSecretsPort,
	appLookup ports.EnvAppLookupPort,
	params contracts.AppEnvParams,
) {
	s.appEnvRepo = repo
	s.appEnvSecrets = sec
	s.envAppLookup = appLookup
	s.appEnvParams = params
}

func (s *EnvironmentRegistryService) SetEnvAppLookup(l ports.EnvAppLookupPort) {
	s.envAppLookup = l
}

func (s *EnvironmentRegistryService) ensureAppEnvValid(ctx context.Context, tenantID, appID, envName string) error {
	if s.appEnvRepo == nil {
		return sharedErrors.NewInternalError("app environment repository is not configured")
	}
	if err := traceRule(ctx, contracts.SpanRulesPrefix+"validate_app_and_env_path", func() error { return rules.ValidateAppAndEnvPath(appID, envName) }); err != nil {
		return err
	}
	if s.envAppLookup != nil {
		ok, err := instrument.SpanResult(ctx, contracts.SpanPortPrefix+"app_lookup", func(ctx context.Context) (bool, error) {
			return s.envAppLookup.ApplicationExists(ctx, tenantID, appID)
		})
		if err != nil {
			return err
		}
		if !ok {
			return sharedErrors.NewNotFoundError("application not found")
		}
	}
	return nil
}

func (s *EnvironmentRegistryService) ListEnvVariables(ctx context.Context, tenantID, appID, envName string) (contracts.EnvVariableList, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"list_env_variables", func(ctx context.Context) (contracts.EnvVariableList, error) {
		return s.listEnvVariables(ctx, tenantID, appID, envName)
	})
}

func (s *EnvironmentRegistryService) listEnvVariables(ctx context.Context, tenantID, appID, envName string) (contracts.EnvVariableList, error) {
	if err := s.ensureAppEnvValid(ctx, tenantID, appID, envName); err != nil {
		return contracts.EnvVariableList{}, err
	}
	return s.appEnvRepo.GetEnvVariables(ctx, tenantID, appID, envName)
}

func (s *EnvironmentRegistryService) PutEnvVariables(ctx context.Context, who contracts.EnvActorRef, appID, envName string, req contracts.PutEnvVariablesRequest) (contracts.EnvVariableList, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"put_env_variables", func(ctx context.Context) (contracts.EnvVariableList, error) {
		return s.putEnvVariables(ctx, who, appID, envName, req)
	})
}

func (s *EnvironmentRegistryService) putEnvVariables(ctx context.Context, who contracts.EnvActorRef, appID, envName string, req contracts.PutEnvVariablesRequest) (contracts.EnvVariableList, error) {
	tenantID := who.ID
	if t, ok := ctx.Value(tenantScopeCtxKey{}).(string); ok && t != "" {
		tenantID = t
	}
	return s.PutEnvVariablesForTenant(ctx, contracts.AppEnvTarget{TenantID: tenantID, ActorID: who.ID, AppID: appID, Environment: envName}, req)
}

type tenantScopeCtxKey struct{}

func (s *EnvironmentRegistryService) PutEnvVariablesForTenant(ctx context.Context, tgt contracts.AppEnvTarget, req contracts.PutEnvVariablesRequest) (contracts.EnvVariableList, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"put_env_variables_for_tenant", func(ctx context.Context) (contracts.EnvVariableList, error) {
		return s.putEnvVariablesForTenant(ctx, tgt, req)
	})
}

func (s *EnvironmentRegistryService) putEnvVariablesForTenant(ctx context.Context, tgt contracts.AppEnvTarget, req contracts.PutEnvVariablesRequest) (contracts.EnvVariableList, error) {
	if err := s.ensureAppEnvValid(ctx, tgt.TenantID, tgt.AppID, tgt.Environment); err != nil {
		return contracts.EnvVariableList{}, err
	}
	if err := traceRule(ctx, contracts.SpanRulesPrefix+"validate_put_variables", func() error { return rules.ValidatePutVariables(req, s.appEnvParams) }); err != nil {
		return contracts.EnvVariableList{}, err
	}
	cur, err := s.appEnvRepo.GetEnvVariables(ctx, tgt.TenantID, tgt.AppID, tgt.Environment)
	if err != nil {
		return contracts.EnvVariableList{}, err
	}
	nextList, err := s.buildReplacedVariables(ctx, cur, tgt.ActorID, req)
	if err != nil {
		return contracts.EnvVariableList{}, err
	}
	evt := ports.AppEnvOutboxEvent{AggregateID: tgt.AppID + ":" + tgt.Environment, EventType: "environment-management.variables.updated", Payload: map[string]any{"appId": tgt.AppID, "environment": tgt.Environment}}
	return s.appEnvRepo.ReplaceEnvVariables(ctx, ports.ReplaceEnvVarsInput{TenantID: tgt.TenantID, AppID: tgt.AppID, List: nextList, ExpectedRev: cur.Revision, Event: evt})
}

func (s *EnvironmentRegistryService) PutVariablesChecked(ctx context.Context, tgt contracts.AppEnvTarget, cur contracts.EnvVariableList, ifMatch string, req contracts.PutEnvVariablesRequest) (contracts.EnvVariableList, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"put_variables_checked", func(ctx context.Context) (contracts.EnvVariableList, error) {
		return s.putVariablesChecked(ctx, tgt, cur, ifMatch, req)
	})
}

func (s *EnvironmentRegistryService) putVariablesChecked(ctx context.Context, tgt contracts.AppEnvTarget, cur contracts.EnvVariableList, ifMatch string, req contracts.PutEnvVariablesRequest) (contracts.EnvVariableList, error) {
	if err := traceRule(ctx, contracts.SpanRulesPrefix+"validate_put_variables", func() error { return rules.ValidatePutVariables(req, s.appEnvParams) }); err != nil {
		return contracts.EnvVariableList{}, err
	}
	want, err := traceDecision(ctx, "parse_env_if_match", func() (int64, error) { return rules.ParseEnvIfMatch(ifMatch) })
	if err != nil {
		return contracts.EnvVariableList{}, err
	}
	if want != cur.Revision {
		return contracts.EnvVariableList{}, sharedErrors.NewPreconditionFailedError("If-Match revision does not match current variables revision")
	}
	nextList, err := s.buildReplacedVariables(ctx, cur, tgt.ActorID, req)
	if err != nil {
		return contracts.EnvVariableList{}, err
	}
	evt := ports.AppEnvOutboxEvent{AggregateID: tgt.AppID + ":" + cur.Environment, EventType: "environment-management.variables.updated", Payload: map[string]any{"appId": tgt.AppID, "environment": cur.Environment}}
	return s.appEnvRepo.ReplaceEnvVariables(ctx, ports.ReplaceEnvVarsInput{TenantID: cur.TenantID, AppID: tgt.AppID, List: nextList, ExpectedRev: want, Event: evt})
}

func (s *EnvironmentRegistryService) buildReplacedVariables(ctx context.Context, cur contracts.EnvVariableList, actorID string, req contracts.PutEnvVariablesRequest) (contracts.EnvVariableList, error) {
	existing := mapEnvVars(cur.Variables)
	out := make([]contracts.EnvVariable, 0, len(req.Variables))
	now := s.clock.Now().UTC()
	for _, in := range req.Variables {
		v, err := s.materializeEnvVar(ctx, cur, existing[in.Key], actorID, in)
		if err != nil {
			return cur, err
		}
		v.UpdatedAt = now
		out = append(out, v)
	}
	return contracts.EnvVariableList{TenantID: cur.TenantID, Environment: cur.Environment, Revision: cur.Revision, Variables: out}, nil
}

func (s *EnvironmentRegistryService) materializeEnvVar(ctx context.Context, cur contracts.EnvVariableList, prev contracts.EnvVariable, actorID string, in contracts.EnvVariableInput) (contracts.EnvVariable, error) {
	actor := &contracts.EnvActorRef{Type: "USER", ID: actorID}
	v := contracts.EnvVariable{Key: in.Key, Secret: in.Secret, Source: "USER", UpdatedBy: actor}
	if !in.Secret {
		v.Value = in.Value
		return v, nil
	}
	v.Masked = true
	return s.resolveSecretVariable(ctx, cur, prev, in, v)
}

func (s *EnvironmentRegistryService) resolveSecretVariable(ctx context.Context, cur contracts.EnvVariableList, prev contracts.EnvVariable, in contracts.EnvVariableInput, v contracts.EnvVariable) (contracts.EnvVariable, error) {
	if in.SecretRef != "" {
		v.SecretRef = in.SecretRef
		return v, nil
	}
	if in.Value == "" {
		if prev.Secret && prev.SecretRef != "" {
			v.SecretRef = prev.SecretRef
			return v, nil
		}
		return v, sharedErrors.NewValidationError("secret variable requires value, secretRef, or existing secret: " + in.Key).At("variables")
	}
	if s.appEnvSecrets == nil {
		return v, sharedErrors.NewDownstreamUnavailableError("secrets-management bridge is unavailable")
	}
	ref, err := instrument.SpanResult(ctx, contracts.SpanPortPrefix+"secrets_store", func(ctx context.Context) (string, error) {
		return s.appEnvSecrets.StoreSecretVar(ctx, cur.TenantID, cur.Environment+"."+in.Key, in.Value)
	})
	v.SecretRef = ref
	return v, err
}

func mapEnvVars(in []contracts.EnvVariable) map[string]contracts.EnvVariable {
	m := make(map[string]contracts.EnvVariable, len(in))
	for _, v := range in {
		m[v.Key] = v
	}
	return m
}

func (s *EnvironmentRegistryService) DeleteEnvVariable(ctx context.Context, cmd contracts.DeleteEnvVarCmd) (contracts.EnvVariableList, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"delete_env_variable", func(ctx context.Context) (contracts.EnvVariableList, error) {
		return s.deleteEnvVariable(ctx, cmd)
	})
}

func (s *EnvironmentRegistryService) deleteEnvVariable(ctx context.Context, cmd contracts.DeleteEnvVarCmd) (contracts.EnvVariableList, error) {
	if err := s.ensureAppEnvValid(ctx, cmd.Target.TenantID, cmd.Target.AppID, cmd.Target.Environment); err != nil {
		return contracts.EnvVariableList{}, err
	}
	want, err := traceDecision(ctx, "parse_env_if_match", func() (int64, error) { return rules.ParseEnvIfMatch(cmd.IfMatch) })
	if err != nil {
		return contracts.EnvVariableList{}, err
	}
	evt := ports.AppEnvOutboxEvent{AggregateID: cmd.Target.AppID + ":" + cmd.Target.Environment, EventType: "environment-management.variables.deleted", Payload: map[string]any{"appId": cmd.Target.AppID, "key": cmd.Key}}
	return s.appEnvRepo.DeleteEnvVariable(ctx, ports.DeleteEnvVarRepoInput{TenantID: cmd.Target.TenantID, AppID: cmd.Target.AppID, Environment: cmd.Target.Environment, Key: cmd.Key, ExpectedRev: want, Event: evt})
}

func (s *EnvironmentRegistryService) RotateEnvSecrets(ctx context.Context, tenantID, appID, envName string, req contracts.RotateSecretsRequest) (contracts.AppEnvAsyncOperation, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"rotate_env_secrets", func(ctx context.Context) (contracts.AppEnvAsyncOperation, error) {
		return s.rotateEnvSecrets(ctx, tenantID, appID, envName, req)
	})
}

func (s *EnvironmentRegistryService) rotateEnvSecrets(ctx context.Context, tenantID, appID, envName string, req contracts.RotateSecretsRequest) (contracts.AppEnvAsyncOperation, error) {
	if err := s.ensureAppEnvValid(ctx, tenantID, appID, envName); err != nil {
		return contracts.AppEnvAsyncOperation{}, err
	}
	if err := s.validateRotateRequest(req); err != nil {
		return contracts.AppEnvAsyncOperation{}, err
	}
	list, err := s.appEnvRepo.GetEnvVariables(ctx, tenantID, appID, envName)
	if err != nil {
		return contracts.AppEnvAsyncOperation{}, err
	}
	if err := s.executeSecretRotations(ctx, tenantID, list.Variables, req); err != nil {
		return contracts.AppEnvAsyncOperation{}, err
	}
	return s.emitRotateOp(ctx, tenantID, appID, envName)
}

func (s *EnvironmentRegistryService) validateRotateRequest(req contracts.RotateSecretsRequest) error {
	p := s.appEnvParams
	if len(req.Keys) == 0 || (p.MaxRotateKeys > 0 && len(req.Keys) > p.MaxRotateKeys) {
		return sharedErrors.NewValidationError(fmt.Sprintf("keys needs 1 to %d entries", p.MaxRotateKeys)).At("keys")
	}
	if g := req.Generate; g != nil && g.Length != 0 && (g.Length < p.SecretGenMinLen || g.Length > p.SecretGenMaxLen) {
		return sharedErrors.NewValidationError(fmt.Sprintf("generate.length must be between %d and %d", p.SecretGenMinLen, p.SecretGenMaxLen)).At("generate/length")
	}
	return nil
}

func (s *EnvironmentRegistryService) executeSecretRotations(ctx context.Context, tenantID string, vars []contracts.EnvVariable, req contracts.RotateSecretsRequest) error {
	byKey := mapEnvVars(vars)
	for _, k := range req.Keys {
		v, ok := byKey[k]
		if !ok {
			return sharedErrors.NewNotFoundError("variable key not found: " + k)
		}
		if !v.Secret || v.SecretRef == "" {
			return sharedErrors.NewRuleViolationError("NON_SECRET_ROTATE", "only secret variables may be rotated: "+k).At("keys")
		}
		if s.appEnvSecrets == nil {
			return sharedErrors.NewDownstreamUnavailableError("secrets-management bridge is unavailable")
		}
		if _, err := instrument.SpanResult(ctx, contracts.SpanPortPrefix+"secrets_rotate", func(ctx context.Context) (string, error) {
			return s.appEnvSecrets.RotateSecretVar(ctx, tenantID, v.SecretRef, generateRotatedSecret(req.Generate, s.appEnvParams))
		}); err != nil {
			return err
		}
	}
	return nil
}

func (s *EnvironmentRegistryService) emitRotateOp(ctx context.Context, tenantID, appID, envName string) (contracts.AppEnvAsyncOperation, error) {
	evt := ports.AppEnvOutboxEvent{AggregateID: appID + ":" + envName, EventType: "environment-management.config.secret_rotated.v1", Payload: map[string]any{"appId": appID, "environment": envName}}
	if err := s.appEnvRepo.AppendOutboxEvent(ctx, tenantID, evt); err != nil {
		return contracts.AppEnvAsyncOperation{}, err
	}
	now := s.clock.Now().UTC()
	id := "op_" + strings.ReplaceAll(s.ids.NewID(), "-", "")[:26]
	return contracts.AppEnvAsyncOperation{
		ID: id, Kind: "config.secret_rotate", Status: "ACCEPTED",
		Resource:  contracts.EnvResourceRef{Type: "APP_ENVIRONMENT", ID: appID + "/" + envName},
		StatusURL: s.appEnvParams.AsyncOpPrefix + id, CreatedAt: now, UpdatedAt: &now,
	}, nil
}

func generateRotatedSecret(spec *contracts.SecretGenSpec, params contracts.AppEnvParams) string {
	length := params.SecretGenDefLen
	if length <= 0 {
		length = 32
	}
	if spec != nil && spec.Length > 0 {
		length = spec.Length
	}
	if length > params.SecretGenMaxLen {
		length = params.SecretGenMaxLen
	}
	const alpha = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-_"
	var out []byte
	for len(out) < length {
		n, _ := rand.Int(rand.Reader, big.NewInt(int64(len(alpha))))
		out = append(out, alpha[n.Int64()])
	}
	return string(out)
}

func (s *EnvironmentRegistryService) GetAppEnvConfig(ctx context.Context, tenantID, appID, envName string) (contracts.EnvironmentConfig, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"get_app_env_config", func(ctx context.Context) (contracts.EnvironmentConfig, error) {
		return s.getAppEnvConfig(ctx, tenantID, appID, envName)
	})
}

func (s *EnvironmentRegistryService) getAppEnvConfig(ctx context.Context, tenantID, appID, envName string) (contracts.EnvironmentConfig, error) {
	if err := s.ensureAppEnvValid(ctx, tenantID, appID, envName); err != nil {
		return contracts.EnvironmentConfig{}, err
	}
	return s.appEnvRepo.GetEnvConfig(ctx, tenantID, appID, envName)
}

func (s *EnvironmentRegistryService) PatchAppEnvConfigIfMatch(ctx context.Context, tenantID, actorID, appID string, patchCfg AppEnvConfigPatchInput) (contracts.EnvironmentConfig, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"patch_app_env_config_if_match", func(ctx context.Context) (contracts.EnvironmentConfig, error) {
		return s.patchAppEnvConfigIfMatch(ctx, tenantID, actorID, appID, patchCfg)
	})
}

func (s *EnvironmentRegistryService) patchAppEnvConfigIfMatch(ctx context.Context, tenantID, actorID, appID string, patchCfg AppEnvConfigPatchInput) (contracts.EnvironmentConfig, error) {
	if err := s.ensureAppEnvValid(ctx, tenantID, appID, patchCfg.Environment); err != nil {
		return contracts.EnvironmentConfig{}, err
	}
	want, err := traceDecision(ctx, "parse_env_if_match", func() (int64, error) { return rules.ParseEnvIfMatch(patchCfg.IfMatch) })
	if err != nil {
		return contracts.EnvironmentConfig{}, err
	}
	cur, err := s.appEnvRepo.GetEnvConfig(ctx, tenantID, appID, patchCfg.Environment)
	if err != nil {
		return contracts.EnvironmentConfig{}, err
	}
	next, err := traceDecision(ctx, "apply_env_config_patch", func() (contracts.EnvironmentConfig, error) {
		return rules.ApplyEnvConfigPatch(cur, patchCfg.Request, s.appEnvParams)
	})
	if err != nil {
		return contracts.EnvironmentConfig{}, err
	}
	next.UpdatedAt = s.clock.Now().UTC()
	next.UpdatedBy = &contracts.EnvActorRef{Type: "USER", ID: actorID}
	evt := ports.AppEnvOutboxEvent{AggregateID: appID + ":" + patchCfg.Environment, EventType: "environment-management.config.updated", Payload: map[string]any{"appId": appID, "environment": patchCfg.Environment}}
	return s.appEnvRepo.SaveEnvConfig(ctx, ports.SaveEnvConfigInput{TenantID: tenantID, AppID: appID, Config: next, ExpectedRev: want, Event: evt})
}

type AppEnvConfigPatchInput struct {
	Environment string
	IfMatch     string
	Request     contracts.PatchEnvironmentConfigRequest
}

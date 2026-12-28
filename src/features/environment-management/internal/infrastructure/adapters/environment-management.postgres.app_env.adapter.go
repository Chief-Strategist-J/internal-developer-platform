/*
ALGORITHM & ARCHITECTURE BLUEPRINT: APP ENVIRONMENT VARIABLES & CONFIG POSTGRES ADAPTER (V.3 role 11)

 1. Role:
    - Implements AppEnvRepositoryPort with FORCE RLS transaction scoping, optimistic revision
    checks, write-only secret redaction, and atomic outbox emission.
 2. Invariants:
    - Every function <= 28 lines; <= 5 parameters; zero inline comments below header.
*/
package adapters

import (
	"context"
	"database/sql"
	"encoding/json"
	"internal-developer-platform/src/infra/effect"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/environment-management/internal/contracts"
	"internal-developer-platform/src/features/environment-management/internal/infrastructure/ports"
	"internal-developer-platform/src/features/environment-management/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

func (a *PostgresRegistryAdapter) withAppEnvTx(ctx context.Context, tenantID string, fn func(*sql.Tx) error) error {
	tx, err := db.BeginFeatureTx(ctx, a.db, db.FeatureTxScope{Schema: registrySchema, Role: registryRole, TenantID: tenantID})
	if err != nil {
		return sharedErrors.NewInternalError(err.Error())
	}
	defer func() { _ = tx.Rollback() }()
	if err := fn(tx); err != nil {
		return err
	}
	if err := effect.Commit(ctx, tx); err != nil {
		return sharedErrors.NewInternalError(err.Error())
	}
	return nil
}

func appendAppEnvOutbox(ctx context.Context, tx *sql.Tx, tenantID string, evt ports.AppEnvOutboxEvent) error {
	if evt.EventType == "" {
		return nil
	}
	return instrument.Span(ctx, contracts.SpanOutboxAppend, func(spanCtx context.Context) error {
		b, err := json.Marshal(evt.Payload)
		if err != nil {
			return instrument.FromExternal(err)
		}
		carrier := map[string]string{}
		instrument.InjectMap(spanCtx, carrier)
		headers, err := json.Marshal(carrier)
		if err != nil {
			return instrument.FromExternal(err)
		}
		eventID := uuid.NewString()
		instrument.AddEvent(spanCtx, contracts.EventOutboxAppended, attribute.String(contracts.AttrEventType, evt.EventType), attribute.String(contracts.AttrEventID, eventID))
		_, err = tx.ExecContext(spanCtx, queries.QueryAppendOutbox,
			eventID, tenantID, "app_environment", evt.AggregateID, 1,
			evt.EventType, "v1", string(b), string(headers), time.Now().UTC(), nil)
		return err
	})
}

func (a *PostgresRegistryAdapter) AppendOutboxEvent(ctx context.Context, tenantID string, evt ports.AppEnvOutboxEvent) error {
	return a.withAppEnvTx(ctx, tenantID, func(tx *sql.Tx) error {
		return appendAppEnvOutbox(ctx, tx, tenantID, evt)
	})
}

func (a *PostgresRegistryAdapter) GetEnvVariables(ctx context.Context, tenantID, appID, envName string) (contracts.EnvVariableList, error) {
	return instrument.ClientSpanResult(ctx, "db.select app_env_variables", func(ctx context.Context) (contracts.EnvVariableList, error) {
		out := contracts.EnvVariableList{TenantID: tenantID, Environment: envName, Variables: []contracts.EnvVariable{}}
		err := a.withAppEnvTx(ctx, tenantID, func(tx *sql.Tx) error {
			rev, pend, _, sErr := ensureAndLockState(ctx, tx, tenantID, appID, envName)
			if sErr != nil {
				return sErr
			}
			out.Revision, out.PendingRedeploy = rev, pend
			vars, vErr := queryEnvVars(ctx, tx, tenantID, appID, envName)
			out.Variables = vars
			return vErr
		})
		return out, err
	})
}

func (a *PostgresRegistryAdapter) ReplaceEnvVariables(ctx context.Context, in ports.ReplaceEnvVarsInput) (contracts.EnvVariableList, error) {
	return instrument.ClientSpanResult(ctx, "db.replace app_env_variables", func(ctx context.Context) (contracts.EnvVariableList, error) {
		err := a.withAppEnvTx(ctx, in.TenantID, func(tx *sql.Tx) error {
			curRev, _, _, sErr := ensureAndLockState(ctx, tx, in.TenantID, in.AppID, in.List.Environment)
			if sErr != nil {
				return sErr
			}
			if in.ExpectedRev != curRev {
				return sharedErrors.NewPreconditionFailedError("If-Match revision does not match current variables revision")
			}
			return commitReplacedVars(ctx, tx, &in)
		})
		return in.List, err
	})
}

func commitReplacedVars(ctx context.Context, tx *sql.Tx, in *ports.ReplaceEnvVarsInput) error {
	if _, err := tx.ExecContext(ctx, queries.DeleteAllAppEnvVariables, in.TenantID, in.AppID, in.List.Environment); err != nil {
		return err
	}
	for _, v := range in.List.Variables {
		val := v.Value
		if v.Secret {
			val = ""
		}
		actor := ""
		if v.UpdatedBy != nil {
			actor = v.UpdatedBy.ID
		}
		if _, err := tx.ExecContext(ctx, queries.InsertAppEnvVariable,
			in.TenantID, in.AppID, in.List.Environment, v.Key, v.Secret, val, v.SecretRef, v.Masked, v.Source, actor, v.UpdatedAt); err != nil {
			return err
		}
	}
	return bumpAndEmit(ctx, tx, in.AppID, &in.List, in.Event)
}

func bumpAndEmit(ctx context.Context, tx *sql.Tx, appID string, list *contracts.EnvVariableList, evt ports.AppEnvOutboxEvent) error {
	if err := tx.QueryRowContext(ctx, queries.BumpAppEnvVarsRevision,
		list.TenantID, appID, list.Environment, true, "", time.Now().UTC()).Scan(&list.Revision); err != nil {
		return err
	}
	list.PendingRedeploy = true
	return appendAppEnvOutbox(ctx, tx, list.TenantID, evt)
}

func (a *PostgresRegistryAdapter) DeleteEnvVariable(ctx context.Context, in ports.DeleteEnvVarRepoInput) (contracts.EnvVariableList, error) {
	return instrument.ClientSpanResult(ctx, "db.delete app_env_variables", func(ctx context.Context) (contracts.EnvVariableList, error) {
		out := contracts.EnvVariableList{TenantID: in.TenantID, Environment: in.Environment}
		err := a.withAppEnvTx(ctx, in.TenantID, func(tx *sql.Tx) error {
			return execDeleteEnvVar(ctx, tx, in, &out)
		})
		return out, err
	})
}

func execDeleteEnvVar(ctx context.Context, tx *sql.Tx, in ports.DeleteEnvVarRepoInput, out *contracts.EnvVariableList) error {
	curRev, _, _, err := ensureAndLockState(ctx, tx, out.TenantID, in.AppID, out.Environment)
	if err != nil {
		return err
	}
	if in.ExpectedRev != curRev {
		return sharedErrors.NewPreconditionFailedError("If-Match revision does not match current variables revision")
	}
	res, err := tx.ExecContext(ctx, queries.DeleteSingleAppEnvVariable, out.TenantID, in.AppID, out.Environment, in.Key)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return instrument.FromExternal(err)
	}
	if n == 0 {
		return sharedErrors.NewNotFoundError("environment variable key not found")
	}
	if err := bumpAndEmit(ctx, tx, in.AppID, out, in.Event); err != nil {
		return err
	}
	vars, err := queryEnvVars(ctx, tx, out.TenantID, in.AppID, out.Environment)
	out.Variables = vars
	return err
}

func (a *PostgresRegistryAdapter) GetEnvConfig(ctx context.Context, tenantID, appID, envName string) (contracts.EnvironmentConfig, error) {
	return instrument.ClientSpanResult(ctx, "db.select app_env_states", func(ctx context.Context) (contracts.EnvironmentConfig, error) {
		var out contracts.EnvironmentConfig
		err := a.withAppEnvTx(ctx, tenantID, func(tx *sql.Tx) error {
			_, _, cfg, sErr := ensureAndLockState(ctx, tx, tenantID, appID, envName)
			out = cfg
			return sErr
		})
		return out, err
	})
}

func (a *PostgresRegistryAdapter) SaveEnvConfig(ctx context.Context, in ports.SaveEnvConfigInput) (contracts.EnvironmentConfig, error) {
	return instrument.ClientSpanResult(ctx, "db.update app_env_states", func(ctx context.Context) (contracts.EnvironmentConfig, error) {
		err := a.withAppEnvTx(ctx, in.TenantID, func(tx *sql.Tx) error {
			if _, _, _, sErr := ensureAndLockState(ctx, tx, in.TenantID, in.AppID, in.Config.Environment); sErr != nil {
				return sErr
			}
			return commitEnvConfig(ctx, tx, &in)
		})
		return in.Config, err
	})
}

func commitEnvConfig(ctx context.Context, tx *sql.Tx, in *ports.SaveEnvConfigInput) error {
	runJSON, err := json.Marshal(in.Config.Runtime)
	if err != nil {
		return instrument.FromExternal(err)
	}
	flagsJSON, err := json.Marshal(in.Config.FeatureFlags)
	if err != nil {
		return instrument.FromExternal(err)
	}
	if len(flagsJSON) == 0 || string(flagsJSON) == "null" {
		flagsJSON = []byte("{}")
	}
	actor := ""
	if in.Config.UpdatedBy != nil {
		actor = in.Config.UpdatedBy.ID
	}
	err = tx.QueryRowContext(ctx, queries.UpdateAppEnvConfigOptimistic,
		in.TenantID, in.AppID, in.Config.Environment, string(runJSON), in.Config.RequiresApproval,
		in.Config.AutoRollbackOnFailure, string(flagsJSON), actor, in.Config.UpdatedAt, in.ExpectedRev).Scan(&in.Config.Revision)
	if err == sql.ErrNoRows {
		return sharedErrors.NewPreconditionFailedError("If-Match revision does not match current environment config revision")
	}
	if err != nil {
		return err
	}
	return appendAppEnvOutbox(ctx, tx, in.TenantID, in.Event)
}

func ensureAndLockState(ctx context.Context, tx *sql.Tx, tenantID, appID, envName string) (int64, bool, contracts.EnvironmentConfig, error) {
	if _, err := tx.ExecContext(ctx, queries.EnsureAppEnvState, tenantID, appID, envName); err != nil {
		return 0, false, contracts.EnvironmentConfig{}, err
	}
	cfg := contracts.EnvironmentConfig{TenantID: tenantID, Environment: envName}
	var rev int64
	var pend bool
	var runRaw, flagsRaw []byte
	var actor string
	err := tx.QueryRowContext(ctx, queries.SelectAppEnvStateForUpdate, tenantID, appID, envName).Scan(
		&rev, &pend, &cfg.Revision, &runRaw, &cfg.RequiresApproval, &cfg.AutoRollbackOnFailure, &flagsRaw, &actor, &cfg.UpdatedAt,
	)
	if err != nil {
		return 0, false, cfg, err
	}
	if err := unmarshalEnvStateJSON(&cfg, runRaw, flagsRaw, actor); err != nil {
		return 0, false, cfg, err
	}
	return rev, pend, cfg, nil
}

func unmarshalEnvStateJSON(cfg *contracts.EnvironmentConfig, runRaw, flagsRaw []byte, actor string) error {
	if len(runRaw) > 2 && string(runRaw) != "null" {
		var r contracts.EnvRuntimeSpec
		if err := decodeStored(runRaw, &r); err != nil {
			return err
		}
		cfg.Runtime = &r
	}
	if len(flagsRaw) > 2 {
		if err := decodeStored(flagsRaw, &cfg.FeatureFlags); err != nil {
			return err
		}
	}
	if actor != "" {
		cfg.UpdatedBy = &contracts.EnvActorRef{Type: "USER", ID: actor}
	}
	return nil
}

func queryEnvVars(ctx context.Context, tx *sql.Tx, tenantID, appID, envName string) ([]contracts.EnvVariable, error) {
	rows, err := tx.QueryContext(ctx, queries.SelectAppEnvVariables, tenantID, appID, envName)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	vars := []contracts.EnvVariable{}
	for rows.Next() {
		var v contracts.EnvVariable
		var actor string
		if sErr := rows.Scan(&v.Key, &v.Secret, &v.Value, &v.SecretRef, &v.Masked, &v.Source, &actor, &v.UpdatedAt); sErr != nil {
			return nil, sErr
		}
		if v.Secret {
			v.Value = ""
		}
		if actor != "" {
			v.UpdatedBy = &contracts.EnvActorRef{Type: "USER", ID: actor}
		}
		vars = append(vars, v)
	}
	return vars, rows.Err()
}

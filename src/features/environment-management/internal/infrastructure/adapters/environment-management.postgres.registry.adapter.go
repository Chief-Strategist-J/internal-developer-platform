/*
ALGORITHM & ARCHITECTURE BLUEPRINT: POSTGRES REGISTRY ADAPTER (V.3 role 11)

 1. Role:
    - Concrete PostgreSQL implementation of EnvironmentRegistryRepositoryPort using database/sql
    with transaction-scoped RLS tenant context (app.current_tenant), operation ledger, and outbox.
    - OutboxSink is the one publication path for environment_management.outbox (I-85): broker first, then the
    control-plane alert.
 2. Invariants:
    - Sets app.current_tenant in transaction before tenant-scoped operations; zero inline comments below header.
    - The relay marks a row only when every configured destination accepted it (at-least-once).
    - No destination configured is an error, never a silent success.
    - shortcut: one published_at covers both destinations, so a long alert outage holds rows queued and can
    stall the broker behind a full batch; add a per-destination delivery column when that matters.
*/
package adapters

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"internal-developer-platform/src/infra/effect"
	"time"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/environment-management/internal/contracts"
	"internal-developer-platform/src/features/environment-management/internal/domain/rules"
	"internal-developer-platform/src/features/environment-management/internal/infrastructure/ports"
	"internal-developer-platform/src/features/environment-management/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/messaging"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

const (
	registrySchema = "environment_management"
	registryRole   = "svc_environment_management"
)

var ErrRegistryNotFound = errors.New("registry record not found")

type PostgresRegistryAdapter struct {
	db *sql.DB
}

func NewPostgresRegistryAdapter(db *sql.DB) *PostgresRegistryAdapter {
	return &PostgresRegistryAdapter{db: db}
}

func repositoryTxAttrs() []attribute.KeyValue {
	return []attribute.KeyValue{
		attribute.String(contracts.AttrDBSystem, contracts.AttrDBSystemValue),
		attribute.String(contracts.AttrDBNamespace, registrySchema),
		attribute.String(contracts.AttrDBOperation, contracts.AttrDBOperationTx),
	}
}

func (p *PostgresRegistryAdapter) withTenantTx(ctx context.Context, entityTenant string, fn func(tx *sql.Tx) error) error {
	return p.scoped(ctx, entityTenant, func(tx *sql.Tx, _ string) error { return fn(tx) })
}

func (p *PostgresRegistryAdapter) withCatalogTx(ctx context.Context, fn func(tx *sql.Tx) error) error {
	return instrument.ClientSpan(ctx, contracts.SpanCatalogTx, func(spanCtx context.Context) error {
		return p.catalogTx(spanCtx, fn)
	}, repositoryTxAttrs()...)
}

func (p *PostgresRegistryAdapter) catalogTx(ctx context.Context, fn func(tx *sql.Tx) error) error {
	tx, err := db.BeginFeatureTx(ctx, p.db, db.FeatureTxScope{Schema: registrySchema, Role: registryRole, Platform: true})
	if err != nil {
		return sharedErrors.NewInternalError("database catalog tx failed", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := fn(tx); err != nil {
		return err
	}
	if err := effect.Commit(ctx, tx); err != nil {
		return sharedErrors.NewInternalError("database catalog commit failed", err)
	}
	return nil
}

func (p *PostgresRegistryAdapter) scoped(ctx context.Context, entityTenant string, fn func(tx *sql.Tx, tenant string) error) error {
	return instrument.ClientSpan(ctx, contracts.SpanDBTx, func(spanCtx context.Context) error {
		return p.scopedTx(spanCtx, entityTenant, fn)
	}, repositoryTxAttrs()...)
}

func (p *PostgresRegistryAdapter) scopedTx(ctx context.Context, entityTenant string, fn func(tx *sql.Tx, tenant string) error) error {
	sc, err := db.ScopeFromContext(ctx)
	if err != nil {
		return sharedErrors.NewUnauthorizedError("tenant scope is required")
	}
	tenant := sc.TenantID
	if sc.Platform {
		tenant = entityTenant
	} else if entityTenant != "" && entityTenant != sc.TenantID {
		return ErrRegistryNotFound
	}
	tx, err := db.BeginFeatureTx(ctx, p.db, db.FeatureTxScope{
		Schema: registrySchema, Role: registryRole, TenantID: tenant, Platform: sc.Platform,
	})
	if err != nil {
		return sharedErrors.NewInternalError("database transaction failed", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := fn(tx, tenant); err != nil {
		return err
	}
	if err := effect.Commit(ctx, tx); err != nil {
		return sharedErrors.NewInternalError("database commit failed", err)
	}
	return nil
}

func scopedRow[T any](ctx context.Context, p *PostgresRegistryAdapter, fn func(tx *sql.Tx, tenant string) (T, error)) (T, error) {
	var out T
	err := p.scoped(ctx, "", func(tx *sql.Tx, tenant string) error {
		v, e := fn(tx, tenant)
		out = v
		return e
	})
	return out, err
}

func (p *PostgresRegistryAdapter) UpsertEnvClass(ctx context.Context, c contracts.EnvironmentClass) error {
	return instrument.ClientSpan(ctx, "db.upsert environment_management.env_classes", func(ctx context.Context) error {
		regJSON, vpcJSON, appJSON, kmsJSON, freezeJSON, err := marshalClassJSON(c)
		if err != nil {
			return err
		}
		return p.withCatalogTx(ctx, func(tx *sql.Tx) error {
			_, execErr := tx.ExecContext(ctx, queries.QueryUpsertEnvClass,
				c.ID, c.Name, c.FolderID, regJSON, c.PerimeterID, vpcJSON,
				appJSON, c.FreezeCalendarRef, freezeJSON, c.TTLMaxSeconds, c.DataPolicy,
				c.GuardrailBundleVersion, c.MaxQuotaPerTenant, c.TFStateBucket, kmsJSON,
				c.Version, c.EffectiveFrom, c.CreatedAt, c.UpdatedAt,
			)
			return mapPGError(execErr)
		})
	})
}

func marshalClassJSON(c contracts.EnvironmentClass) ([]byte, []byte, []byte, []byte, []byte, error) {
	r, err := json.Marshal(c.AllowedRegions)
	if err != nil {
		return nil, nil, nil, nil, nil, err
	}
	v, err := json.Marshal(c.SharedVPCHostByRegion)
	if err != nil {
		return nil, nil, nil, nil, nil, err
	}
	a, err := json.Marshal(c.ApproverRoles)
	if err != nil {
		return nil, nil, nil, nil, nil, err
	}
	k, err := json.Marshal(c.TFStateKMSKeyByRegion)
	if err != nil {
		return nil, nil, nil, nil, nil, err
	}
	f, err := json.Marshal(c.FreezeWindows)
	return r, v, a, k, f, err
}

func (p *PostgresRegistryAdapter) GetEnvClass(ctx context.Context, idOrName string) (contracts.EnvironmentClass, error) {
	return instrument.ClientSpanResult(ctx, "db.select environment_management.env_classes", func(ctx context.Context) (contracts.EnvironmentClass, error) {
		var res contracts.EnvironmentClass
		err := p.withCatalogTx(ctx, func(tx *sql.Tx) error {
			c, err := scanEnvClass(tx.QueryRowContext(ctx, queries.QueryGetEnvClass, idOrName))
			res = c
			return err
		})
		return res, err
	})
}

func (p *PostgresRegistryAdapter) ListEnvClasses(ctx context.Context) ([]contracts.EnvironmentClass, error) {
	return p.queryEnvClasses(ctx, queries.QueryListEnvClasses)
}

func (p *PostgresRegistryAdapter) PageEnvClasses(ctx context.Context, lastID string, limit int) ([]contracts.EnvironmentClass, error) {
	return p.queryEnvClasses(ctx, queries.QueryPageEnvClasses, lastID, limit)
}

func (p *PostgresRegistryAdapter) queryEnvClasses(ctx context.Context, query string, args ...any) ([]contracts.EnvironmentClass, error) {
	return instrument.ClientSpanResult(ctx, "db.select environment_management.env_classes", func(ctx context.Context) ([]contracts.EnvironmentClass, error) {
		var out []contracts.EnvironmentClass
		err := p.withCatalogTx(ctx, func(tx *sql.Tx) error {
			rows, err := tx.QueryContext(ctx, query, args...)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				c, err := scanEnvClass(rows)
				if err != nil {
					return err
				}
				out = append(out, c)
			}
			return rows.Err()
		})
		return out, err
	})
}

func (p *PostgresRegistryAdapter) UpsertEnvType(ctx context.Context, t contracts.EnvironmentType) error {
	return instrument.ClientSpan(ctx, "db.upsert environment_management.env_types", func(ctx context.Context) error {
		promJSON, err := json.Marshal(t.PromotionFrom)
		if err != nil {
			return err
		}
		gatesJSON, err := json.Marshal(t.Gates)
		if err != nil {
			return err
		}
		apisJSON, err := json.Marshal(t.RequiredAPIs)
		if err != nil {
			return err
		}
		return p.withCatalogTx(ctx, func(tx *sql.Tx) error {
			_, execErr := tx.ExecContext(ctx, queries.QueryUpsertEnvType,
				t.ID, t.Name, t.ClassRef, promJSON, gatesJSON, apisJSON, t.AllowEmergency,
				t.Version, t.EffectiveFrom, t.CreatedAt, t.UpdatedAt,
			)
			return mapPGError(execErr)
		})
	})
}

func (p *PostgresRegistryAdapter) GetEnvType(ctx context.Context, idOrName string) (contracts.EnvironmentType, error) {
	return instrument.ClientSpanResult(ctx, "db.select environment_management.env_types", func(ctx context.Context) (contracts.EnvironmentType, error) {
		var res contracts.EnvironmentType
		err := p.withCatalogTx(ctx, func(tx *sql.Tx) error {
			t, err := scanEnvType(tx.QueryRowContext(ctx, queries.QueryGetEnvType, idOrName))
			res = t
			return err
		})
		return res, err
	})
}

func (p *PostgresRegistryAdapter) ListEnvTypes(ctx context.Context) ([]contracts.EnvironmentType, error) {
	return p.queryEnvTypes(ctx, queries.QueryListEnvTypes)
}

func (p *PostgresRegistryAdapter) PageEnvTypes(ctx context.Context, lastID string, limit int) ([]contracts.EnvironmentType, error) {
	return p.queryEnvTypes(ctx, queries.QueryPageEnvTypes, lastID, limit)
}

func (p *PostgresRegistryAdapter) queryEnvTypes(ctx context.Context, query string, args ...any) ([]contracts.EnvironmentType, error) {
	return instrument.ClientSpanResult(ctx, "db.select environment_management.env_types", func(ctx context.Context) ([]contracts.EnvironmentType, error) {
		var out []contracts.EnvironmentType
		err := p.withCatalogTx(ctx, func(tx *sql.Tx) error {
			rows, err := tx.QueryContext(ctx, query, args...)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				t, err := scanEnvType(rows)
				if err != nil {
					return err
				}
				out = append(out, t)
			}
			return rows.Err()
		})
		return out, err
	})
}

func (p *PostgresRegistryAdapter) SaveEnvironment(ctx context.Context, env contracts.Environment) error {
	return instrument.ClientSpan(ctx, "db.upsert environment_management.environments", func(ctx context.Context) error {
		encoded, err := encodeEnvFields(env)
		if err != nil {
			return err
		}
		return p.withTenantTx(ctx, env.TenantRef, func(tx *sql.Tx) error {
			return execSaveEnvironmentTx(ctx, tx, env, encoded)
		})
	})
}

func (p *PostgresRegistryAdapter) CreateEnvironmentWithQuota(ctx context.Context, env contracts.Environment, maxQuota int) error {
	return instrument.ClientSpan(ctx, "db.insert_quota environment_management.environments", func(ctx context.Context) error {
		encoded, err := encodeEnvFields(env)
		if err != nil {
			return err
		}
		return p.withTenantTx(ctx, env.TenantRef, func(tx *sql.Tx) error {
			if _, lErr := tx.ExecContext(ctx, queries.QueryLockTenantClassQuota, env.TenantRef, env.ClassRef); lErr != nil {
				return mapPGError(lErr)
			}
			var activeCount int
			if cErr := tx.QueryRowContext(ctx, queries.QueryCountActiveEnvsByTenantClass, env.TenantRef, env.ClassRef).Scan(&activeCount); cErr != nil {
				return mapPGError(cErr)
			}
			if qErr := rules.ValidateTenantQuota(activeCount, maxQuota, maxQuota); qErr != nil {
				return sharedErrors.NewConflictError(qErr.Error())
			}
			return execSaveEnvironmentTx(ctx, tx, env, encoded)
		})
	})
}

func (p *PostgresRegistryAdapter) UpdateEnvironmentVersioned(ctx context.Context, env contracts.Environment, expectedVersion int) error {
	return instrument.ClientSpan(ctx, "db.update_fenced environment_management.environments", func(ctx context.Context) error {
		encoded, err := encodeEnvFields(env)
		if err != nil {
			return err
		}
		return p.withTenantTx(ctx, env.TenantRef, func(tx *sql.Tx) error {
			res, execErr := tx.ExecContext(ctx, queries.QueryUpdateEnvironmentFenced,
				env.EnvUID, encoded.regions, encoded.projects, encoded.numbers, encoded.cidrs, encoded.kmsKeys,
				encoded.identities, encoded.dataClasses, env.BillingAccount, string(env.State), env.PostureStatus,
				env.RetentionDecision, env.TerraformStack, env.ReapAt, encoded.findings,
				env.Version, env.UpdatedAt, expectedVersion,
			)
			if execErr != nil {
				return mapPGError(execErr)
			}
			rows, rowsErr := res.RowsAffected()
			if rowsErr != nil {
				return instrument.FromExternal(rowsErr)
			}
			if rows == 0 {
				return sharedErrors.NewConflictError("environment version conflict: modified concurrently")
			}
			return nil
		})
	})
}

func execSaveEnvironmentTx(ctx context.Context, tx *sql.Tx, env contracts.Environment, encoded envEncodedJSON) error {
	_, execErr := tx.ExecContext(ctx, queries.QuerySaveEnvironment,
		env.EnvUID, env.TenantRef, env.AppRef, env.TypeRef, env.ClassRef, string(env.Mode),
		encoded.regions, encoded.projects, encoded.numbers, encoded.cidrs, encoded.kmsKeys,
		encoded.identities, encoded.dataClasses, env.BillingAccount, string(env.State), env.PostureStatus,
		env.RetentionDecision, env.TerraformStack, env.ReapAt, encoded.findings,
		env.Version, env.CreatedAt, env.UpdatedAt,
	)
	return mapPGError(execErr)
}

type envEncodedJSON struct {
	regions, projects, numbers, cidrs, kmsKeys, identities, dataClasses, findings []byte
}

func encodeEnvFields(env contracts.Environment) (envEncodedJSON, error) {
	vals := make([][]byte, 8)
	inputs := []any{env.Regions, env.ProjectIDs, env.ProjectNumbers, env.SubnetCIDRs, env.KMSKeys, env.Identities, env.DataClasses, env.AuditFindings}
	for i, v := range inputs {
		raw, err := json.Marshal(v)
		if err != nil {
			return envEncodedJSON{}, err
		}
		vals[i] = raw
	}
	return envEncodedJSON{vals[0], vals[1], vals[2], vals[3], vals[4], vals[5], vals[6], vals[7]}, nil
}

func (p *PostgresRegistryAdapter) GetEnvironment(ctx context.Context, envUID string) (contracts.Environment, error) {
	return instrument.ClientSpanResult(ctx, "db.select environment_management.environments", func(ctx context.Context) (contracts.Environment, error) {
		return scopedRow(ctx, p, func(tx *sql.Tx, tenant string) (contracts.Environment, error) {
			return scanEnvironment(tx.QueryRowContext(ctx, queries.QueryGetEnvironment, envUID, tenant))
		})
	})
}

func (p *PostgresRegistryAdapter) ListEnvironments(ctx context.Context, tenantRef string) ([]contracts.Environment, error) {
	return p.queryEnvironments(ctx, tenantRef, "", 0)
}

func (p *PostgresRegistryAdapter) PageEnvironments(ctx context.Context, tenantRef string, lastID string, limit int) ([]contracts.Environment, error) {
	return p.queryEnvironments(ctx, tenantRef, lastID, limit)
}

func environmentsQuery(tenant, lastID string, limit int) (string, []any) {
	switch {
	case limit == 0 && tenant == "":
		return queries.QueryListAllEnvironments, nil
	case limit == 0:
		return queries.QueryListEnvironments, []any{tenant}
	case tenant == "":
		return queries.QueryPageAllEnvironments, []any{lastID, limit}
	}
	return queries.QueryPageEnvironments, []any{tenant, lastID, limit}
}

func (p *PostgresRegistryAdapter) queryEnvironments(ctx context.Context, tenantRef, lastID string, limit int) ([]contracts.Environment, error) {
	return instrument.ClientSpanResult(ctx, "db.select environment_management.environments", func(ctx context.Context) ([]contracts.Environment, error) {
		var out []contracts.Environment
		err := p.scoped(ctx, tenantRef, func(tx *sql.Tx, tenant string) error {
			query, args := environmentsQuery(tenant, lastID, limit)
			rows, err := tx.QueryContext(ctx, query, args...)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				env, err := scanEnvironment(rows)
				if err != nil {
					return err
				}
				out = append(out, env)
			}
			return rows.Err()
		})
		return out, err
	})
}

func (p *PostgresRegistryAdapter) CountActiveEnvironmentsByTenantClass(ctx context.Context, tenantRef, classRef string) (int, error) {
	return instrument.ClientSpanResult(ctx, "db.select environment_management.environments", func(ctx context.Context) (int, error) {
		var count int
		err := p.withTenantTx(ctx, tenantRef, func(tx *sql.Tx) error {
			return tx.QueryRowContext(ctx, queries.QueryCountActiveEnvsByTenantClass, tenantRef, classRef).Scan(&count)
		})
		return count, err
	})
}

func (p *PostgresRegistryAdapter) IsProjectIDRetired(ctx context.Context, projectID string) (bool, error) {
	return instrument.ClientSpanResult(ctx, "db.select environment_management.retired_project_ids", func(ctx context.Context) (bool, error) {
		var exists bool
		err := p.withCatalogTx(ctx, func(tx *sql.Tx) error {
			return tx.QueryRowContext(ctx, queries.QueryIsProjectIDRetired, projectID).Scan(&exists)
		})
		return exists, err
	})
}

func (p *PostgresRegistryAdapter) RetireProjectID(ctx context.Context, projectID string, retiredAt time.Time) error {
	return instrument.ClientSpan(ctx, "db.insert environment_management.retired_project_ids", func(ctx context.Context) error {
		return p.withCatalogTx(ctx, func(tx *sql.Tx) error {
			_, err := tx.ExecContext(ctx, queries.QueryRetireProjectID, projectID, retiredAt)
			return err
		})
	})
}

func (p *PostgresRegistryAdapter) SavePreview(ctx context.Context, pr contracts.EphemeralPreview) error {
	return instrument.ClientSpan(ctx, "db.upsert environment_management.ephemeral_previews", func(ctx context.Context) error {
		return p.withTenantTx(ctx, pr.TenantRef, func(tx *sql.Tx) error {
			_, err := tx.ExecContext(ctx, queries.QuerySavePreview,
				pr.ID, pr.TenantRef, pr.AppRef, pr.PRRef, pr.EnvUID, pr.Namespace, pr.DNSRecord,
				pr.TTLSeconds, pr.ReapAt, string(pr.State), pr.CreatedAt, pr.UpdatedAt,
			)
			return mapPGError(err)
		})
	})
}

func (p *PostgresRegistryAdapter) GetPreview(ctx context.Context, id string) (contracts.EphemeralPreview, error) {
	return instrument.ClientSpanResult(ctx, "db.select environment_management.ephemeral_previews", func(ctx context.Context) (contracts.EphemeralPreview, error) {
		return scopedRow(ctx, p, func(tx *sql.Tx, tenant string) (contracts.EphemeralPreview, error) {
			return scanPreview(tx.QueryRowContext(ctx, queries.QueryGetPreview, id, tenant))
		})
	})
}

func (p *PostgresRegistryAdapter) GetPreviewByKey(ctx context.Context, tenantRef, appRef, prRef string) (contracts.EphemeralPreview, error) {
	return instrument.ClientSpanResult(ctx, "db.select environment_management.ephemeral_previews", func(ctx context.Context) (contracts.EphemeralPreview, error) {
		var out contracts.EphemeralPreview
		err := p.withTenantTx(ctx, tenantRef, func(tx *sql.Tx) error {
			pr, scanErr := scanPreview(tx.QueryRowContext(ctx, queries.QueryGetPreviewByKey, tenantRef, appRef, prRef))
			out = pr
			return scanErr
		})
		return out, err
	})
}

func (p *PostgresRegistryAdapter) CountActivePreviewsByTenant(ctx context.Context, tenantRef string) (int, error) {
	return instrument.ClientSpanResult(ctx, "db.select environment_management.ephemeral_previews", func(ctx context.Context) (int, error) {
		var count int
		err := p.withTenantTx(ctx, tenantRef, func(tx *sql.Tx) error {
			return tx.QueryRowContext(ctx, queries.QueryCountActivePreviewsByTenant, tenantRef).Scan(&count)
		})
		return count, err
	})
}

func (p *PostgresRegistryAdapter) ListExpiredPreviews(ctx context.Context, now time.Time) ([]contracts.EphemeralPreview, error) {
	return instrument.ClientSpanResult(ctx, "db.select environment_management.ephemeral_previews", func(dbCtx context.Context) ([]contracts.EphemeralPreview, error) {
		var out []contracts.EphemeralPreview
		err := p.scoped(dbCtx, "", func(tx *sql.Tx, _ string) error {
			rows, err := tx.QueryContext(dbCtx, queries.QueryListExpiredPreviews, now)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				pr, err := scanPreview(rows)
				if err != nil {
					return err
				}
				out = append(out, pr)
			}
			return rows.Err()
		})
		return out, instrument.FromExternal(err)
	})
}

func (p *PostgresRegistryAdapter) SaveFlow(ctx context.Context, f contracts.CrossEnvFlow) error {
	return instrument.ClientSpan(ctx, "db.upsert environment_management.cross_env_flows", func(ctx context.Context) error {
		if f.TenantRef == "" {
			return sharedErrors.NewValidationError("flow tenant_ref is required")
		}
		args, err := flowArgs(f)
		if err != nil {
			return err
		}
		return p.withTenantTx(ctx, f.TenantRef, func(tx *sql.Tx) error {
			_, execErr := tx.ExecContext(ctx, queries.QuerySaveFlow, args...)
			return mapPGError(execErr)
		})
	})
}

func flowArgs(f contracts.CrossEnvFlow) ([]any, error) {
	parts := make([][]byte, 4)
	for i, v := range []any{f.Services, f.Methods, f.Identities, f.RenderedControls} {
		raw, err := json.Marshal(v)
		if err != nil {
			return nil, err
		}
		parts[i] = raw
	}
	return []any{
		f.ID, f.SourceEnv, f.TargetEnv, f.TenantRef, string(f.Kind), parts[0], parts[1], parts[2],
		f.Direction, string(f.State), parts[3], f.Approver, f.ApprovedAt, f.DryRunStartedAt, f.SoakUntil, f.ExpiresAt, f.CreatedAt, f.UpdatedAt,
	}, nil
}

func (p *PostgresRegistryAdapter) GetFlow(ctx context.Context, id string) (contracts.CrossEnvFlow, error) {
	return instrument.ClientSpanResult(ctx, "db.select environment_management.cross_env_flows", func(ctx context.Context) (contracts.CrossEnvFlow, error) {
		return scopedRow(ctx, p, func(tx *sql.Tx, tenant string) (contracts.CrossEnvFlow, error) {
			return scanFlow(tx.QueryRowContext(ctx, queries.QueryGetFlow, id, tenant))
		})
	})
}

func (p *PostgresRegistryAdapter) ListFlowsByEnv(ctx context.Context, envUID string) ([]contracts.CrossEnvFlow, error) {
	return p.queryFlows(ctx, true, queries.QueryListFlowsByEnv, envUID)
}

func (p *PostgresRegistryAdapter) PageFlowsByEnv(ctx context.Context, envUID, lastID string, limit int) ([]contracts.CrossEnvFlow, error) {
	return p.queryFlows(ctx, true, queries.QueryPageFlowsByEnv, envUID, lastID, limit)
}

func (p *PostgresRegistryAdapter) ListExpiringFlows(ctx context.Context, warnBefore time.Time) ([]contracts.CrossEnvFlow, error) {
	return p.queryFlows(ctx, false, queries.QueryListExpiringFlows, warnBefore)
}

func (p *PostgresRegistryAdapter) ListDryRunFlowsReadyToPromote(ctx context.Context, now time.Time) ([]contracts.CrossEnvFlow, error) {
	return p.queryFlows(ctx, false, queries.QueryListSoakedFlows, now)
}

func (p *PostgresRegistryAdapter) ListActiveFlows(ctx context.Context) ([]contracts.CrossEnvFlow, error) {
	return p.queryFlows(ctx, false, queries.QueryListActiveFlows)
}

func (p *PostgresRegistryAdapter) AllocateRegionCIDR(ctx context.Context, tenantRef, classRef, region, envUID string) (string, error) {
	var allocated string
	used, uErr := p.listUsedRegionCIDRs(ctx, classRef, region)
	if uErr != nil {
		return "", instrument.FromExternal(uErr)
	}
	err := instrument.ClientSpan(ctx, "db.upsert environment_management.cidr_allocations", func(dbCtx context.Context) error {
		return p.withTenantTx(dbCtx, tenantRef, func(tx *sql.Tx) error {
			allocated = NextFreeRegionCIDR(used, classRef, region)
			_, insErr := tx.ExecContext(dbCtx, queries.QueryInsertAllocatedCIDR,
				UUIDGenerator{}.NewID(), tenantRef, classRef, region, envUID, allocated, time.Now().UTC(),
			)
			return mapPGError(insErr)
		})
	})
	return allocated, err
}

func (p *PostgresRegistryAdapter) listUsedRegionCIDRs(ctx context.Context, classRef, region string) (map[string]bool, error) {
	return instrument.ClientSpanResult(ctx, "db.select environment_management.cidr_allocations", func(ctx context.Context) (map[string]bool, error) {
		tx, err := db.BeginFeatureTx(ctx, p.db, db.FeatureTxScope{Schema: registrySchema, Role: registryRole, Platform: true})
		if err != nil {
			return nil, err
		}
		defer func() { _ = tx.Rollback() }()
		used, err := usedRegionCIDRs(ctx, tx, classRef, region)
		if err != nil {
			return nil, err
		}
		return used, effect.Commit(ctx, tx)
	})
}

func usedRegionCIDRs(ctx context.Context, tx *sql.Tx, classRef, region string) (map[string]bool, error) {
	if _, err := tx.ExecContext(ctx, queries.QuerySetPlatformScope); err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, queries.QueryListAllocatedCIDRs, classRef, region)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	used := make(map[string]bool)
	for rows.Next() {
		var cidr string
		if err := rows.Scan(&cidr); err != nil {
			return nil, err
		}
		used[cidr] = true
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	_, err = tx.ExecContext(ctx, queries.QueryClearPlatformScope)
	return used, err
}

func NextFreeRegionCIDR(used map[string]bool, classRef, region string) string {
	secondOctet := 64
	for _, b := range []byte(classRef + ":" + region) {
		secondOctet = (secondOctet + int(b)) % 120
	}
	secondOctet += 64
	for third := 0; third < 252; third += 4 {
		candidate := fmt.Sprintf("10.%d.%d.0/22", secondOctet, third)
		if !used[candidate] {
			return candidate
		}
	}
	return fmt.Sprintf("10.%d.252.0/22", secondOctet)
}

func (p *PostgresRegistryAdapter) queryFlows(ctx context.Context, tenantArg bool, query string, args ...any) ([]contracts.CrossEnvFlow, error) {
	return instrument.ClientSpanResult(ctx, "db.select environment_management.cross_env_flows", func(ctx context.Context) ([]contracts.CrossEnvFlow, error) {
		var out []contracts.CrossEnvFlow
		err := p.scoped(ctx, "", func(tx *sql.Tx, tenant string) error {
			if tenantArg {
				args = append(args, tenant)
			}
			rows, err := tx.QueryContext(ctx, query, args...)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				f, err := scanFlow(rows)
				if err != nil {
					return err
				}
				out = append(out, f)
			}
			return rows.Err()
		})
		return out, err
	})
}

func (p *PostgresRegistryAdapter) SavePromotion(ctx context.Context, pr contracts.Promotion) error {
	return instrument.ClientSpan(ctx, "db.upsert environment_management.promotions", func(ctx context.Context) error {
		gatesJSON, err := json.Marshal(pr.GatesStatus)
		if err != nil {
			return err
		}
		bgJSON, err := json.Marshal(pr.BreakGlassApprovers)
		if err != nil {
			return err
		}
		return p.withTenantTx(ctx, pr.TenantRef, func(tx *sql.Tx) error {
			_, err := tx.ExecContext(ctx, queries.QuerySavePromotion,
				pr.ID, pr.TargetEnv, pr.SourceEnv, pr.TenantRef, pr.AppRef, pr.Digest, pr.PlanHash,
				pr.Requester, pr.Approver, pr.Emergency, pr.IncidentLink, bgJSON,
				string(pr.State), gatesJSON, pr.RolloutStatus, pr.PRURL, pr.CreatedAt, pr.UpdatedAt,
			)
			return mapPGError(err)
		})
	})
}

func (p *PostgresRegistryAdapter) GetPromotion(ctx context.Context, id string) (contracts.Promotion, error) {
	return instrument.ClientSpanResult(ctx, "db.select environment_management.promotions", func(ctx context.Context) (contracts.Promotion, error) {
		return scopedRow(ctx, p, func(tx *sql.Tx, tenant string) (contracts.Promotion, error) {
			return scanPromotion(tx.QueryRowContext(ctx, queries.QueryGetPromotion, id, tenant))
		})
	})
}

func scanPromotion(row rowScanner) (contracts.Promotion, error) {
	var pr contracts.Promotion
	var state string
	var gatesJSON, bgJSON []byte
	err := row.Scan(
		&pr.ID, &pr.TargetEnv, &pr.SourceEnv, &pr.TenantRef, &pr.AppRef, &pr.Digest, &pr.PlanHash,
		&pr.Requester, &pr.Approver, &pr.Emergency, &pr.IncidentLink, &bgJSON,
		&state, &gatesJSON, &pr.RolloutStatus, &pr.PRURL, &pr.CreatedAt, &pr.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return contracts.Promotion{}, ErrRegistryNotFound
	}
	if err != nil {
		return contracts.Promotion{}, err
	}
	pr.State = contracts.PromotionState(state)
	if err := json.Unmarshal(gatesJSON, &pr.GatesStatus); err != nil {
		return contracts.Promotion{}, err
	}
	if err := json.Unmarshal(bgJSON, &pr.BreakGlassApprovers); err != nil {
		return contracts.Promotion{}, err
	}
	return pr, nil
}

func (p *PostgresRegistryAdapter) SaveAccessRequest(ctx context.Context, a contracts.AccessRequest) error {
	return instrument.ClientSpan(ctx, "db.upsert environment_management.access_requests", func(ctx context.Context) error {
		if a.TenantRef == "" {
			return sharedErrors.NewValidationError("access request tenant_ref is required")
		}
		return p.withTenantTx(ctx, a.TenantRef, func(tx *sql.Tx) error {
			_, err := tx.ExecContext(ctx, queries.QuerySaveAccessRequest,
				a.ID, a.EnvUID, a.TenantRef, a.Requester, a.Approver, a.ApprovedAt, a.Role, a.Justification, a.TicketRef,
				a.DurationSeconds, string(a.State), a.ExpiresAt, a.CreatedAt, a.UpdatedAt,
			)
			return mapPGError(err)
		})
	})
}

func (p *PostgresRegistryAdapter) GetAccessRequest(ctx context.Context, id string) (contracts.AccessRequest, error) {
	return instrument.ClientSpanResult(ctx, "db.select environment_management.access_requests", func(ctx context.Context) (contracts.AccessRequest, error) {
		return scopedRow(ctx, p, func(tx *sql.Tx, tenant string) (contracts.AccessRequest, error) {
			return scanAccessRequest(tx.QueryRowContext(ctx, queries.QueryGetAccessRequest, id, tenant))
		})
	})
}

func (p *PostgresRegistryAdapter) ListAccessRequestsByEnv(ctx context.Context, envUID string) ([]contracts.AccessRequest, error) {
	return p.queryAccessRequests(ctx, queries.QueryListAccessRequestsByEnv, envUID)
}

func (p *PostgresRegistryAdapter) PageAccessRequestsByEnv(ctx context.Context, envUID string, lastID string, limit int) ([]contracts.AccessRequest, error) {
	return p.queryAccessRequests(ctx, queries.QueryPageAccessRequestsByEnv, envUID, lastID, limit)
}

func (p *PostgresRegistryAdapter) queryAccessRequests(ctx context.Context, query, envUID string, extra ...any) ([]contracts.AccessRequest, error) {
	return instrument.ClientSpanResult(ctx, "db.select environment_management.access_requests", func(ctx context.Context) ([]contracts.AccessRequest, error) {
		var out []contracts.AccessRequest
		err := p.scoped(ctx, "", func(tx *sql.Tx, tenant string) error {
			rows, err := tx.QueryContext(ctx, query, append([]any{envUID, tenant}, extra...)...)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				a, scanErr := scanAccessRequest(rows)
				if scanErr != nil {
					return scanErr
				}
				out = append(out, a)
			}
			return rows.Err()
		})
		return out, err
	})
}

func scanAccessRequest(s rowScanner) (contracts.AccessRequest, error) {
	var a contracts.AccessRequest
	var state string
	var approvedAt sql.NullTime
	err := s.Scan(
		&a.ID, &a.EnvUID, &a.TenantRef, &a.Requester, &a.Approver, &approvedAt, &a.Role,
		&a.Justification, &a.TicketRef, &a.DurationSeconds, &state, &a.ExpiresAt, &a.CreatedAt, &a.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return contracts.AccessRequest{}, ErrRegistryNotFound
	}
	a.State = contracts.AccessGrantState(state)
	a.ApprovedAt = nullableTimePtr(approvedAt)
	return a, err
}

func (p *PostgresRegistryAdapter) SaveOperation(ctx context.Context, op contracts.OperationLedgerEntry) error {
	return instrument.ClientSpan(ctx, "db.upsert environment_management.operation_ledger", func(ctx context.Context) error {
		return p.withTenantTx(ctx, op.TenantRef, func(tx *sql.Tx) error {
			_, err := tx.ExecContext(ctx, queries.QuerySaveOperation,
				op.ID, op.EnvUID, op.TenantRef, op.IdempotencyKey, op.OperationType,
				op.ExternalOpName, op.Step, op.PlanHash, op.Status, op.ErrorMessage, op.RequestID, op.CreatedAt, op.UpdatedAt,
			)
			return mapPGError(err)
		})
	})
}

func (p *PostgresRegistryAdapter) GetOperationByKey(ctx context.Context, idempotencyKey string) (contracts.OperationLedgerEntry, error) {
	return instrument.ClientSpanResult(ctx, "db.select environment_management.operation_ledger", func(ctx context.Context) (contracts.OperationLedgerEntry, error) {
		return scopedRow(ctx, p, func(tx *sql.Tx, tenant string) (contracts.OperationLedgerEntry, error) {
			var op contracts.OperationLedgerEntry
			err := tx.QueryRowContext(ctx, queries.QueryGetOperationByKey, idempotencyKey, tenant).Scan(
				&op.ID, &op.EnvUID, &op.TenantRef, &op.IdempotencyKey, &op.OperationType,
				&op.ExternalOpName, &op.Step, &op.PlanHash, &op.Status, &op.ErrorMessage, &op.RequestID, &op.CreatedAt, &op.UpdatedAt,
			)
			if errors.Is(err, sql.ErrNoRows) {
				return contracts.OperationLedgerEntry{}, ErrRegistryNotFound
			}
			return op, err
		})
	})
}

func execAppendOutboxTx(ctx context.Context, tx *sql.Tx, tenant string, ev contracts.OutboxEvent) error {
	return instrument.Span(ctx, contracts.SpanOutboxAppend, func(ctx context.Context) error {
		instrument.InjectMap(ctx, ev.Headers)
		instrument.AddEvent(ctx, contracts.EventOutboxAppended, attribute.String(contracts.AttrEventType, ev.EventType), attribute.String(contracts.AttrEventID, ev.ID))
		hdrJSON, err := json.Marshal(ev.Headers)
		if err != nil {
			return err
		}
		_, execErr := tx.ExecContext(ctx, queries.QueryAppendOutbox,
			ev.ID, tenant, ev.AggregateType, ev.AggregateID, ev.AggregateVersion,
			ev.EventType, ev.SchemaVersion, ev.Payload, hdrJSON, ev.OccurredAt, ev.PublishedAt,
		)
		return mapPGError(execErr)
	})
}

func (p *PostgresRegistryAdapter) SaveEnvironmentWithOutbox(ctx context.Context, env contracts.Environment, ev contracts.OutboxEvent) error {
	return instrument.ClientSpan(ctx, "db.upsert_outbox environment_management.environments", func(ctx context.Context) error {
		encoded, err := encodeEnvFields(env)
		if err != nil {
			return err
		}
		return p.scoped(ctx, env.TenantRef, func(tx *sql.Tx, tenant string) error {
			if err := execSaveEnvironmentTx(ctx, tx, env, encoded); err != nil {
				return err
			}
			return execAppendOutboxTx(ctx, tx, tenant, ev)
		})
	})
}

func (p *PostgresRegistryAdapter) SaveFlowWithOutbox(ctx context.Context, f contracts.CrossEnvFlow, ev contracts.OutboxEvent) error {
	return instrument.ClientSpan(ctx, "db.upsert_outbox environment_management.cross_env_flows", func(ctx context.Context) error {
		args, err := flowArgs(f)
		if err != nil {
			return err
		}
		return p.scoped(ctx, f.TenantRef, func(tx *sql.Tx, tenant string) error {
			if _, execErr := tx.ExecContext(ctx, queries.QuerySaveFlow, args...); execErr != nil {
				return mapPGError(execErr)
			}
			return execAppendOutboxTx(ctx, tx, tenant, ev)
		})
	})
}

func (p *PostgresRegistryAdapter) SavePromotionWithOutbox(ctx context.Context, pr contracts.Promotion, ev contracts.OutboxEvent) error {
	return instrument.ClientSpan(ctx, "db.upsert_outbox environment_management.promotions", func(ctx context.Context) error {
		gatesJSON, bgJSON, err := marshalPromotionFields(pr)
		if err != nil {
			return err
		}
		return p.scoped(ctx, pr.TenantRef, func(tx *sql.Tx, tenant string) error {
			if _, execErr := tx.ExecContext(ctx, queries.QuerySavePromotion,
				pr.ID, pr.TargetEnv, pr.SourceEnv, pr.TenantRef, pr.AppRef, pr.Digest, pr.PlanHash,
				pr.Requester, pr.Approver, pr.Emergency, pr.IncidentLink, bgJSON,
				string(pr.State), gatesJSON, pr.RolloutStatus, pr.PRURL, pr.CreatedAt, pr.UpdatedAt,
			); execErr != nil {
				return mapPGError(execErr)
			}
			return execAppendOutboxTx(ctx, tx, tenant, ev)
		})
	})
}

func (p *PostgresRegistryAdapter) SaveOperationWithOutbox(ctx context.Context, op contracts.OperationLedgerEntry, ev contracts.OutboxEvent) error {
	return instrument.ClientSpan(ctx, "db.upsert_outbox environment_management.operation_ledger", func(ctx context.Context) error {
		return p.scoped(ctx, op.TenantRef, func(tx *sql.Tx, tenant string) error {
			if _, execErr := tx.ExecContext(ctx, queries.QuerySaveOperation,
				op.ID, op.EnvUID, op.TenantRef, op.IdempotencyKey, op.OperationType,
				op.ExternalOpName, op.Step, op.PlanHash, op.Status, op.ErrorMessage, op.RequestID, op.CreatedAt, op.UpdatedAt,
			); execErr != nil {
				return mapPGError(execErr)
			}
			return execAppendOutboxTx(ctx, tx, tenant, ev)
		})
	})
}

func marshalPromotionFields(pr contracts.Promotion) ([]byte, []byte, error) {
	gatesJSON, err := json.Marshal(pr.GatesStatus)
	if err != nil {
		return nil, nil, err
	}
	bgJSON, err := json.Marshal(pr.BreakGlassApprovers)
	return gatesJSON, bgJSON, err
}

func (p *PostgresRegistryAdapter) AppendOutbox(ctx context.Context, ev contracts.OutboxEvent) error {
	return instrument.ClientSpan(ctx, "db.insert environment_management.outbox", func(ctx context.Context) error {
		return p.scoped(ctx, ev.Headers["tenant_id"], func(tx *sql.Tx, tenant string) error {
			return execAppendOutboxTx(ctx, tx, tenant, ev)
		})
	})
}

func (p *PostgresRegistryAdapter) ListOutbox(ctx context.Context) ([]contracts.OutboxEvent, error) {
	return p.queryOutbox(ctx, queries.QueryListOutbox)
}

func (p *PostgresRegistryAdapter) GetOutbox(ctx context.Context, tenantRef, id string) (contracts.OutboxEvent, error) {
	events, err := p.queryOutbox(db.WithPlatformScope(ctx), queries.QueryGetOutbox, id, tenantRef)
	if err != nil {
		return contracts.OutboxEvent{}, err
	}
	if len(events) == 0 {
		return contracts.OutboxEvent{}, ErrRegistryNotFound
	}
	return events[0], nil
}

func (p *PostgresRegistryAdapter) queryOutbox(ctx context.Context, query string, args ...any) ([]contracts.OutboxEvent, error) {
	return instrument.ClientSpanResult(ctx, "db.select environment_management.outbox", func(ctx context.Context) ([]contracts.OutboxEvent, error) {
		var out []contracts.OutboxEvent
		err := p.scoped(ctx, "", func(tx *sql.Tx, _ string) error {
			rows, err := tx.QueryContext(ctx, query, args...)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				var ev contracts.OutboxEvent
				var hdrJSON []byte
				var pubAt sql.NullTime
				if err := rows.Scan(&ev.ID, &ev.AggregateType, &ev.AggregateID, &ev.AggregateVersion, &ev.EventType, &ev.SchemaVersion, &ev.Payload, &hdrJSON, &ev.OccurredAt, &pubAt); err != nil {
					return err
				}
				if pubAt.Valid {
					t := pubAt.Time
					ev.PublishedAt = &t
				}
				if err := decodeStored(hdrJSON, &ev.Headers); err != nil {
					return err
				}
				out = append(out, ev)
			}
			return rows.Err()
		})
		return out, err
	})
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanEnvClass(s rowScanner) (contracts.EnvironmentClass, error) {
	var c contracts.EnvironmentClass
	var regionsJSON, vpcJSON, approversJSON, kmsJSON, freezeJSON []byte
	var ttlMax sql.NullInt64
	err := s.Scan(
		&c.ID, &c.Name, &c.FolderID, &regionsJSON, &c.PerimeterID, &vpcJSON,
		&approversJSON, &c.FreezeCalendarRef, &freezeJSON, &ttlMax, &c.DataPolicy,
		&c.GuardrailBundleVersion, &c.MaxQuotaPerTenant, &c.TFStateBucket, &kmsJSON,
		&c.Version, &c.EffectiveFrom, &c.CreatedAt, &c.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return contracts.EnvironmentClass{}, ErrRegistryNotFound
	}
	if err != nil {
		return contracts.EnvironmentClass{}, err
	}
	return decodeEnvClassTail(c, ttlMax, [][]byte{regionsJSON, vpcJSON, approversJSON, kmsJSON, freezeJSON})
}

func decodeEnvClassTail(c contracts.EnvironmentClass, ttlMax sql.NullInt64, raw [][]byte) (contracts.EnvironmentClass, error) {
	if ttlMax.Valid {
		v := ttlMax.Int64
		c.TTLMaxSeconds = &v
	}
	if err := json.Unmarshal(raw[0], &c.AllowedRegions); err != nil {
		return contracts.EnvironmentClass{}, err
	}
	if err := json.Unmarshal(raw[1], &c.SharedVPCHostByRegion); err != nil {
		return contracts.EnvironmentClass{}, err
	}
	if err := json.Unmarshal(raw[2], &c.ApproverRoles); err != nil {
		return contracts.EnvironmentClass{}, err
	}
	if err := decodeStored(raw[3], &c.TFStateKMSKeyByRegion); err != nil {
		return contracts.EnvironmentClass{}, err
	}
	if err := decodeStored(raw[4], &c.FreezeWindows); err != nil {
		return contracts.EnvironmentClass{}, err
	}
	return c, nil
}

func scanEnvType(s rowScanner) (contracts.EnvironmentType, error) {
	var t contracts.EnvironmentType
	var promJSON, gatesJSON, apisJSON []byte
	err := s.Scan(&t.ID, &t.Name, &t.ClassRef, &promJSON, &gatesJSON, &apisJSON, &t.AllowEmergency, &t.Version, &t.EffectiveFrom, &t.CreatedAt, &t.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return contracts.EnvironmentType{}, ErrRegistryNotFound
	}
	if err != nil {
		return contracts.EnvironmentType{}, err
	}
	if err := json.Unmarshal(promJSON, &t.PromotionFrom); err != nil {
		return contracts.EnvironmentType{}, err
	}
	if err := json.Unmarshal(gatesJSON, &t.Gates); err != nil {
		return contracts.EnvironmentType{}, err
	}
	if err := json.Unmarshal(apisJSON, &t.RequiredAPIs); err != nil {
		return contracts.EnvironmentType{}, err
	}
	return t, nil
}

func scanEnvironment(s rowScanner) (contracts.Environment, error) {
	var env contracts.Environment
	var mode, state string
	var regJSON, projJSON, numJSON, cidrJSON, kmsJSON, idJSON, dcJSON, findJSON []byte
	var reapAt sql.NullTime
	err := s.Scan(
		&env.EnvUID, &env.TenantRef, &env.AppRef, &env.TypeRef, &env.ClassRef, &mode,
		&regJSON, &projJSON, &numJSON, &cidrJSON, &kmsJSON, &idJSON, &dcJSON, &env.BillingAccount, &state,
		&env.PostureStatus, &env.RetentionDecision, &env.TerraformStack, &reapAt, &findJSON,
		&env.Version, &env.CreatedAt, &env.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return contracts.Environment{}, ErrRegistryNotFound
	}
	if err != nil {
		return contracts.Environment{}, err
	}
	env.Mode = contracts.EnvironmentMode(mode)
	env.State = contracts.EnvironmentState(state)
	if reapAt.Valid {
		t := reapAt.Time
		env.ReapAt = &t
	}
	return decodeEnvSlices(env, [][]byte{regJSON, projJSON, numJSON, cidrJSON, kmsJSON, idJSON, dcJSON, findJSON})
}

func decodeEnvSlices(env contracts.Environment, raw [][]byte) (contracts.Environment, error) {
	targets := []any{&env.Regions, &env.ProjectIDs, &env.ProjectNumbers, &env.SubnetCIDRs, &env.KMSKeys, &env.Identities, &env.DataClasses, &env.AuditFindings}
	for i, target := range targets {
		if err := decodeStored(raw[i], target); err != nil {
			return contracts.Environment{}, err
		}
	}
	return env, nil
}

func decodeStored(raw []byte, target any) error {
	if len(raw) == 0 {
		return nil
	}
	return instrument.FromExternal(json.Unmarshal(raw, target))
}

func scanPreview(s rowScanner) (contracts.EphemeralPreview, error) {
	var pr contracts.EphemeralPreview
	var state string
	err := s.Scan(&pr.ID, &pr.TenantRef, &pr.AppRef, &pr.PRRef, &pr.EnvUID, &pr.Namespace, &pr.DNSRecord, &pr.TTLSeconds, &pr.ReapAt, &state, &pr.CreatedAt, &pr.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return contracts.EphemeralPreview{}, ErrRegistryNotFound
	}
	pr.State = contracts.EnvironmentState(state)
	return pr, err
}

func scanFlow(s rowScanner) (contracts.CrossEnvFlow, error) {
	var f contracts.CrossEnvFlow
	var kind, state string
	var svcJSON, methodsJSON, idsJSON, ctrlJSON []byte
	var approvedAt, dryRunAt, soakUntil sql.NullTime
	err := s.Scan(
		&f.ID, &f.TenantRef, &f.SourceEnv, &f.TargetEnv, &kind, &svcJSON, &methodsJSON, &idsJSON,
		&f.Direction, &state, &ctrlJSON, &f.Approver, &approvedAt, &dryRunAt, &soakUntil, &f.ExpiresAt, &f.CreatedAt, &f.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return contracts.CrossEnvFlow{}, ErrRegistryNotFound
	}
	if err != nil {
		return contracts.CrossEnvFlow{}, err
	}
	f.Kind = contracts.FlowKind(kind)
	f.State = contracts.FlowState(state)
	f.ApprovedAt = nullableTimePtr(approvedAt)
	f.DryRunStartedAt = nullableTimePtr(dryRunAt)
	f.SoakUntil = nullableTimePtr(soakUntil)
	targets := []any{&f.Services, &f.Methods, &f.Identities, &f.RenderedControls}
	for i, raw := range [][]byte{svcJSON, methodsJSON, idsJSON, ctrlJSON} {
		if err := decodeStored(raw, targets[i]); err != nil {
			return contracts.CrossEnvFlow{}, err
		}
	}
	return f, nil
}

func nullableTimePtr(nt sql.NullTime) *time.Time {
	if !nt.Valid {
		return nil
	}
	t := nt.Time
	return &t
}

type PostgresEdgeSettingsStore struct{ db *sql.DB }

func NewPostgresEdgeSettingsStore(pool *sql.DB) *PostgresEdgeSettingsStore {
	return &PostgresEdgeSettingsStore{db: pool}
}

func (s *PostgresEdgeSettingsStore) within(ctx context.Context, tenantRef string, fn func(*sql.Tx) error) error {
	return instrument.ClientSpan(ctx, contracts.SpanEdgeSettingsTx, func(spanCtx context.Context) error {
		return s.tenantTx(spanCtx, tenantRef, fn)
	}, repositoryTxAttrs()...)
}

func (s *PostgresEdgeSettingsStore) tenantTx(ctx context.Context, tenantRef string, fn func(*sql.Tx) error) error {
	tx, err := db.BeginFeatureTx(ctx, s.db, db.FeatureTxScope{Schema: registrySchema, Role: registryRole, TenantID: tenantRef})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := fn(tx); err != nil {
		return err
	}
	return effect.Commit(ctx, tx)
}

func (s *PostgresEdgeSettingsStore) LoadEdgeSettings(ctx context.Context, tenantRef string) (contracts.EdgeSettings, error) {
	return instrument.ClientSpanResult(ctx, "db.select environment_management.edge_settings", func(ctx context.Context) (contracts.EdgeSettings, error) {
		var out contracts.EdgeSettings
		err := s.within(ctx, tenantRef, func(tx *sql.Tx) error {
			err := tx.QueryRowContext(ctx, queries.LoadEdgeSettingsSQL, tenantRef).Scan(&out.DNSProjectID, &out.DNSZone, &out.IAPBackendService)
			if errors.Is(err, sql.ErrNoRows) {
				return nil
			}
			return err
		})
		return out, err
	})
}

func (s *PostgresEdgeSettingsStore) SaveEdgeSettings(ctx context.Context, tenantRef, actor string, in contracts.EdgeSettings) error {
	return instrument.ClientSpan(ctx, "db.upsert environment_management.edge_settings", func(ctx context.Context) error {
		return s.within(ctx, tenantRef, func(tx *sql.Tx) error {
			_, err := tx.ExecContext(ctx, queries.SaveEdgeSettingsSQL, tenantRef, in.DNSProjectID, in.DNSZone, in.IAPBackendService, actor)
			return err
		})
	})
}

var errNoOutboxDestination = errors.New("environment-management outbox has no destination")

type OutboxSink struct {
	Broker messaging.Sink
	Alerts ports.ControlPlanePort
	Rows   ports.EnvironmentRegistryRepositoryPort
}

func (s OutboxSink) Publish(ctx context.Context, ev messaging.Event) error {
	if s.Broker == nil && s.Alerts == nil {
		return errNoOutboxDestination
	}
	if s.Broker != nil {
		if err := s.Broker.Publish(ctx, ev); err != nil {
			return err
		}
	}
	if s.Alerts == nil {
		return nil
	}
	row, err := s.Rows.GetOutbox(ctx, ev.TenantID, ev.ID)
	if err != nil {
		return err
	}
	return s.Alerts.PublishAlertEvent(ctx, row)
}

/*
ALGORITHM & ARCHITECTURE BLUEPRINT: POSTGRES REGISTRY ADAPTER (V.3 role 11)

 1. Role:
    - Concrete PostgreSQL implementation of EnvironmentRegistryRepositoryPort using database/sql
      with transaction-scoped RLS tenant context (app.current_tenant), operation ledger, and outbox.
 2. Invariants:
    - Sets app.current_tenant in transaction before tenant-scoped operations; zero inline comments below header.
*/
package adapters

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"internal-developer-platform/src/features/environment-management/internal/contracts"
	"internal-developer-platform/src/features/environment-management/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

var ErrRegistryNotFound = errors.New("registry record not found")

type PostgresRegistryAdapter struct {
	db *sql.DB
}

func NewPostgresRegistryAdapter(db *sql.DB) *PostgresRegistryAdapter {
	return &PostgresRegistryAdapter{db: db}
}

func (p *PostgresRegistryAdapter) withTenantTx(ctx context.Context, tenantID string, fn func(tx *sql.Tx) error) error {
	tx, err := p.db.BeginTx(ctx, nil)
	if err != nil {
		return sharedErrors.NewInternalError(err.Error())
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, queries.QuerySetCurrentTenant, tenantID); err != nil {
		return sharedErrors.NewInternalError(err.Error())
	}
	if err := fn(tx); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return sharedErrors.NewInternalError(err.Error())
	}
	return nil
}

func (p *PostgresRegistryAdapter) UpsertEnvClass(ctx context.Context, c contracts.EnvironmentClass) error {
	return instrument.ClientSpan(ctx, "db.upsert environment_management.env_classes", func(ctx context.Context) error {
		regJSON, vpcJSON, appJSON, kmsJSON, freezeJSON, err := marshalClassJSON(c)
		if err != nil {
			return err
		}
		_, err = p.db.ExecContext(ctx, queries.QueryUpsertEnvClass,
			c.ID, c.Name, c.FolderID, regJSON, c.PerimeterID, vpcJSON,
			appJSON, c.FreezeCalendarRef, freezeJSON, c.TTLMaxSeconds, c.DataPolicy,
			c.GuardrailBundleVersion, c.MaxQuotaPerTenant, c.TFStateBucket, kmsJSON,
			c.Version, c.EffectiveFrom, c.CreatedAt, c.UpdatedAt,
		)
		return mapPGError(err)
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
	return scanEnvClass(p.db.QueryRowContext(ctx, queries.QueryGetEnvClass, idOrName))
}

func (p *PostgresRegistryAdapter) ListEnvClasses(ctx context.Context) ([]contracts.EnvironmentClass, error) {
	rows, err := p.db.QueryContext(ctx, queries.QueryListEnvClasses)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []contracts.EnvironmentClass
	for rows.Next() {
		c, err := scanEnvClass(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (p *PostgresRegistryAdapter) UpsertEnvType(ctx context.Context, t contracts.EnvironmentType) error {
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
	_, err = p.db.ExecContext(ctx, queries.QueryUpsertEnvType,
		t.ID, t.Name, t.ClassRef, promJSON, gatesJSON, apisJSON, t.AllowEmergency,
		t.Version, t.EffectiveFrom, t.CreatedAt, t.UpdatedAt,
	)
	return mapPGError(err)
}

func (p *PostgresRegistryAdapter) GetEnvType(ctx context.Context, idOrName string) (contracts.EnvironmentType, error) {
	return scanEnvType(p.db.QueryRowContext(ctx, queries.QueryGetEnvType, idOrName))
}

func (p *PostgresRegistryAdapter) ListEnvTypes(ctx context.Context) ([]contracts.EnvironmentType, error) {
	rows, err := p.db.QueryContext(ctx, queries.QueryListEnvTypes)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []contracts.EnvironmentType
	for rows.Next() {
		t, err := scanEnvType(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (p *PostgresRegistryAdapter) SaveEnvironment(ctx context.Context, env contracts.Environment) error {
	return instrument.ClientSpan(ctx, "db.upsert environment_management.environments", func(ctx context.Context) error {
		encoded, err := encodeEnvFields(env)
		if err != nil {
			return err
		}
		return p.withTenantTx(ctx, env.TenantRef, func(tx *sql.Tx) error {
			_, execErr := tx.ExecContext(ctx, queries.QuerySaveEnvironment,
				env.EnvUID, env.TenantRef, env.AppRef, env.TypeRef, env.ClassRef, string(env.Mode),
				encoded.regions, encoded.projects, encoded.numbers, encoded.cidrs, encoded.kmsKeys,
				encoded.identities, encoded.dataClasses, env.BillingAccount, string(env.State), env.PostureStatus,
				env.RetentionDecision, env.TerraformStack, env.ReapAt, encoded.findings,
				env.Version, env.CreatedAt, env.UpdatedAt,
			)
			return mapPGError(execErr)
		})
	})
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
		return scanEnvironment(p.db.QueryRowContext(ctx, queries.QueryGetEnvironment, envUID))
	})
}

func (p *PostgresRegistryAdapter) ListEnvironments(ctx context.Context, tenantRef string) ([]contracts.Environment, error) {
	var out []contracts.Environment
	err := p.withTenantTx(ctx, tenantRef, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, queries.QueryListEnvironments, tenantRef)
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
}

func (p *PostgresRegistryAdapter) CountActiveEnvironmentsByTenantClass(ctx context.Context, tenantRef, classRef string) (int, error) {
	var count int
	err := p.withTenantTx(ctx, tenantRef, func(tx *sql.Tx) error {
		return tx.QueryRowContext(ctx, queries.QueryCountActiveEnvsByTenantClass, tenantRef, classRef).Scan(&count)
	})
	return count, err
}

func (p *PostgresRegistryAdapter) IsProjectIDRetired(ctx context.Context, projectID string) (bool, error) {
	var exists bool
	err := p.db.QueryRowContext(ctx, queries.QueryIsProjectIDRetired, projectID).Scan(&exists)
	return exists, err
}

func (p *PostgresRegistryAdapter) RetireProjectID(ctx context.Context, projectID string, retiredAt time.Time) error {
	_, err := p.db.ExecContext(ctx, queries.QueryRetireProjectID, projectID, retiredAt)
	return err
}

func (p *PostgresRegistryAdapter) SavePreview(ctx context.Context, pr contracts.EphemeralPreview) error {
	return p.withTenantTx(ctx, pr.TenantRef, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, queries.QuerySavePreview,
			pr.ID, pr.TenantRef, pr.AppRef, pr.PRRef, pr.EnvUID, pr.Namespace, pr.DNSRecord,
			pr.TTLSeconds, pr.ReapAt, string(pr.State), pr.CreatedAt, pr.UpdatedAt,
		)
		return mapPGError(err)
	})
}

func (p *PostgresRegistryAdapter) GetPreview(ctx context.Context, id string) (contracts.EphemeralPreview, error) {
	return scanPreview(p.db.QueryRowContext(ctx, queries.QueryGetPreview, id))
}

func (p *PostgresRegistryAdapter) GetPreviewByKey(ctx context.Context, tenantRef, appRef, prRef string) (contracts.EphemeralPreview, error) {
	var out contracts.EphemeralPreview
	err := p.withTenantTx(ctx, tenantRef, func(tx *sql.Tx) error {
		pr, scanErr := scanPreview(tx.QueryRowContext(ctx, queries.QueryGetPreviewByKey, tenantRef, appRef, prRef))
		out = pr
		return scanErr
	})
	return out, err
}

func (p *PostgresRegistryAdapter) CountActivePreviewsByTenant(ctx context.Context, tenantRef string) (int, error) {
	var count int
	err := p.withTenantTx(ctx, tenantRef, func(tx *sql.Tx) error {
		return tx.QueryRowContext(ctx, queries.QueryCountActivePreviewsByTenant, tenantRef).Scan(&count)
	})
	return count, err
}

func (p *PostgresRegistryAdapter) ListExpiredPreviews(ctx context.Context, now time.Time) ([]contracts.EphemeralPreview, error) {
	return instrument.ClientSpanResult(ctx, "db.select environment_management.ephemeral_previews", func(dbCtx context.Context) ([]contracts.EphemeralPreview, error) {
		rows, err := p.db.QueryContext(dbCtx, queries.QueryListExpiredPreviews, now)
		if err != nil {
			return nil, instrument.FromExternal(err)
		}
		defer rows.Close()
		var out []contracts.EphemeralPreview
		for rows.Next() {
			pr, err := scanPreview(rows)
			if err != nil {
				return nil, instrument.FromExternal(err)
			}
			out = append(out, pr)
		}
		return out, instrument.FromExternal(rows.Err())
	})
}

func (p *PostgresRegistryAdapter) SaveFlow(ctx context.Context, f contracts.CrossEnvFlow) error {
	svcJSON, err := json.Marshal(f.Services)
	if err != nil {
		return err
	}
	methodsJSON, err := json.Marshal(f.Methods)
	if err != nil {
		return err
	}
	idsJSON, err := json.Marshal(f.Identities)
	if err != nil {
		return err
	}
	ctrlJSON, err := json.Marshal(f.RenderedControls)
	if err != nil {
		return err
	}
	_, err = p.db.ExecContext(ctx, queries.QuerySaveFlow,
		f.ID, f.SourceEnv, f.TargetEnv, f.TenantRef, string(f.Kind), svcJSON, methodsJSON, idsJSON,
		f.Direction, string(f.State), ctrlJSON, f.Approver, f.ApprovedAt, f.DryRunStartedAt, f.SoakUntil, f.ExpiresAt, f.CreatedAt, f.UpdatedAt,
	)
	return mapPGError(err)
}

func (p *PostgresRegistryAdapter) GetFlow(ctx context.Context, id string) (contracts.CrossEnvFlow, error) {
	return scanFlow(p.db.QueryRowContext(ctx, queries.QueryGetFlow, id))
}

func (p *PostgresRegistryAdapter) ListFlowsByEnv(ctx context.Context, envUID string) ([]contracts.CrossEnvFlow, error) {
	return p.queryFlows(ctx, queries.QueryListFlowsByEnv, envUID)
}

func (p *PostgresRegistryAdapter) ListExpiringFlows(ctx context.Context, warnBefore time.Time) ([]contracts.CrossEnvFlow, error) {
	return p.queryFlows(ctx, queries.QueryListExpiringFlows, warnBefore)
}

func (p *PostgresRegistryAdapter) ListDryRunFlowsReadyToPromote(ctx context.Context, now time.Time) ([]contracts.CrossEnvFlow, error) {
	return p.queryFlows(ctx, queries.QueryListSoakedFlows, now)
}

func (p *PostgresRegistryAdapter) ListActiveFlows(ctx context.Context) ([]contracts.CrossEnvFlow, error) {
	return p.queryFlows(ctx, queries.QueryListActiveFlows)
}

func (p *PostgresRegistryAdapter) AllocateRegionCIDR(ctx context.Context, tenantRef, classRef, region, envUID string) (string, error) {
	return instrument.ClientSpanResult(ctx, "db.upsert environment_management.cidr_allocations", func(dbCtx context.Context) (string, error) {
		var allocated string
		err := p.withTenantTx(dbCtx, tenantRef, func(tx *sql.Tx) error {
			rows, qErr := tx.QueryContext(dbCtx, queries.QueryListAllocatedCIDRs, classRef, region)
			if qErr != nil {
				return instrument.FromExternal(qErr)
			}
			used := make(map[string]bool)
			for rows.Next() {
				var c string
				if err := rows.Scan(&c); err == nil {
					used[c] = true
				}
			}
			_ = rows.Close()
			allocated = NextFreeRegionCIDR(used, classRef, region)
			_, insErr := tx.ExecContext(dbCtx, queries.QueryInsertAllocatedCIDR,
				UUIDGenerator{}.NewID(), tenantRef, classRef, region, envUID, allocated, time.Now().UTC(),
			)
			return mapPGError(insErr)
		})
		return allocated, err
	})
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

func (p *PostgresRegistryAdapter) queryFlows(ctx context.Context, query string, args ...any) ([]contracts.CrossEnvFlow, error) {
	rows, err := p.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []contracts.CrossEnvFlow
	for rows.Next() {
		f, err := scanFlow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

func (p *PostgresRegistryAdapter) SavePromotion(ctx context.Context, pr contracts.Promotion) error {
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
}

func (p *PostgresRegistryAdapter) GetPromotion(ctx context.Context, id string) (contracts.Promotion, error) {
	var pr contracts.Promotion
	var state string
	var gatesJSON, bgJSON []byte
	err := p.db.QueryRowContext(ctx, queries.QueryGetPromotion, id).Scan(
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
	_, err := p.db.ExecContext(ctx, queries.QuerySaveAccessRequest,
		a.ID, a.EnvUID, "", a.Requester, a.Approver, a.ApprovedAt, a.Role, a.Justification, a.TicketRef,
		a.DurationSeconds, string(a.State), a.ExpiresAt, a.CreatedAt, a.UpdatedAt,
	)
	return mapPGError(err)
}

func (p *PostgresRegistryAdapter) GetAccessRequest(ctx context.Context, id string) (contracts.AccessRequest, error) {
	return scanAccessRequest(p.db.QueryRowContext(ctx, queries.QueryGetAccessRequest, id))
}

func (p *PostgresRegistryAdapter) ListAccessRequestsByEnv(ctx context.Context, envUID string) ([]contracts.AccessRequest, error) {
	rows, err := p.db.QueryContext(ctx, queries.QueryListAccessRequestsByEnv, envUID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []contracts.AccessRequest
	for rows.Next() {
		a, scanErr := scanAccessRequest(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func scanAccessRequest(s rowScanner) (contracts.AccessRequest, error) {
	var a contracts.AccessRequest
	var state string
	var approvedAt sql.NullTime
	err := s.Scan(
		&a.ID, &a.EnvUID, &a.Requester, &a.Approver, &approvedAt, &a.Role,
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
	return p.withTenantTx(ctx, op.TenantRef, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, queries.QuerySaveOperation,
			op.ID, op.EnvUID, op.TenantRef, op.IdempotencyKey, op.OperationType,
			op.ExternalOpName, op.Step, op.PlanHash, op.Status, op.ErrorMessage, op.RequestID, op.CreatedAt, op.UpdatedAt,
		)
		return mapPGError(err)
	})
}

func (p *PostgresRegistryAdapter) GetOperationByKey(ctx context.Context, idempotencyKey string) (contracts.OperationLedgerEntry, error) {
	var op contracts.OperationLedgerEntry
	err := p.db.QueryRowContext(ctx, queries.QueryGetOperationByKey, idempotencyKey).Scan(
		&op.ID, &op.EnvUID, &op.TenantRef, &op.IdempotencyKey, &op.OperationType,
		&op.ExternalOpName, &op.Step, &op.PlanHash, &op.Status, &op.ErrorMessage, &op.RequestID, &op.CreatedAt, &op.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return contracts.OperationLedgerEntry{}, ErrRegistryNotFound
	}
	return op, err
}

func (p *PostgresRegistryAdapter) AppendOutbox(ctx context.Context, ev contracts.OutboxEvent) error {
	hdrJSON, err := json.Marshal(ev.Headers)
	if err != nil {
		return err
	}
	tenant := ev.Headers["tenant_id"]
	return p.withTenantTx(ctx, tenant, func(tx *sql.Tx) error {
		_, execErr := tx.ExecContext(ctx, queries.QueryAppendOutbox,
			ev.ID, tenant, ev.AggregateType, ev.AggregateID, ev.AggregateVersion,
			ev.EventType, ev.SchemaVersion, ev.Payload, hdrJSON, ev.OccurredAt, ev.PublishedAt,
		)
		return mapPGError(execErr)
	})
}

func (p *PostgresRegistryAdapter) ListOutbox(ctx context.Context) ([]contracts.OutboxEvent, error) {
	return p.queryOutbox(ctx, queries.QueryListOutbox)
}

func (p *PostgresRegistryAdapter) ListPendingOutbox(ctx context.Context, limit int) ([]contracts.OutboxEvent, error) {
	if limit <= 0 {
		limit = 50
	}
	return p.queryOutbox(ctx, queries.QueryListPendingOutbox, limit)
}

func (p *PostgresRegistryAdapter) MarkOutboxPublished(ctx context.Context, id string, publishedAt time.Time) error {
	_, err := p.db.ExecContext(ctx, queries.QueryMarkOutboxPublished, id, publishedAt)
	return mapPGError(err)
}

func (p *PostgresRegistryAdapter) queryOutbox(ctx context.Context, query string, args ...any) ([]contracts.OutboxEvent, error) {
	rows, err := p.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []contracts.OutboxEvent
	for rows.Next() {
		var ev contracts.OutboxEvent
		var hdrJSON []byte
		var pubAt sql.NullTime
		if err := rows.Scan(&ev.ID, &ev.AggregateType, &ev.AggregateID, &ev.AggregateVersion, &ev.EventType, &ev.SchemaVersion, &ev.Payload, &hdrJSON, &ev.OccurredAt, &pubAt); err != nil {
			return nil, err
		}
		if pubAt.Valid {
			t := pubAt.Time
			ev.PublishedAt = &t
		}
		_ = json.Unmarshal(hdrJSON, &ev.Headers)
		out = append(out, ev)
	}
	return out, rows.Err()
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
	_ = json.Unmarshal(raw[3], &c.TFStateKMSKeyByRegion)
	_ = json.Unmarshal(raw[4], &c.FreezeWindows)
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
	return decodeEnvSlices(env, [][]byte{regJSON, projJSON, numJSON, cidrJSON, kmsJSON, idJSON, dcJSON, findJSON}), nil
}

func decodeEnvSlices(env contracts.Environment, raw [][]byte) contracts.Environment {
	_ = json.Unmarshal(raw[0], &env.Regions)
	_ = json.Unmarshal(raw[1], &env.ProjectIDs)
	_ = json.Unmarshal(raw[2], &env.ProjectNumbers)
	_ = json.Unmarshal(raw[3], &env.SubnetCIDRs)
	_ = json.Unmarshal(raw[4], &env.KMSKeys)
	_ = json.Unmarshal(raw[5], &env.Identities)
	_ = json.Unmarshal(raw[6], &env.DataClasses)
	_ = json.Unmarshal(raw[7], &env.AuditFindings)
	return env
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
	_ = json.Unmarshal(svcJSON, &f.Services)
	_ = json.Unmarshal(methodsJSON, &f.Methods)
	_ = json.Unmarshal(idsJSON, &f.Identities)
	_ = json.Unmarshal(ctrlJSON, &f.RenderedControls)
	return f, nil
}

func nullableTimePtr(nt sql.NullTime) *time.Time {
	if !nt.Valid {
		return nil
	}
	t := nt.Time
	return &t
}

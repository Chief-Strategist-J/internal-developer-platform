/*
ALGORITHM & ARCHITECTURE BLUEPRINT: POSTGRES REGISTRY ADAPTER (V.3 role 09)

 1. Role:
    - Concrete PostgreSQL implementation of EnvironmentRegistryRepositoryPort using database/sql.
 2. Invariants:
    - Zero inline comments below this header.
*/
package adapters

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"internal-developer-platform/src/features/environment-management/internal/contracts"
	"internal-developer-platform/src/features/environment-management/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/observability/instrument"
)

type PostgresRegistryAdapter struct {
	db *sql.DB
}

func NewPostgresRegistryAdapter(db *sql.DB) *PostgresRegistryAdapter {
	return &PostgresRegistryAdapter{db: db}
}

func (p *PostgresRegistryAdapter) UpsertEnvClass(ctx context.Context, c contracts.EnvironmentClass) error {
	return instrument.ClientSpan(ctx, "db.upsert environment_management.env_classes", func(ctx context.Context) error {
		regionsJSON, err := json.Marshal(c.AllowedRegions)
		if err != nil {
			return err
		}
		vpcJSON, err := json.Marshal(c.SharedVPCHostByRegion)
		if err != nil {
			return err
		}
		approversJSON, err := json.Marshal(c.ApproverRoles)
		if err != nil {
			return err
		}
		_, err = p.db.ExecContext(ctx, queries.QueryUpsertEnvClass,
			c.ID, c.Name, c.FolderID, regionsJSON, c.PerimeterID, vpcJSON,
			approversJSON, c.FreezeCalendarRef, c.TTLMaxSeconds, c.DataPolicy,
			c.GuardrailBundleVersion, c.Version, c.EffectiveFrom, c.CreatedAt, c.UpdatedAt,
		)
		return err
	})
}

func (p *PostgresRegistryAdapter) GetEnvClass(ctx context.Context, idOrName string) (contracts.EnvironmentClass, error) {
	row := p.db.QueryRowContext(ctx, queries.QueryGetEnvClass, idOrName)
	return scanEnvClass(row)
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
	_, err = p.db.ExecContext(ctx, queries.QueryUpsertEnvType,
		t.ID, t.Name, t.ClassRef, promJSON, gatesJSON, t.Version, t.EffectiveFrom, t.CreatedAt, t.UpdatedAt,
	)
	return err
}

func (p *PostgresRegistryAdapter) GetEnvType(ctx context.Context, idOrName string) (contracts.EnvironmentType, error) {
	row := p.db.QueryRowContext(ctx, queries.QueryGetEnvType, idOrName)
	return scanEnvType(row)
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
		regionsJSON, err := json.Marshal(env.Regions)
		if err != nil {
			return err
		}
		projectsJSON, err := json.Marshal(env.ProjectIDs)
		if err != nil {
			return err
		}
		identitiesJSON, err := json.Marshal(env.Identities)
		if err != nil {
			return err
		}
		findingsJSON, err := json.Marshal(env.AuditFindings)
		if err != nil {
			return err
		}
		_, err = p.db.ExecContext(ctx, queries.QuerySaveEnvironment,
			env.EnvUID, env.TenantRef, env.AppRef, env.TypeRef, env.ClassRef, string(env.Mode),
			regionsJSON, projectsJSON, identitiesJSON, string(env.State), env.ReapAt, findingsJSON,
			env.Version, env.CreatedAt, env.UpdatedAt,
		)
		return err
	})
}

func (p *PostgresRegistryAdapter) GetEnvironment(ctx context.Context, envUID string) (contracts.Environment, error) {
	return instrument.ClientSpanResult(ctx, "db.select environment_management.environments", func(ctx context.Context) (contracts.Environment, error) {
		row := p.db.QueryRowContext(ctx, queries.QueryGetEnvironment, envUID)
		return scanEnvironment(row)
	})
}

func (p *PostgresRegistryAdapter) ListEnvironments(ctx context.Context, tenantRef string) ([]contracts.Environment, error) {
	rows, err := p.db.QueryContext(ctx, queries.QueryListEnvironments, tenantRef)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []contracts.Environment
	for rows.Next() {
		env, err := scanEnvironment(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, env)
	}
	return out, rows.Err()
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
	_, err := p.db.ExecContext(ctx, queries.QuerySavePreview,
		pr.ID, pr.TenantRef, pr.AppRef, pr.PRRef, pr.EnvUID, pr.TTLSeconds, pr.ReapAt, string(pr.State), pr.CreatedAt, pr.UpdatedAt,
	)
	return err
}

func (p *PostgresRegistryAdapter) GetPreview(ctx context.Context, id string) (contracts.EphemeralPreview, error) {
	var pr contracts.EphemeralPreview
	var state string
	err := p.db.QueryRowContext(ctx, queries.QueryGetPreview, id).Scan(
		&pr.ID, &pr.TenantRef, &pr.AppRef, &pr.PRRef, &pr.EnvUID, &pr.TTLSeconds, &pr.ReapAt, &state, &pr.CreatedAt, &pr.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return contracts.EphemeralPreview{}, ErrRegistryNotFound
	}
	pr.State = contracts.EnvironmentState(state)
	return pr, err
}

func (p *PostgresRegistryAdapter) ListExpiredPreviews(ctx context.Context, now time.Time) ([]contracts.EphemeralPreview, error) {
	rows, err := p.db.QueryContext(ctx, queries.QueryListExpiredPreviews, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []contracts.EphemeralPreview
	for rows.Next() {
		var pr contracts.EphemeralPreview
		var state string
		if err := rows.Scan(&pr.ID, &pr.TenantRef, &pr.AppRef, &pr.PRRef, &pr.EnvUID, &pr.TTLSeconds, &pr.ReapAt, &state, &pr.CreatedAt, &pr.UpdatedAt); err != nil {
			return nil, err
		}
		pr.State = contracts.EnvironmentState(state)
		out = append(out, pr)
	}
	return out, rows.Err()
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
	_, err = p.db.ExecContext(ctx, queries.QuerySaveFlow,
		f.ID, f.SourceEnv, f.TargetEnv, string(f.Kind), svcJSON, methodsJSON, idsJSON, f.Direction, string(f.State), f.Approver, f.ApprovedAt, f.ExpiresAt, f.CreatedAt, f.UpdatedAt,
	)
	return err
}

func (p *PostgresRegistryAdapter) GetFlow(ctx context.Context, id string) (contracts.CrossEnvFlow, error) {
	row := p.db.QueryRowContext(ctx, queries.QueryGetFlow, id)
	return scanFlow(row)
}

func (p *PostgresRegistryAdapter) ListFlowsByEnv(ctx context.Context, envUID string) ([]contracts.CrossEnvFlow, error) {
	rows, err := p.db.QueryContext(ctx, queries.QueryListFlowsByEnv, envUID)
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
	_, err = p.db.ExecContext(ctx, queries.QuerySavePromotion,
		pr.ID, pr.TargetEnv, pr.SourceEnv, pr.Digest, pr.PlanHash, pr.Requester, pr.Approver, string(pr.State), gatesJSON, pr.RolloutStatus, pr.CreatedAt, pr.UpdatedAt,
	)
	return err
}

func (p *PostgresRegistryAdapter) GetPromotion(ctx context.Context, id string) (contracts.Promotion, error) {
	var pr contracts.Promotion
	var state string
	var gatesJSON []byte
	err := p.db.QueryRowContext(ctx, queries.QueryGetPromotion, id).Scan(
		&pr.ID, &pr.TargetEnv, &pr.SourceEnv, &pr.Digest, &pr.PlanHash, &pr.Requester, &pr.Approver, &state, &gatesJSON, &pr.RolloutStatus, &pr.CreatedAt, &pr.UpdatedAt,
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
	return pr, nil
}

func (p *PostgresRegistryAdapter) SaveAccessRequest(ctx context.Context, a contracts.AccessRequest) error {
	_, err := p.db.ExecContext(ctx, queries.QuerySaveAccessRequest,
		a.ID, a.EnvUID, a.Requester, a.Role, a.Justification, a.DurationSeconds, string(a.State), a.ExpiresAt, a.CreatedAt, a.UpdatedAt,
	)
	return err
}

func (p *PostgresRegistryAdapter) ListAccessRequestsByEnv(ctx context.Context, envUID string) ([]contracts.AccessRequest, error) {
	rows, err := p.db.QueryContext(ctx, queries.QueryListAccessRequestsByEnv, envUID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []contracts.AccessRequest
	for rows.Next() {
		var a contracts.AccessRequest
		var state string
		if err := rows.Scan(&a.ID, &a.EnvUID, &a.Requester, &a.Role, &a.Justification, &a.DurationSeconds, &state, &a.ExpiresAt, &a.CreatedAt, &a.UpdatedAt); err != nil {
			return nil, err
		}
		a.State = contracts.AccessGrantState(state)
		out = append(out, a)
	}
	return out, rows.Err()
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanEnvClass(s rowScanner) (contracts.EnvironmentClass, error) {
	var c contracts.EnvironmentClass
	var regionsJSON, vpcJSON, approversJSON []byte
	var ttlMax sql.NullInt64
	err := s.Scan(
		&c.ID, &c.Name, &c.FolderID, &regionsJSON, &c.PerimeterID, &vpcJSON,
		&approversJSON, &c.FreezeCalendarRef, &ttlMax, &c.DataPolicy,
		&c.GuardrailBundleVersion, &c.Version, &c.EffectiveFrom, &c.CreatedAt, &c.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return contracts.EnvironmentClass{}, ErrRegistryNotFound
	}
	if err != nil {
		return contracts.EnvironmentClass{}, err
	}
	if ttlMax.Valid {
		v := ttlMax.Int64
		c.TTLMaxSeconds = &v
	}
	if err := json.Unmarshal(regionsJSON, &c.AllowedRegions); err != nil {
		return contracts.EnvironmentClass{}, err
	}
	if err := json.Unmarshal(vpcJSON, &c.SharedVPCHostByRegion); err != nil {
		return contracts.EnvironmentClass{}, err
	}
	if err := json.Unmarshal(approversJSON, &c.ApproverRoles); err != nil {
		return contracts.EnvironmentClass{}, err
	}
	return c, nil
}

func scanEnvType(s rowScanner) (contracts.EnvironmentType, error) {
	var t contracts.EnvironmentType
	var promJSON, gatesJSON []byte
	err := s.Scan(&t.ID, &t.Name, &t.ClassRef, &promJSON, &gatesJSON, &t.Version, &t.EffectiveFrom, &t.CreatedAt, &t.UpdatedAt)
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
	return t, nil
}

func scanEnvironment(s rowScanner) (contracts.Environment, error) {
	var env contracts.Environment
	var mode, state string
	var regionsJSON, projectsJSON, identitiesJSON, findingsJSON []byte
	var reapAt sql.NullTime
	err := s.Scan(
		&env.EnvUID, &env.TenantRef, &env.AppRef, &env.TypeRef, &env.ClassRef, &mode,
		&regionsJSON, &projectsJSON, &identitiesJSON, &state, &reapAt, &findingsJSON,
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
	if err := json.Unmarshal(regionsJSON, &env.Regions); err != nil {
		return contracts.Environment{}, err
	}
	if err := json.Unmarshal(projectsJSON, &env.ProjectIDs); err != nil {
		return contracts.Environment{}, err
	}
	if err := json.Unmarshal(identitiesJSON, &env.Identities); err != nil {
		return contracts.Environment{}, err
	}
	if err := json.Unmarshal(findingsJSON, &env.AuditFindings); err != nil {
		return contracts.Environment{}, err
	}
	return env, nil
}

func scanFlow(s rowScanner) (contracts.CrossEnvFlow, error) {
	var f contracts.CrossEnvFlow
	var kind, state string
	var svcJSON, methodsJSON, idsJSON []byte
	var approvedAt sql.NullTime
	err := s.Scan(
		&f.ID, &f.SourceEnv, &f.TargetEnv, &kind, &svcJSON, &methodsJSON, &idsJSON,
		&f.Direction, &state, &f.Approver, &approvedAt, &f.ExpiresAt, &f.CreatedAt, &f.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return contracts.CrossEnvFlow{}, ErrRegistryNotFound
	}
	if err != nil {
		return contracts.CrossEnvFlow{}, err
	}
	f.Kind = contracts.FlowKind(kind)
	f.State = contracts.FlowState(state)
	if approvedAt.Valid {
		t := approvedAt.Time
		f.ApprovedAt = &t
	}
	if err := json.Unmarshal(svcJSON, &f.Services); err != nil {
		return contracts.CrossEnvFlow{}, err
	}
	if err := json.Unmarshal(methodsJSON, &f.Methods); err != nil {
		return contracts.CrossEnvFlow{}, err
	}
	if err := json.Unmarshal(idsJSON, &f.Identities); err != nil {
		return contracts.CrossEnvFlow{}, err
	}
	return f, nil
}

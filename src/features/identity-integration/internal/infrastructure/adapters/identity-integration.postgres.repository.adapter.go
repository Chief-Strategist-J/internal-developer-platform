/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IDENTITY POSTGRES REPOSITORY (V.3 role 09, Data v2.0)

 1. Role:
    - Tenant-isolated PostgreSQL persistence with optimistic version checks (412 PreconditionFailed)
    and atomic transactional outbox writes.
 2. Invariants:
    - Every query runs inside withTenantTx (SET LOCAL app.current_tenant_id); zero inline comments below header.
*/
package adapters

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"internal-developer-platform/src/infra/effect"
	"strings"
	"time"

	"github.com/lib/pq"
	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/identity-integration/internal/contracts"
	"internal-developer-platform/src/features/identity-integration/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

type PostgresRepositoryAdapter struct {
	db *sql.DB
}

func NewPostgresRepositoryAdapter(db *sql.DB) *PostgresRepositoryAdapter {
	return &PostgresRepositoryAdapter{db: db}
}

func newPGID(prefix string) string {
	b := make([]byte, 13)
	_, _ = rand.Read(b)
	return prefix + "_" + hex.EncodeToString(b)
}

func mapPGError(err error) error {
	if err == nil {
		return nil
	}
	return classifyPGError(err)
}

func classifyPGError(err error) error {
	var pqErr *pq.Error
	if errors.As(err, &pqErr) {
		switch pqErr.Constraint {
		case "identity_issuers_pk", "identity_issuers_url_uk", "identity_users_pk", "identity_users_iss_sub_uk",
			"identity_sessions_pk", "identity_group_mappings_pk", "identity_ci_trusts_pk", "identity_wif_app_env_uk":
			return sharedErrors.NewConflictError("resource already exists")
		case "is_iss_alg_nonempty_ck", "is_usr_status_ck", "is_map_no_prod_write_ck", "is_ci_owner_cond_ck":
			return sharedErrors.NewValidationError("database constraint violation")
		}
		if pqErr.Code == "23505" {
			return sharedErrors.NewConflictError("resource already exists")
		}
		if pqErr.Code == "23514" || pqErr.Code == "23P01" || pqErr.Code == "23502" || pqErr.Code == "23503" {
			return sharedErrors.NewValidationError("database constraint violation")
		}
		if pqErr.Code == "57014" {
			return sharedErrors.NewDeadlineExceededError("storage statement deadline exceeded")
		}
		if pqErr.Code == "40001" || pqErr.Code == "40P01" {
			return sharedErrors.NewDownstreamUnavailableError("storage temporarily unavailable")
		}
	}
	return sharedErrors.NewInternalError("database operation failed")
}

func (a *PostgresRepositoryAdapter) withTenantTx(ctx context.Context, tenantID, name string, fn func(context.Context, *sql.Tx) error) error {
	return instrument.HelperSpan(ctx, name, func(ctx context.Context) error {
		return a.runTenantTx(ctx, tenantID, fn)
	})
}

func (a *PostgresRepositoryAdapter) runTenantTx(ctx context.Context, tenantID string, fn func(context.Context, *sql.Tx) error) error {
	tx, err := db.BeginFeatureTx(ctx, a.db, db.FeatureTxScope{
		Schema:   "identity_integration",
		Role:     "svc_identity_integration",
		TenantID: tenantID,
	})
	if err != nil {
		return instrument.FromExternal(mapPGError(err))
	}
	defer func() { _ = tx.Rollback() }()
	if err := instrument.HelperSpan(ctx, "db.insert tenant_ref", func(ctx context.Context) error {
		_, err := tx.ExecContext(ctx, queries.EnsureTenantRef, tenantID)
		return mapPGError(err)
	}); err != nil {
		return err
	}
	if err := fn(ctx, tx); err != nil {
		return err
	}
	if err := effect.Commit(ctx, tx); err != nil {
		return instrument.FromExternal(mapPGError(err))
	}
	return nil
}

func splitCSV(v string) []string {
	if strings.TrimSpace(v) == "" {
		return []string{}
	}
	parts := strings.Split(v, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if t := strings.TrimSpace(p); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func (a *PostgresRepositoryAdapter) SaveIssuer(ctx context.Context, issuer contracts.IdentityIssuer) error {
	return a.withTenantTx(ctx, issuer.TenantID, "db.upsert identity_issuers", func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, queries.UpsertIssuer,
			issuer.TenantID, issuer.ID, issuer.PublicID, issuer.IssuerURL, issuer.ClientID,
			strings.Join(issuer.AllowedAlgs, ","), issuer.MFARequiredProd, issuer.ExternalParty, issuer.JWKSURI,
		)
		if err != nil {
			return mapPGError(err)
		}
		return nil
	})
}

func (a *PostgresRepositoryAdapter) GetIssuerByURL(ctx context.Context, tenantID, issuerURL string) (*contracts.IdentityIssuer, error) {
	var out contracts.IdentityIssuer
	var algsCSV string
	var found bool
	err := a.withTenantTx(ctx, tenantID, "db.select identity_issuers", func(ctx context.Context, tx *sql.Tx) error {
		qErr := tx.QueryRowContext(ctx, queries.SelectIssuerByURL, tenantID, issuerURL).Scan(
			&out.TenantID, &out.ID, &out.PublicID, &out.IssuerURL, &out.ClientID,
			&algsCSV, &out.MFARequiredProd, &out.ExternalParty, &out.JWKSURI, &out.Version,
		)
		if qErr == sql.ErrNoRows {
			return nil
		}
		if qErr != nil {
			return mapPGError(qErr)
		}
		out.AllowedAlgs = splitCSV(algsCSV)
		found = true
		return nil
	})
	if !found || err != nil {
		return nil, err
	}
	return &out, nil
}

func (a *PostgresRepositoryAdapter) ListIssuers(ctx context.Context, tenantID string) ([]contracts.IdentityIssuer, error) {
	return a.ListIssuersPage(ctx, tenantID, "", 100)
}

func (a *PostgresRepositoryAdapter) ListIssuersPage(ctx context.Context, tenantID, cursor string, limit int) ([]contracts.IdentityIssuer, error) {
	if limit <= 0 {
		limit = 50
	}
	var out []contracts.IdentityIssuer
	err := a.withTenantTx(ctx, tenantID, "db.select identity_issuers", func(ctx context.Context, tx *sql.Tx) error {
		rows, qErr := tx.QueryContext(ctx, queries.ListIssuers, tenantID, cursor, limit)
		if qErr != nil {
			return mapPGError(qErr)
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var it contracts.IdentityIssuer
			var algsCSV string
			if sErr := rows.Scan(&it.TenantID, &it.ID, &it.PublicID, &it.IssuerURL, &it.ClientID, &algsCSV, &it.MFARequiredProd, &it.ExternalParty, &it.JWKSURI, &it.Version); sErr != nil {
				return mapPGError(sErr)
			}
			it.AllowedAlgs = splitCSV(algsCSV)
			out = append(out, it)
		}
		return mapPGError(rows.Err())
	})
	return out, err
}

func (a *PostgresRepositoryAdapter) GetUserBySubject(ctx context.Context, tenantID, issuer, subject string) (*contracts.IdentityUser, error) {
	var u contracts.IdentityUser
	var groupsCSV, rolesCSV string
	var found bool
	err := a.withTenantTx(ctx, tenantID, "db.select identity_users", func(ctx context.Context, tx *sql.Tx) error {
		qErr := tx.QueryRowContext(ctx, queries.SelectUserBySubject, tenantID, issuer, subject).Scan(
			&u.TenantID, &u.ID, &u.PublicID, &u.Issuer, &u.Subject, &u.Email, &u.DisplayName,
			&u.Status, &groupsCSV, &rolesCSV, &u.ApprovedBy, &u.IdempotencyKey, &u.Version,
		)
		if qErr == sql.ErrNoRows {
			return nil
		}
		if qErr != nil {
			return mapPGError(qErr)
		}
		u.Groups = splitCSV(groupsCSV)
		u.Roles = splitCSV(rolesCSV)
		found = true
		return nil
	})
	if !found || err != nil {
		return nil, err
	}
	return &u, nil
}

func (a *PostgresRepositoryAdapter) GetUserByID(ctx context.Context, tenantID, userID string) (*contracts.IdentityUser, error) {
	var u contracts.IdentityUser
	var groupsCSV, rolesCSV string
	var found bool
	err := a.withTenantTx(ctx, tenantID, "db.select identity_users", func(ctx context.Context, tx *sql.Tx) error {
		qErr := tx.QueryRowContext(ctx, queries.SelectUserByID, tenantID, userID).Scan(
			&u.TenantID, &u.ID, &u.PublicID, &u.Issuer, &u.Subject, &u.Email, &u.DisplayName,
			&u.Status, &groupsCSV, &rolesCSV, &u.ApprovedBy, &u.IdempotencyKey, &u.Version,
		)
		if qErr == sql.ErrNoRows {
			return nil
		}
		if qErr != nil {
			return mapPGError(qErr)
		}
		u.Groups = splitCSV(groupsCSV)
		u.Roles = splitCSV(rolesCSV)
		found = true
		return nil
	})
	if !found || err != nil {
		return nil, err
	}
	return &u, nil
}

func (a *PostgresRepositoryAdapter) execSaveUser(ctx context.Context, tx *sql.Tx, user contracts.IdentityUser, expectedVersion int64) error {
	if expectedVersion == 0 {
		_, err := tx.ExecContext(ctx, queries.InsertUser,
			user.TenantID, user.ID, user.PublicID, user.Issuer, user.Subject, user.Email, user.DisplayName,
			user.Status, strings.Join(user.Groups, ","), strings.Join(user.Roles, ","), user.ApprovedBy, user.IdempotencyKey,
		)
		return mapPGError(err)
	}
	res, err := tx.ExecContext(ctx, queries.UpdateUserOptimistic,
		user.TenantID, user.ID, user.Email, user.DisplayName, user.Status,
		strings.Join(user.Groups, ","), strings.Join(user.Roles, ","), user.ApprovedBy, expectedVersion,
	)
	if err != nil {
		return mapPGError(err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return mapPGError(err)
	}
	if affected == 0 {
		return sharedErrors.NewValidationError("412 precondition failed: user version conflict")
	}
	return nil
}

func appendOutboxEvent(ctx context.Context, tx *sql.Tx, tenantID, topic, payload string) error {
	return instrument.HelperSpan(ctx, "identity.outbox.append", func(ctx context.Context) error {
		carrier := map[string]string{}
		instrument.InjectMap(ctx, carrier)
		eventID := newPGID("out")
		if _, err := tx.ExecContext(ctx, queries.InsertOutboxEvent, tenantID, eventID, topic, payload, carrier["traceparent"]); err != nil {
			return mapPGError(err)
		}
		instrument.AddEvent(ctx, contracts.EventOutboxAppended,
			attribute.String("event.type", topic), attribute.String("event.id", eventID))
		return nil
	})
}

func (a *PostgresRepositoryAdapter) SaveUser(ctx context.Context, user contracts.IdentityUser, expectedVersion int64, eventTopic, eventPayload string) error {
	return a.withTenantTx(ctx, user.TenantID, "db.upsert identity_users", func(ctx context.Context, tx *sql.Tx) error {
		if err := a.execSaveUser(ctx, tx, user, expectedVersion); err != nil {
			return err
		}
		if eventTopic != "" {
			return appendOutboxEvent(ctx, tx, user.TenantID, eventTopic, eventPayload)
		}
		return nil
	})
}

func (a *PostgresRepositoryAdapter) ListActiveUsers(ctx context.Context, tenantID string) ([]contracts.IdentityUser, error) {
	return a.ListActiveUsersPage(ctx, tenantID, "", 100)
}

func (a *PostgresRepositoryAdapter) ListActiveUsersPage(ctx context.Context, tenantID, cursor string, limit int) ([]contracts.IdentityUser, error) {
	return a.listUsers(ctx, queries.ListActiveUsers, tenantID, cursor, limit)
}

func (a *PostgresRepositoryAdapter) ListUsersPage(ctx context.Context, tenantID, cursor string, limit int) ([]contracts.IdentityUser, error) {
	return a.listUsers(ctx, queries.ListUsers, tenantID, cursor, limit)
}

func (a *PostgresRepositoryAdapter) listUsers(ctx context.Context, query, tenantID, cursor string, limit int) ([]contracts.IdentityUser, error) {
	if limit <= 0 {
		limit = 50
	}
	var out []contracts.IdentityUser
	err := a.withTenantTx(ctx, tenantID, "db.select identity_users", func(ctx context.Context, tx *sql.Tx) error {
		rows, qErr := tx.QueryContext(ctx, query, tenantID, cursor, limit)
		if qErr != nil {
			return mapPGError(qErr)
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var u contracts.IdentityUser
			var groupsCSV, rolesCSV string
			if sErr := rows.Scan(&u.TenantID, &u.ID, &u.PublicID, &u.Issuer, &u.Subject, &u.Email, &u.DisplayName, &u.Status, &groupsCSV, &rolesCSV, &u.ApprovedBy, &u.IdempotencyKey, &u.Version); sErr != nil {
				return mapPGError(sErr)
			}
			u.Groups = splitCSV(groupsCSV)
			u.Roles = splitCSV(rolesCSV)
			out = append(out, u)
		}
		return mapPGError(rows.Err())
	})
	return out, err
}

func (a *PostgresRepositoryAdapter) SaveSession(ctx context.Context, s contracts.IdentitySession) error {
	return a.withTenantTx(ctx, s.TenantID, "db.insert identity_sessions", func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, queries.InsertSession,
			s.TenantID, s.ID, s.PublicID, s.UserID, s.Issuer, s.Subject,
			s.ACR, strings.Join(s.AMR, ","), strings.Join(s.GroupsSnapshot, ","), s.StepUpAt, s.ExpiresAt,
		)
		if err != nil {
			return mapPGError(err)
		}
		return nil
	})
}

func (a *PostgresRepositoryAdapter) GetSession(ctx context.Context, tenantID, sessionID string) (*contracts.IdentitySession, error) {
	var s contracts.IdentitySession
	var amrCSV, groupsCSV string
	var found bool
	err := a.withTenantTx(ctx, tenantID, "db.select identity_sessions", func(ctx context.Context, tx *sql.Tx) error {
		qErr := tx.QueryRowContext(ctx, queries.SelectSession, tenantID, sessionID).Scan(
			&s.TenantID, &s.ID, &s.PublicID, &s.UserID, &s.Issuer, &s.Subject,
			&s.ACR, &amrCSV, &groupsCSV, &s.StepUpAt, &s.RevokedAt, &s.RevokeReason, &s.ExpiresAt, &s.Version,
		)
		if qErr == sql.ErrNoRows {
			return nil
		}
		if qErr != nil {
			return mapPGError(qErr)
		}
		s.AMR = splitCSV(amrCSV)
		s.GroupsSnapshot = splitCSV(groupsCSV)
		found = true
		return nil
	})
	if !found || err != nil {
		return nil, err
	}
	return &s, nil
}

func (a *PostgresRepositoryAdapter) ListUserSessions(ctx context.Context, tenantID, userID string) ([]contracts.IdentitySession, error) {
	return a.ListUserSessionsPage(ctx, tenantID, userID, "", 100)
}

func (a *PostgresRepositoryAdapter) ListUserSessionsPage(ctx context.Context, tenantID, userID, cursor string, limit int) ([]contracts.IdentitySession, error) {
	if limit <= 0 {
		limit = 50
	}
	var out []contracts.IdentitySession
	err := a.withTenantTx(ctx, tenantID, "db.select identity_sessions", func(ctx context.Context, tx *sql.Tx) error {
		rows, qErr := tx.QueryContext(ctx, queries.ListUserSessions, tenantID, userID, cursor, limit)
		if qErr != nil {
			return mapPGError(qErr)
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var s contracts.IdentitySession
			var amrCSV, groupsCSV string
			if sErr := rows.Scan(&s.TenantID, &s.ID, &s.PublicID, &s.UserID, &s.Issuer, &s.Subject, &s.ACR, &amrCSV, &groupsCSV, &s.StepUpAt, &s.RevokedAt, &s.RevokeReason, &s.ExpiresAt, &s.Version); sErr != nil {
				return mapPGError(sErr)
			}
			s.AMR = splitCSV(amrCSV)
			s.GroupsSnapshot = splitCSV(groupsCSV)
			out = append(out, s)
		}
		return mapPGError(rows.Err())
	})
	return out, err
}

func (a *PostgresRepositoryAdapter) RevokeSession(ctx context.Context, tenantID, sessionID, reason string, revokedAt time.Time) error {
	return a.withTenantTx(ctx, tenantID, "db.update identity_sessions", func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, queries.RevokeSession, tenantID, sessionID, revokedAt, reason)
		if err != nil {
			return mapPGError(err)
		}
		return nil
	})
}

func (a *PostgresRepositoryAdapter) RevokeSubjectSessions(ctx context.Context, req contracts.RevokeSubjectSessionsRequest) ([]string, error) {
	var ids []string
	err := a.withTenantTx(ctx, req.TenantID, "db.update identity_sessions", func(ctx context.Context, tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, queries.RevokeSubjectSessions, req.TenantID, req.Issuer, req.Subject, req.RevokedAt, req.Reason)
		if err != nil {
			return mapPGError(err)
		}
		ids, err = scanIDs(rows)
		return err
	})
	return ids, err
}

func scanIDs(rows *sql.Rows) ([]string, error) {
	defer func() { _ = rows.Close() }()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, mapPGError(err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, mapPGError(err)
	}
	return ids, nil
}

func (a *PostgresRepositoryAdapter) SaveGroupMapping(ctx context.Context, m contracts.GroupRoleMapping, expectedVersion int64) error {
	return a.withTenantTx(ctx, m.TenantID, "db.upsert identity_group_mappings", func(ctx context.Context, tx *sql.Tx) error {
		if expectedVersion == 0 {
			_, err := tx.ExecContext(ctx, queries.InsertGroupMapping,
				m.TenantID, m.ID, m.PublicID, m.GroupID, m.RoleName, m.Scope, m.Status, m.ApprovedBy, m.CreatedBy,
			)
			if err != nil {
				return mapPGError(err)
			}
			return nil
		}
		res, err := tx.ExecContext(ctx, queries.UpdateGroupMappingOptimistic, m.TenantID, m.ID, m.Status, m.ApprovedBy, expectedVersion)
		if err != nil {
			return mapPGError(err)
		}
		affected, err := res.RowsAffected()
		if err != nil {
			return mapPGError(err)
		}
		if affected == 0 {
			return sharedErrors.NewValidationError("412 precondition failed: mapping version conflict")
		}
		return nil
	})
}

func (a *PostgresRepositoryAdapter) GetGroupMapping(ctx context.Context, tenantID, id string) (*contracts.GroupRoleMapping, error) {
	var m contracts.GroupRoleMapping
	var found bool
	err := a.withTenantTx(ctx, tenantID, "db.select identity_group_mappings", func(ctx context.Context, tx *sql.Tx) error {
		qErr := tx.QueryRowContext(ctx, queries.SelectGroupMapping, tenantID, id).Scan(
			&m.TenantID, &m.ID, &m.PublicID, &m.GroupID, &m.RoleName, &m.Scope, &m.Status, &m.ApprovedBy, &m.CreatedBy, &m.Version,
		)
		if qErr == sql.ErrNoRows {
			return nil
		}
		if qErr != nil {
			return mapPGError(qErr)
		}
		found = true
		return nil
	})
	if !found || err != nil {
		return nil, err
	}
	return &m, nil
}

func (a *PostgresRepositoryAdapter) ListGroupMappings(ctx context.Context, tenantID string) ([]contracts.GroupRoleMapping, error) {
	return a.ListGroupMappingsPage(ctx, tenantID, "", 100)
}

func (a *PostgresRepositoryAdapter) ListGroupMappingsPage(ctx context.Context, tenantID, cursor string, limit int) ([]contracts.GroupRoleMapping, error) {
	if limit <= 0 {
		limit = 50
	}
	var out []contracts.GroupRoleMapping
	err := a.withTenantTx(ctx, tenantID, "db.select identity_group_mappings", func(ctx context.Context, tx *sql.Tx) error {
		rows, qErr := tx.QueryContext(ctx, queries.ListGroupMappings, tenantID, cursor, limit)
		if qErr != nil {
			return mapPGError(qErr)
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var m contracts.GroupRoleMapping
			if sErr := rows.Scan(&m.TenantID, &m.ID, &m.PublicID, &m.GroupID, &m.RoleName, &m.Scope, &m.Status, &m.ApprovedBy, &m.CreatedBy, &m.Version); sErr != nil {
				return mapPGError(sErr)
			}
			out = append(out, m)
		}
		return mapPGError(rows.Err())
	})
	return out, err
}

func (a *PostgresRepositoryAdapter) SaveCITrust(ctx context.Context, t contracts.CITrustPolicy, expectedVersion int64) error {
	return a.withTenantTx(ctx, t.TenantID, "db.upsert identity_ci_trusts", func(ctx context.Context, tx *sql.Tx) error {
		if expectedVersion == 0 {
			_, err := tx.ExecContext(ctx, queries.InsertCITrust,
				t.TenantID, t.ID, t.PublicID, t.ServiceName, t.Environment, t.RepositoryID, t.ResolvedRepoID,
				t.OwnerIDCondition, strings.Join(t.ProtectedRefs, ","), t.Status, t.ApprovedBy, t.TerraformStackHCL, t.PRRef,
			)
			if err != nil {
				return mapPGError(err)
			}
			return nil
		}
		res, err := tx.ExecContext(ctx, queries.UpdateCITrustOptimistic, t.TenantID, t.ID, t.Status, t.ApprovedBy, t.TerraformStackHCL, t.PRRef, expectedVersion)
		if err != nil {
			return mapPGError(err)
		}
		affected, err := res.RowsAffected()
		if err != nil {
			return mapPGError(err)
		}
		if affected == 0 {
			return sharedErrors.NewValidationError("412 precondition failed: ci-trust version conflict")
		}
		return nil
	})
}

func (a *PostgresRepositoryAdapter) GetCITrust(ctx context.Context, tenantID, id string) (*contracts.CITrustPolicy, error) {
	var t contracts.CITrustPolicy
	var refsCSV string
	var found bool
	err := a.withTenantTx(ctx, tenantID, "db.select identity_ci_trusts", func(ctx context.Context, tx *sql.Tx) error {
		qErr := tx.QueryRowContext(ctx, queries.SelectCITrust, tenantID, id).Scan(
			&t.TenantID, &t.ID, &t.PublicID, &t.ServiceName, &t.Environment, &t.RepositoryID, &t.ResolvedRepoID,
			&t.OwnerIDCondition, &refsCSV, &t.Status, &t.ApprovedBy, &t.TerraformStackHCL, &t.PRRef, &t.Version,
		)
		if qErr == sql.ErrNoRows {
			return nil
		}
		if qErr != nil {
			return mapPGError(qErr)
		}
		t.ProtectedRefs = splitCSV(refsCSV)
		found = true
		return nil
	})
	if !found || err != nil {
		return nil, err
	}
	return &t, nil
}

func (a *PostgresRepositoryAdapter) ListCITrustsPage(ctx context.Context, tenantID, cursor string, limit int) ([]contracts.CITrustPolicy, error) {
	var out []contracts.CITrustPolicy
	err := a.withTenantTx(ctx, tenantID, "db.select identity_ci_trusts", func(ctx context.Context, tx *sql.Tx) error {
		rows, qErr := tx.QueryContext(ctx, queries.ListCITrusts, tenantID, cursor, limit)
		if qErr != nil {
			return mapPGError(qErr)
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var t contracts.CITrustPolicy
			var refsCSV string
			if sErr := rows.Scan(&t.TenantID, &t.ID, &t.PublicID, &t.ServiceName, &t.Environment, &t.RepositoryID, &t.ResolvedRepoID,
				&t.OwnerIDCondition, &refsCSV, &t.Status, &t.ApprovedBy, &t.TerraformStackHCL, &t.PRRef, &t.Version); sErr != nil {
				return mapPGError(sErr)
			}
			t.ProtectedRefs = splitCSV(refsCSV)
			out = append(out, t)
		}
		return mapPGError(rows.Err())
	})
	return out, err
}

func (a *PostgresRepositoryAdapter) FindApprovedCITrust(ctx context.Context, tenantID, serviceName, env, repoID string) (*contracts.CITrustPolicy, error) {
	var t contracts.CITrustPolicy
	var refsCSV string
	var found bool
	err := a.withTenantTx(ctx, tenantID, "db.select identity_ci_trusts", func(ctx context.Context, tx *sql.Tx) error {
		qErr := tx.QueryRowContext(ctx, queries.FindApprovedCITrust, tenantID, serviceName, env, repoID).Scan(
			&t.TenantID, &t.ID, &t.PublicID, &t.ServiceName, &t.Environment, &t.RepositoryID, &t.ResolvedRepoID,
			&t.OwnerIDCondition, &refsCSV, &t.Status, &t.ApprovedBy, &t.TerraformStackHCL, &t.PRRef, &t.Version,
		)
		if qErr == sql.ErrNoRows {
			return nil
		}
		if qErr != nil {
			return mapPGError(qErr)
		}
		t.ProtectedRefs = splitCSV(refsCSV)
		found = true
		return nil
	})
	if !found || err != nil {
		return nil, err
	}
	return &t, nil
}

func (a *PostgresRepositoryAdapter) SaveWorkloadIdentity(ctx context.Context, b contracts.WorkloadIdentityBinding) error {
	return a.withTenantTx(ctx, b.TenantID, "db.upsert identity_workload_identities", func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, queries.UpsertWorkloadIdentity,
			b.TenantID, b.ID, b.PublicID, b.AppName, b.EnvUID, b.K8sSA, b.GCPSA, b.SPIFFEID,
		)
		if err != nil {
			return mapPGError(err)
		}
		return nil
	})
}

func (a *PostgresRepositoryAdapter) ResolveWorkloadIdentity(ctx context.Context, tenantID, appName, envUID string) (*contracts.WorkloadIdentityBinding, error) {
	var b contracts.WorkloadIdentityBinding
	var found bool
	err := a.withTenantTx(ctx, tenantID, "db.select identity_workload_identities", func(ctx context.Context, tx *sql.Tx) error {
		qErr := tx.QueryRowContext(ctx, queries.SelectWorkloadIdentity, tenantID, appName, envUID).Scan(
			&b.TenantID, &b.ID, &b.PublicID, &b.AppName, &b.EnvUID, &b.K8sSA, &b.GCPSA, &b.SPIFFEID, &b.Version,
		)
		if qErr == sql.ErrNoRows {
			return nil
		}
		if qErr != nil {
			return mapPGError(qErr)
		}
		found = true
		return nil
	})
	if !found || err != nil {
		return nil, err
	}
	return &b, nil
}

func (a *PostgresRepositoryAdapter) RecordAuditEvent(ctx context.Context, ev contracts.IdentityAuditEvent) error {
	return a.withTenantTx(ctx, ev.TenantID, "db.insert identity_audit_events", func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, queries.InsertAuditEvent,
			ev.TenantID, ev.ID, ev.PublicID, ev.ActorID, ev.EventType, ev.TargetRef, ev.Detail,
		)
		if err != nil {
			return mapPGError(err)
		}
		return nil
	})
}

func (a *PostgresRepositoryAdapter) ListAuditEvents(ctx context.Context, tenantID string) ([]contracts.IdentityAuditEvent, error) {
	return a.ListAuditEventsPage(ctx, tenantID, "", 100)
}

func (a *PostgresRepositoryAdapter) ListAuditEventsPage(ctx context.Context, tenantID, cursor string, limit int) ([]contracts.IdentityAuditEvent, error) {
	if limit <= 0 {
		limit = 50
	}
	var out []contracts.IdentityAuditEvent
	err := a.withTenantTx(ctx, tenantID, "db.select identity_audit_events", func(ctx context.Context, tx *sql.Tx) error {
		rows, qErr := tx.QueryContext(ctx, queries.ListAuditEvents, tenantID, cursor, limit)
		if qErr != nil {
			return mapPGError(qErr)
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var ev contracts.IdentityAuditEvent
			if sErr := rows.Scan(&ev.TenantID, &ev.ID, &ev.PublicID, &ev.ActorID, &ev.EventType, &ev.TargetRef, &ev.Detail, &ev.CreatedAt); sErr != nil {
				return mapPGError(sErr)
			}
			out = append(out, ev)
		}
		return mapPGError(rows.Err())
	})
	return out, err
}

func (a *PostgresRepositoryAdapter) SaveRevocationMarker(ctx context.Context, mk contracts.RevocationMarker) error {
	return a.withTenantTx(ctx, mk.TenantID, "db.upsert identity_revocation_markers", func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, queries.UpsertRevocationMarker,
			mk.TenantID, mk.MarkerKey, mk.Issuer, mk.Subject, mk.SessionID, mk.Reason, mk.IssuedAt, mk.ExpiresAt,
		)
		return mapPGError(err)
	})
}

func (a *PostgresRepositoryAdapter) GetRevocationMarker(ctx context.Context, tenantID, markerKey string) (*contracts.RevocationMarker, error) {
	var mk contracts.RevocationMarker
	var found bool
	err := a.withTenantTx(ctx, tenantID, "db.select identity_revocation_markers", func(ctx context.Context, tx *sql.Tx) error {
		qErr := tx.QueryRowContext(ctx, queries.SelectRevocationMarker, tenantID, markerKey).Scan(
			&mk.TenantID, &mk.MarkerKey, &mk.Issuer, &mk.Subject, &mk.SessionID, &mk.Reason, &mk.IssuedAt, &mk.ExpiresAt,
		)
		if qErr == sql.ErrNoRows {
			return nil
		}
		if qErr != nil {
			return mapPGError(qErr)
		}
		found = true
		return nil
	})
	if !found || err != nil {
		return nil, err
	}
	return &mk, nil
}

func (a *PostgresRepositoryAdapter) SaveOIDCState(ctx context.Context, st contracts.OIDCAuthState) error {
	return a.withTenantTx(ctx, st.TenantID, "db.upsert identity_oidc_states", func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, queries.UpsertOIDCState,
			st.TenantID, st.StateToken, st.IssuerURL, st.Nonce, st.RedirectURI, st.ExpiresAt,
		)
		return mapPGError(err)
	})
}

func (a *PostgresRepositoryAdapter) ConsumeOIDCState(ctx context.Context, tenantID, stateToken string, now time.Time) (*contracts.OIDCAuthState, error) {
	var st contracts.OIDCAuthState
	var found bool
	err := a.withTenantTx(ctx, tenantID, "db.update identity_oidc_states", func(ctx context.Context, tx *sql.Tx) error {
		qErr := tx.QueryRowContext(ctx, queries.ConsumeOIDCState, tenantID, stateToken, now).Scan(
			&st.TenantID, &st.StateToken, &st.IssuerURL, &st.Nonce, &st.RedirectURI, &st.Consumed, &st.ExpiresAt,
		)
		if qErr == sql.ErrNoRows {
			return nil
		}
		if qErr != nil {
			return mapPGError(qErr)
		}
		found = true
		return nil
	})
	if !found || err != nil {
		return nil, err
	}
	return &st, nil
}

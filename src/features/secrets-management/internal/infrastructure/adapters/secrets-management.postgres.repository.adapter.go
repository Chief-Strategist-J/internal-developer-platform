/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SECRETS MANAGEMENT POSTGRES ADAPTER (V.3 role 11, DM-102, DC-105)

 1. Role:
    - Implements Repository on the secrets_management schema; tenant work runs as svc_secrets_management with the tenant GUC, relay work as the relay role.
 2. Invariants:
    - Every statement needs a unit of work. Driver errors become domain errors; driver text is not exposed to callers.
    - Zero inline comments below this header.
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

	"github.com/lib/pq"

	"internal-developer-platform/src/features/secrets-management/internal/contracts"
	"internal-developer-platform/src/features/secrets-management/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/kernel"
)

const (
	schemaName        = "secrets_management"
	tenantRole        = "svc_secrets_management"
	relayRole         = "svc_secrets_management_relay"
	uniqueCode        = "23505"
	foreignKeyCode    = "23503"
	checkCode         = "23514"
	notNullCode       = "23502"
	exclusionCode     = "23P01"
	guardCode         = "P0001"
	privilegeCode     = "42501"
	serializationCode = "40001"
	deadlockCode      = "40P01"
	stmtTimeoutCode   = "57014"
	pgClassData       = "22"
	pgClassConn       = "08"
	pgClassRes        = "53"
	pgClassObj        = "55"
	pgClassOp         = "57"
)

type constraintClass uint8

const (
	constraintConflict constraintClass = iota + 1
	constraintValidation
	constraintReference
)

var namedConstraints = map[string]constraintClass{
	"tenant_keys_pk":                       constraintConflict,
	"tenant_keys_tenant_key_uri_uk":        constraintConflict,
	"tenant_keys_one_active_uk":            constraintConflict,
	"tenant_keys_tenant_ck":                constraintValidation,
	"tenant_keys_id_ck":                    constraintValidation,
	"tenant_keys_key_uri_ck":               constraintValidation,
	"tenant_keys_state_ck":                 constraintValidation,
	"secrets_pk":                           constraintConflict,
	"secrets_public_id_uk":                 constraintConflict,
	"secrets_tenant_path_uk":               constraintConflict,
	"secrets_tenant_ck":                    constraintValidation,
	"secrets_id_ck":                        constraintValidation,
	"secrets_public_id_ck":                 constraintValidation,
	"secrets_path_ck":                      constraintValidation,
	"secrets_type_ck":                      constraintValidation,
	"secrets_state_ck":                     constraintValidation,
	"secrets_current_version_ck":           constraintValidation,
	"secrets_revoked_ck":                   constraintValidation,
	"secret_versions_pk":                   constraintConflict,
	"secret_versions_secret_version_uk":    constraintConflict,
	"secret_versions_one_active_uk":        constraintConflict,
	"secret_versions_secret_fk":            constraintReference,
	"secret_versions_tenant_ck":            constraintValidation,
	"secret_versions_id_ck":                constraintValidation,
	"secret_versions_version_ck":           constraintValidation,
	"secret_versions_state_ck":             constraintValidation,
	"secret_versions_algorithm_ck":         constraintValidation,
	"secret_versions_key_uri_ck":           constraintValidation,
	"secret_versions_dek_ck":               constraintValidation,
	"secret_versions_nonce_ck":             constraintValidation,
	"secret_versions_ciphertext_ck":        constraintValidation,
	"secret_versions_revoked_ck":           constraintValidation,
	"secret_bindings_pk":                   constraintConflict,
	"secret_bindings_subject_uk":           constraintConflict,
	"secret_bindings_secret_fk":            constraintReference,
	"secret_bindings_tenant_ck":            constraintValidation,
	"secret_bindings_id_ck":                constraintValidation,
	"secret_bindings_subject_kind_ck":      constraintValidation,
	"secret_bindings_subject_ref_ck":       constraintValidation,
	"secrets_outbox_pk":                    constraintConflict,
	"secrets_outbox_tenant_ck":             constraintValidation,
	"secrets_outbox_id_ck":                 constraintValidation,
	"secrets_outbox_aggregate_type_ck":     constraintValidation,
	"secrets_outbox_aggregate_id_ck":       constraintValidation,
	"secrets_outbox_type_ck":               constraintValidation,
	"secrets_outbox_schema_version_ck":     constraintValidation,
	"secrets_outbox_visibility_ck":         constraintValidation,
	"secrets_outbox_payload_ck":            constraintValidation,
	"secrets_outbox_headers_ck":            constraintValidation,
	"database_roles_pk":                    constraintConflict,
	"database_roles_public_id_uk":          constraintConflict,
	"database_roles_tenant_name_uk":        constraintConflict,
	"database_roles_secret_fk":             constraintReference,
	"database_roles_tenant_ck":             constraintValidation,
	"database_roles_id_ck":                 constraintValidation,
	"database_roles_name_ck":               constraintValidation,
	"database_roles_engine_ck":             constraintValidation,
	"database_roles_grants_ck":             constraintValidation,
	"database_roles_ttl_ck":                constraintValidation,
	"leases_pk":                            constraintConflict,
	"leases_public_id_uk":                  constraintConflict,
	"leases_username_uk":                   constraintConflict,
	"leases_request_uk":                    constraintConflict,
	"leases_role_fk":                       constraintReference,
	"leases_tenant_ck":                     constraintValidation,
	"leases_id_ck":                         constraintValidation,
	"leases_username_ck":                   constraintValidation,
	"leases_state_ck":                      constraintValidation,
	"leases_version_ck":                    constraintValidation,
	"leases_expiry_ck":                     constraintValidation,
	"leases_due_ck":                        constraintValidation,
	"leases_revoked_ck":                    constraintValidation,
	"lease_retrievals_pk":                  constraintConflict,
	"lease_retrievals_lease_fk":            constraintReference,
	"lease_retrievals_tenant_ck":           constraintValidation,
	"lease_retrievals_hash_ck":             constraintValidation,
	"orphan_lease_resolutions_pk":          constraintConflict,
	"orphan_lease_resolutions_lease_uk":    constraintConflict,
	"orphan_lease_resolutions_lease_fk":    constraintReference,
	"orphan_lease_resolutions_tenant_ck":   constraintValidation,
	"orphan_lease_resolutions_id_ck":       constraintValidation,
	"orphan_lease_resolutions_status_ck":   constraintValidation,
	"orphan_lease_resolutions_resolved_ck": constraintValidation,
}

type txKey struct{}

type PostgresAdapter struct {
	db *sql.DB
}

func NewPostgresAdapter(pool *sql.DB) *PostgresAdapter { return &PostgresAdapter{db: pool} }

func (a *PostgresAdapter) run(ctx context.Context, name string, scope db.FeatureTxScope, fn func(context.Context) error) error {
	scope.Schema = schemaName
	return instrument.HelperSpan(ctx, name, func(ctx context.Context) error {
		tx, err := db.BeginFeatureTx(ctx, a.db, scope)
		if err != nil {
			return originate(mapError(err))
		}
		if err = fn(context.WithValue(ctx, txKey{}, tx)); err != nil {
			if rollbackErr := tx.Rollback(); rollbackErr != nil {
				err = errors.Join(err, mapError(rollbackErr))
			}
			return originate(err)
		}
		return originate(mapError(effect.Commit(ctx, tx)))
	})
}

func (a *PostgresAdapter) RunTenant(ctx context.Context, tenantID string, fn func(context.Context) error) error {
	if tenantID == "" {
		return contracts.ErrInvalid
	}
	return a.run(ctx, "db.tx secrets tenant", db.FeatureTxScope{Role: tenantRole, TenantID: tenantID}, fn)
}

func (a *PostgresAdapter) RunRelay(ctx context.Context, fn func(context.Context) error) error {
	return a.run(ctx, "db.tx secrets relay", db.FeatureTxScope{Role: relayRole, Platform: true}, fn)
}

func txFrom(ctx context.Context) (*sql.Tx, error) {
	tx, ok := ctx.Value(txKey{}).(*sql.Tx)
	if !ok {
		return nil, instrument.NewError(string(kernel.PortErrorInternal), "secrets repository requires a unit of work")
	}
	return tx, nil
}

func MapPostgresError(err error) error { return mapError(err) }

func mapError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, sql.ErrNoRows) {
		return contracts.ErrNotFound
	}
	var pqErr *pq.Error
	if !errors.As(err, &pqErr) {
		return err
	}
	if pqErr.Constraint != "" {
		return mapConstraint(pqErr.Constraint)
	}
	return mapSQLState(pqErr)
}

func mapConstraint(name string) error {
	switch namedConstraints[name] {
	case constraintConflict:
		return contracts.ErrDuplicate
	case constraintReference:
		return kernel.NewPortError(kernel.PortErrorRejected, "referenced secret resource does not exist", nil)
	case constraintValidation:
		return contracts.ErrInvalid
	default:
		return kernel.NewPortError(kernel.PortErrorInternal, "secrets store constraint violation", nil)
	}
}

func mapSQLState(pqErr *pq.Error) error {
	switch string(pqErr.Code) {
	case uniqueCode:
		return contracts.ErrDuplicate
	case foreignKeyCode:
		return kernel.NewPortError(kernel.PortErrorRejected, "referenced secret resource does not exist", nil)
	case checkCode, notNullCode, exclusionCode:
		return contracts.ErrInvalid
	case guardCode:
		return contracts.ErrRevoked
	case privilegeCode:
		return kernel.NewPortError(kernel.PortErrorRejected, "secrets store privilege denied", nil)
	case serializationCode, deadlockCode, stmtTimeoutCode:
		return kernel.NewPortError(kernel.PortErrorUnavailable, "secrets store temporarily unavailable", nil)
	}
	switch string(pqErr.Code.Class()) {
	case pgClassData:
		return contracts.ErrInvalid
	case pgClassConn, pgClassRes, pgClassObj, pgClassOp:
		return kernel.NewPortError(kernel.PortErrorUnavailable, "secrets store unavailable", nil)
	}
	return kernel.NewPortError(kernel.PortErrorInternal, "secrets store failure", nil)
}

func originate(err error) error {
	return instrument.Originate(contracts.ErrorType(err), err)
}

func exec(ctx context.Context, name, query string, args ...any) error {
	tx, err := txFrom(ctx)
	if err != nil {
		return err
	}
	return instrument.HelperSpan(ctx, name, func(ctx context.Context) error {
		_, execErr := tx.ExecContext(ctx, query, args...)
		return originate(mapError(execErr))
	})
}

type scanner interface {
	Scan(dest ...any) error
}

func selectRows[T any](ctx context.Context, name, query string, scan func(scanner) (T, error), args ...any) ([]T, error) {
	tx, err := txFrom(ctx)
	if err != nil {
		return nil, err
	}
	var out []T
	err = instrument.HelperSpan(ctx, name, func(ctx context.Context) error {
		rows, qErr := tx.QueryContext(ctx, query, args...)
		if qErr != nil {
			return originate(mapError(qErr))
		}
		defer rows.Close()
		for rows.Next() {
			item, scanErr := scan(rows)
			if scanErr != nil {
				return originate(mapError(scanErr))
			}
			out = append(out, item)
		}
		return originate(mapError(rows.Err()))
	})
	return out, err
}

func first[T any](items []T, err error) (T, error) {
	var zero T
	if err != nil {
		return zero, err
	}
	if len(items) == 0 {
		return zero, contracts.ErrNotFound
	}
	return items[0], nil
}

func scanKey(row scanner) (k contracts.TenantKey, err error) {
	err = row.Scan(&k.ID, &k.TenantID, &k.KeyURI, &k.State, &k.CreatedAt)
	return k, err
}

func scanSecret(row scanner) (s contracts.Secret, err error) {
	err = row.Scan(&s.ID, &s.PublicID, &s.TenantID, &s.Path, &s.Type, &s.State, &s.CurrentVersion, &s.CreatedAt, &s.UpdatedAt, &s.RevokedAt)
	return s, err
}

func scanVersion(row scanner) (v contracts.SecretVersion, err error) {
	e := &v.Envelope
	err = row.Scan(&v.ID, &v.TenantID, &v.SecretID, &v.Version, &v.State, &e.Algorithm, &e.KeyURI, &e.EncryptedDEK, &e.Nonce, &e.Ciphertext, &v.CreatedAt, &v.RevokedAt)
	return v, err
}

func scanBool(row scanner) (b bool, err error) {
	err = row.Scan(&b)
	return b, err
}

func scanEvent(row scanner) (ev contracts.OutboxEvent, err error) {
	var payload, headers []byte
	if err = row.Scan(&ev.ID, &ev.TenantID, &ev.AggregateType, &ev.AggregateID, &ev.Type, &payload, &headers, &ev.OccurredAt); err != nil {
		return ev, err
	}
	if err = json.Unmarshal(payload, &ev.Payload); err != nil {
		return ev, err
	}
	err = json.Unmarshal(headers, &ev.Headers)
	return ev, err
}

func (a *PostgresAdapter) InsertTenantKey(ctx context.Context, k contracts.TenantKey) error {
	return exec(ctx, "db.insert tenant_keys", queries.FlowInsertTenantKey, k.ID, k.TenantID, k.KeyURI, k.State, k.CreatedAt)
}

func (a *PostgresAdapter) ActiveTenantKey(ctx context.Context, tenantID string) (contracts.TenantKey, error) {
	return first(selectRows(ctx, "db.select tenant_keys", queries.FlowSelectActiveTenantKey, scanKey, tenantID))
}

func (a *PostgresAdapter) InsertSecret(ctx context.Context, s contracts.Secret) error {
	return exec(ctx, "db.insert secrets", queries.FlowInsertSecret, s.ID, s.PublicID, s.TenantID, s.Path, s.Type, s.State, s.CurrentVersion, s.CreatedAt, s.UpdatedAt)
}

func (a *PostgresAdapter) GetSecret(ctx context.Context, tenantID, path string) (contracts.Secret, error) {
	return first(selectRows(ctx, "db.select secrets", queries.FlowSelectSecret, scanSecret, tenantID, path))
}

func (a *PostgresAdapter) SecretByPublicID(ctx context.Context, tenantID, publicID string) (contracts.Secret, error) {
	return first(selectRows(ctx, "db.select secrets", queries.FlowSelectSecretByPublicID, scanSecret, tenantID, publicID))
}

func (a *PostgresAdapter) LockSecret(ctx context.Context, tenantID, path string) (contracts.Secret, error) {
	return first(selectRows(ctx, "db.select secrets", queries.FlowLockSecret, scanSecret, tenantID, path))
}

func (a *PostgresAdapter) UpdateSecret(ctx context.Context, s contracts.Secret) error {
	return exec(ctx, "db.update secrets", queries.FlowUpdateSecret, s.TenantID, s.ID, s.State, s.CurrentVersion, s.UpdatedAt, s.RevokedAt)
}

func (a *PostgresAdapter) ListSecrets(ctx context.Context, q contracts.ListQuery) ([]contracts.Secret, error) {
	return selectRows(ctx, "db.select secrets", queries.FlowListSecrets, scanSecret, q.TenantID, q.AfterPath, q.Limit)
}

func (a *PostgresAdapter) InsertVersion(ctx context.Context, v contracts.SecretVersion) error {
	e := v.Envelope
	return exec(ctx, "db.insert secret_versions", queries.FlowInsertVersion,
		v.ID, v.TenantID, v.SecretID, v.Version, v.State, e.Algorithm, e.KeyURI, e.EncryptedDEK, e.Nonce, e.Ciphertext, v.CreatedAt)
}

func (a *PostgresAdapter) ListVersions(ctx context.Context, tenantID, secretID string) ([]contracts.SecretVersion, error) {
	return selectRows(ctx, "db.select secret_versions", queries.FlowListVersions, scanVersion, tenantID, secretID)
}

func (a *PostgresAdapter) UpdateVersionState(ctx context.Context, v contracts.SecretVersion) error {
	return exec(ctx, "db.update secret_versions", queries.FlowUpdateVersionState, v.TenantID, v.ID, v.State, v.RevokedAt)
}

func (a *PostgresAdapter) InsertBinding(ctx context.Context, b contracts.Binding) error {
	return exec(ctx, "db.insert secret_bindings", queries.FlowInsertBinding, b.ID, b.TenantID, b.SecretID, b.Subject.Kind, b.Subject.Ref, b.CreatedAt)
}

func (a *PostgresAdapter) HasBinding(ctx context.Context, b contracts.Binding) (bool, error) {
	return first(selectRows(ctx, "db.select secret_bindings", queries.FlowHasBinding, scanBool, b.TenantID, b.SecretID, b.Subject.Kind, b.Subject.Ref))
}

func (a *PostgresAdapter) AppendEvent(ctx context.Context, ev contracts.OutboxEvent) error {
	payload, payloadErr := json.Marshal(ev.Payload)
	headers, headersErr := json.Marshal(ev.Headers)
	if err := errors.Join(payloadErr, headersErr); err != nil {
		return originate(err)
	}
	return exec(ctx, "db.insert secrets_outbox", queries.FlowInsertOutbox,
		ev.ID, ev.TenantID, ev.AggregateType, ev.AggregateID, ev.Type,
		ev.Headers.SchemaVersion, contracts.VisibilityEvents, string(payload), string(headers), ev.OccurredAt)
}

func (a *PostgresAdapter) ClaimPending(ctx context.Context, limit int) ([]contracts.OutboxEvent, error) {
	return selectRows(ctx, "db.select secrets_outbox", queries.FlowClaimPendingOutbox, scanEvent, limit)
}

func (a *PostgresAdapter) MarkPublished(ctx context.Context, tenantID, eventID string) error {
	return exec(ctx, "db.update secrets_outbox", queries.FlowMarkOutboxPublished, tenantID, eventID)
}

func (a *PostgresAdapter) PrunePublished(ctx context.Context, retention time.Duration) error {
	return exec(ctx, "db.call secrets_outbox_prune", queries.FlowPruneOutbox, fmt.Sprintf("%d seconds", int64(retention.Seconds())))
}

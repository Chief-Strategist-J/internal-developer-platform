package adapters

import (
	"context"
	"database/sql"
	"encoding/json"
	stdErrors "errors"
	"internal-developer-platform/src/infra/effect"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/policy-as-code/internal/contracts"
	"internal-developer-platform/src/features/policy-as-code/internal/infrastructure/ports"
	"internal-developer-platform/src/features/policy-as-code/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/errors"
)

const (
	policyDBSchema = "policy_as_code"
	policyDBRole   = "svc_policy_as_code"
)

const (
	SpanSavePolicy                     = "db.insert policies"
	SpanGetPolicyByID                  = "db.select policies"
	SpanGetPolicyByPublicID            = "db.select policies"
	SpanListPoliciesKeyset             = "db.select policies"
	SpanListPolicies                   = "db.select policies"
	SpanListActiveCELPolicies          = "db.select policies"
	SpanUpdatePolicy                   = "db.update policies"
	SpanUpdatePolicyLifecycle          = "db.update policies"
	SpanSoftDeletePolicy               = "db.update policies"
	SpanSaveException                  = "db.insert policy_exceptions"
	SpanGetExceptionByID               = "db.select policy_exceptions"
	SpanGetActiveExceptionsForWorkload = "db.select policy_exceptions"
	SpanUpdateExceptionStatus          = "db.update policy_exceptions"
	SpanReconcileExpiredExceptions     = "db.update policy_exceptions"
	SpanSaveViolation                  = "db.insert policy_violations"
	SpanListActiveViolationsByPolicy   = "db.select policy_violations"
	SpanCountActiveViolationsByPolicy  = "db.select policy_violations"
	SpanResolveViolation               = "db.update policy_violations"

	AttrTenantID         = "db.tenant_id"
	AttrPolicyID         = "db.policy_id"
	AttrPublicID         = "db.public_id"
	AttrWorkloadID       = "db.workload_id"
	AttrNamespace        = "db.namespace"
	AttrViolationID      = "db.violation_id"
	AttrSeverity         = "db.severity"
	AttrEnforcementPoint = "db.enforcement_point"
	AttrSource           = "db.source"

	pqInvalidTextRepresentation  = "22P02"
	ErrPolicyInvalidIDMsg        = "invalid UUID format for tenantId or policy identifier"
	ErrPolicyNotFoundMsg         = "policy not found"
	ErrExceptionNotFoundMsg      = "policy exception not found"
	ErrPolicyConflictMsg         = "policy update conflict: stale version or entity deleted"
	ErrExceptionConflictMsg      = "policy exception update conflict: stale version or entity deleted"
	ErrIllegalStateTransitionMsg = "illegal policy lifecycle state transition"
	ErrEmptyTenantIDMsg          = "tenant id must not be empty"
	ErrEmptyIDMsg                = "id must not be empty"
	ErrEmptyNamespaceMsg         = "namespace must not be empty"
	ErrEmptyWorkloadMsg          = "workload id must not be empty"
)

type PostgresPolicyRepositoryAdapter struct {
	db *sql.DB
}

var _ ports.PolicyRepositoryPort = (*PostgresPolicyRepositoryAdapter)(nil)

func NewPostgresPolicyRepositoryAdapter(db *sql.DB) *PostgresPolicyRepositoryAdapter {
	return &PostgresPolicyRepositoryAdapter{db: db}
}

func (a *PostgresPolicyRepositoryAdapter) SavePolicy(ctx context.Context, policy contracts.PolicyRecord) error {
	return instrument.ClientSpan(ctx, SpanSavePolicy, func(ctx context.Context) error {
		if err := policy.Validate(); err != nil {
			return err
		}
		if err := a.execInsertPolicy(ctx, policy); err != nil {
			return conflictFrom(err)
		}
		return nil
	}, attribute.String(AttrTenantID, policy.TenantID), attribute.String(AttrPolicyID, policy.ID))
}

// The column is a UUID but callers may send any correlation id; the same text always maps to the same UUID.
func correlationUUID(id string) string {
	if _, err := uuid.Parse(id); err == nil {
		return id
	}
	return uuid.NewSHA1(uuid.NameSpaceOID, []byte(id)).String()
}

func (a *PostgresPolicyRepositoryAdapter) withTenantTx(ctx context.Context, tenantID string, fn func(*sql.Tx) error) error {
	return fromExternal(a.runTenantTx(ctx, tenantID, fn))
}

// Application errors keep their own identity; only driver and library errors get an origin stack here.
func fromExternal(err error) error {
	if _, ok := errors.AsApplicationError(err); ok {
		return err
	}
	return instrument.FromExternal(err)
}

func conflictFrom(err error) error {
	var origin *instrument.OriginError
	if stdErrors.As(err, &origin) {
		return errors.NewConflictError(origin.Message)
	}
	return errors.NewConflictError(err.Error())
}

func (a *PostgresPolicyRepositoryAdapter) runTenantTx(ctx context.Context, tenantID string, fn func(*sql.Tx) error) error {
	tx, err := db.BeginFeatureTx(ctx, a.db, db.FeatureTxScope{Schema: policyDBSchema, Role: policyDBRole, TenantID: tenantID})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := fn(tx); err != nil {
		return err
	}
	return effect.Commit(ctx, tx)
}

func (a *PostgresPolicyRepositoryAdapter) execInsertPolicy(ctx context.Context, policy contracts.PolicyRecord) error {
	return a.withTenantTx(ctx, policy.TenantID, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, queries.FLOW_INSERT_POLICY,
			policy.ID, policy.PublicID, policy.TenantID, string(policy.Source),
			policy.ExternalID, correlationUUID(policy.CorrelationID), policy.Name, policy.Description,
			string(policy.EnforcementPoint), string(policy.Severity), string(policy.LifecycleState),
			policy.RuleExpression, policy.Exceptable, policy.DetectionPair,
			policy.Version, policy.CreatedAt, policy.UpdatedAt,
			textArray(policy.AppliesToProviders), textArray(policy.AppliesToTiers), nullableJSON(policy.Rule),
		)
		return err
	})
}

func (a *PostgresPolicyRepositoryAdapter) GetPolicyByID(ctx context.Context, tenantID string, id string) (*contracts.PolicyRecord, error) {
	return instrument.ClientSpanResult(ctx, SpanGetPolicyByID, func(ctx context.Context) (*contracts.PolicyRecord, error) {
		if err := validateTenantAndID(tenantID, id); err != nil {
			return nil, err
		}
		record, err := a.querySinglePolicy(ctx, queries.FLOW_SELECT_POLICY_BY_ID, tenantID, id)
		if err != nil {
			return nil, err
		}
		return record, nil
	}, attribute.String(AttrTenantID, tenantID), attribute.String(AttrPolicyID, id))
}

func (a *PostgresPolicyRepositoryAdapter) GetPolicyByPublicID(ctx context.Context, tenantID string, publicID string) (*contracts.PolicyRecord, error) {
	return instrument.ClientSpanResult(ctx, SpanGetPolicyByPublicID, func(ctx context.Context) (*contracts.PolicyRecord, error) {
		if err := validateTenantAndID(tenantID, publicID); err != nil {
			return nil, err
		}
		record, err := a.querySinglePolicy(ctx, queries.FLOW_SELECT_POLICY_BY_PUBLIC_ID, tenantID, publicID)
		if err != nil {
			return nil, err
		}
		return record, nil
	}, attribute.String(AttrTenantID, tenantID), attribute.String(AttrPublicID, publicID))
}

func validateTenantAndID(tenantID, id string) error {
	if strings.TrimSpace(tenantID) == "" {
		return errors.NewValidationError(ErrEmptyTenantIDMsg)
	}
	if strings.TrimSpace(id) == "" {
		return errors.NewValidationError(ErrEmptyIDMsg)
	}
	return nil
}

func (a *PostgresPolicyRepositoryAdapter) querySinglePolicy(ctx context.Context, query, tenantID, id string) (*contracts.PolicyRecord, error) {
	var record *contracts.PolicyRecord
	err := a.withTenantTx(ctx, tenantID, func(tx *sql.Tx) error {
		rec, err := scanPolicyRecord(tx.QueryRowContext(ctx, query, tenantID, id))
		if err == sql.ErrNoRows {
			return errors.NewNotFoundError(ErrPolicyNotFoundMsg)
		}
		if err != nil {
			return mapPolicyDBError(err)
		}
		record = rec
		return nil
	})
	return record, err
}

func mapPolicyDBError(err error) error {
	var pqErr *pq.Error
	if stdErrors.As(err, &pqErr) && pqErr.Code == pqInvalidTextRepresentation {
		return errors.NewValidationError(ErrPolicyInvalidIDMsg)
	}
	return err
}

func (a *PostgresPolicyRepositoryAdapter) ListPoliciesKeyset(ctx context.Context, filter contracts.KeysetFilterCriteria) ([]contracts.PolicyRecord, error) {
	return instrument.ClientSpanResult(ctx, SpanListPoliciesKeyset, func(ctx context.Context) ([]contracts.PolicyRecord, error) {
		if strings.TrimSpace(filter.TenantID) == "" {
			err := errors.NewValidationError(ErrEmptyTenantIDMsg)
			return nil, err
		}
		limit := normalizePageLimit(filter.PageSize)
		var records []contracts.PolicyRecord
		err := a.withTenantTx(ctx, filter.TenantID, func(tx *sql.Tx) error {
			rows, err := tx.QueryContext(ctx, queries.FLOW_LIST_POLICIES_KEYSET, filter.TenantID, filter.CursorID, limit)
			if err != nil {
				return err
			}
			defer rows.Close()
			records, err = scanPolicyRows(rows)
			return err
		})
		if err != nil {
			return nil, err
		}
		return records, nil
	}, attribute.String(AttrTenantID, filter.TenantID))
}

func (a *PostgresPolicyRepositoryAdapter) ListPolicies(ctx context.Context, tenantID string) ([]contracts.PolicyRecord, error) {
	return a.listPoliciesByQuery(ctx, SpanListPolicies, queries.FLOW_LIST_POLICIES, tenantID)
}

func (a *PostgresPolicyRepositoryAdapter) ListActiveCELPolicies(ctx context.Context, tenantID string) ([]contracts.PolicyRecord, error) {
	return a.listPoliciesByQuery(ctx, SpanListActiveCELPolicies, queries.FLOW_LIST_ACTIVE_CEL_POLICIES, tenantID)
}

func (a *PostgresPolicyRepositoryAdapter) listPoliciesByQuery(ctx context.Context, spanName, query, tenantID string) ([]contracts.PolicyRecord, error) {
	return instrument.ClientSpanResult(ctx, spanName, func(ctx context.Context) ([]contracts.PolicyRecord, error) {
		if strings.TrimSpace(tenantID) == "" {
			err := errors.NewValidationError(ErrEmptyTenantIDMsg)
			return nil, err
		}
		var records []contracts.PolicyRecord
		err := a.withTenantTx(ctx, tenantID, func(tx *sql.Tx) error {
			rows, err := tx.QueryContext(ctx, query, tenantID)
			if err != nil {
				return err
			}
			defer rows.Close()
			records, err = scanPolicyRows(rows)
			return err
		})
		if err != nil {
			return nil, err
		}
		return records, nil
	}, attribute.String(AttrTenantID, tenantID))
}

// textArray keeps a nil list from being written as NULL.
func textArray(v []string) any { return pq.Array(append([]string{}, v...)) }

func nullableJSON(v json.RawMessage) any {
	if len(v) == 0 || string(v) == "null" {
		return nil
	}
	return string(v)
}

func scanPolicyRows(rows *sql.Rows) ([]contracts.PolicyRecord, error) {
	var records []contracts.PolicyRecord
	for rows.Next() {
		record, err := scanPolicyRecord(rows)
		if err != nil {
			return nil, err
		}
		records = append(records, *record)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return records, nil
}

func (a *PostgresPolicyRepositoryAdapter) UpdatePolicy(ctx context.Context, policy contracts.PolicyRecord, expectedVersion int64) error {
	return instrument.ClientSpan(ctx, SpanUpdatePolicy, func(ctx context.Context) error {
		if err := policy.Validate(); err != nil {
			return err
		}
		err := a.withTenantTx(ctx, policy.TenantID, func(tx *sql.Tx) error {
			res, execErr := tx.ExecContext(ctx, queries.FLOW_UPDATE_POLICY,
				policy.Name, policy.Description, policy.RuleExpression, policy.Exceptable,
				policy.DetectionPair, time.Now().UTC(), policy.TenantID, policy.ID, expectedVersion,
				string(policy.Severity),
				textArray(policy.AppliesToProviders), textArray(policy.AppliesToTiers), nullableJSON(policy.Rule),
			)
			if execErr != nil {
				return execErr
			}
			return checkRowsAffected(res, ErrPolicyConflictMsg)
		})
		if err != nil {
			return err
		}
		return nil
	}, attribute.String(AttrTenantID, policy.TenantID), attribute.String(AttrPolicyID, policy.ID))
}

func checkRowsAffected(res sql.Result, conflictMsg string) error {
	rowsAffected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if rowsAffected == 0 {
		return errors.NewConflictError(conflictMsg)
	}
	return nil
}

func (a *PostgresPolicyRepositoryAdapter) UpdatePolicyLifecycle(ctx context.Context, tenantID string, id string, newState contracts.PolicyLifecycleState, expectedVersion int64) error {
	return instrument.ClientSpan(ctx, SpanUpdatePolicyLifecycle, func(ctx context.Context) error {
		existing, err := a.GetPolicyByID(ctx, tenantID, id)
		if err != nil {
			return err
		}
		err = a.withTenantTx(ctx, tenantID, func(tx *sql.Tx) error {
			var valid int
			if qErr := tx.QueryRowContext(ctx, queries.FLOW_VERIFY_STATE_TRANSITION, string(existing.LifecycleState), string(newState)).Scan(&valid); qErr != nil {
				if qErr != sql.ErrNoRows {
					return qErr
				}
				return errors.NewValidationError(ErrIllegalStateTransitionMsg)
			}
			res, uErr := tx.ExecContext(ctx, queries.FLOW_UPDATE_POLICY_LIFECYCLE, string(newState), time.Now().UTC(), tenantID, id, expectedVersion)
			if uErr != nil {
				return uErr
			}
			return checkRowsAffected(res, ErrPolicyConflictMsg)
		})
		if err != nil {
			return err
		}
		return nil
	}, attribute.String(AttrTenantID, tenantID), attribute.String(AttrPolicyID, id))
}

func (a *PostgresPolicyRepositoryAdapter) SoftDeletePolicy(ctx context.Context, tenantID string, id string, expectedVersion int64) error {
	return instrument.ClientSpan(ctx, SpanSoftDeletePolicy, func(ctx context.Context) error {
		err := a.withTenantTx(ctx, tenantID, func(tx *sql.Tx) error {
			res, execErr := tx.ExecContext(ctx, queries.FLOW_SOFT_DELETE_POLICY, time.Now().UTC(), tenantID, id, expectedVersion)
			if execErr != nil {
				return execErr
			}
			return checkRowsAffected(res, ErrPolicyConflictMsg)
		})
		if err != nil {
			return err
		}
		return nil
	}, attribute.String(AttrTenantID, tenantID), attribute.String(AttrPolicyID, id))
}

func (a *PostgresPolicyRepositoryAdapter) SaveException(ctx context.Context, exception contracts.PolicyExceptionRecord) error {
	return instrument.ClientSpan(ctx, SpanSaveException, func(ctx context.Context) error {
		if err := exception.Validate(); err != nil {
			return err
		}
		err := a.withTenantTx(ctx, exception.TenantID, func(tx *sql.Tx) error {
			_, execErr := tx.ExecContext(ctx, queries.FLOW_INSERT_EXCEPTION,
				exception.ID, exception.PublicID, exception.TenantID, exception.PolicyID,
				exception.WorkloadID, exception.Namespace, exception.ApproverID, exception.Justification,
				string(exception.Status), exception.ExpiresAt, correlationUUID(exception.CorrelationID),
				exception.Version, exception.CreatedAt, exception.UpdatedAt,
			)
			return execErr
		})
		if err != nil {
			return conflictFrom(err)
		}
		return nil
	}, attribute.String(AttrTenantID, exception.TenantID), attribute.String(AttrPolicyID, exception.PolicyID))
}

func (a *PostgresPolicyRepositoryAdapter) GetExceptionByID(ctx context.Context, tenantID string, id string) (*contracts.PolicyExceptionRecord, error) {
	return instrument.ClientSpanResult(ctx, SpanGetExceptionByID, func(ctx context.Context) (*contracts.PolicyExceptionRecord, error) {
		if err := validateTenantAndID(tenantID, id); err != nil {
			return nil, err
		}
		record, err := a.querySingleException(ctx, tenantID, id)
		if err != nil {
			return nil, err
		}
		return record, nil
	}, attribute.String(AttrTenantID, tenantID), attribute.String(AttrPolicyID, id))
}

func (a *PostgresPolicyRepositoryAdapter) querySingleException(ctx context.Context, tenantID, id string) (*contracts.PolicyExceptionRecord, error) {
	var record *contracts.PolicyExceptionRecord
	err := a.withTenantTx(ctx, tenantID, func(tx *sql.Tx) error {
		rec, scanErr := scanExceptionRecord(tx.QueryRowContext(ctx, queries.FLOW_SELECT_EXCEPTION_BY_ID, tenantID, id))
		if scanErr == sql.ErrNoRows {
			return errors.NewNotFoundError(ErrExceptionNotFoundMsg)
		}
		if scanErr != nil {
			return scanErr
		}
		record = rec
		return nil
	})
	return record, err
}

func (a *PostgresPolicyRepositoryAdapter) GetActiveExceptionsForWorkload(ctx context.Context, tenantID string, namespace string, workloadID string) ([]contracts.PolicyExceptionRecord, error) {
	return instrument.ClientSpanResult(ctx, SpanGetActiveExceptionsForWorkload, func(ctx context.Context) ([]contracts.PolicyExceptionRecord, error) {
		if err := validateWorkloadQueryParams(tenantID, namespace, workloadID); err != nil {
			return nil, err
		}
		var records []contracts.PolicyExceptionRecord
		err := a.withTenantTx(ctx, tenantID, func(tx *sql.Tx) error {
			rows, qErr := tx.QueryContext(ctx, queries.FLOW_SELECT_ACTIVE_EXCEPTIONS_FOR_WORKLOAD, tenantID, namespace, workloadID, time.Now().UTC())
			if qErr != nil {
				return qErr
			}
			defer rows.Close()
			records, qErr = scanExceptionRows(rows)
			return qErr
		})
		if err != nil {
			return nil, err
		}
		return records, nil
	}, attribute.String(AttrTenantID, tenantID), attribute.String(AttrNamespace, namespace), attribute.String(AttrWorkloadID, workloadID))
}

func validateWorkloadQueryParams(tenantID, namespace, workloadID string) error {
	if strings.TrimSpace(tenantID) == "" {
		return errors.NewValidationError(ErrEmptyTenantIDMsg)
	}
	if strings.TrimSpace(namespace) == "" {
		return errors.NewValidationError(ErrEmptyNamespaceMsg)
	}
	if strings.TrimSpace(workloadID) == "" {
		return errors.NewValidationError(ErrEmptyWorkloadMsg)
	}
	return nil
}

func scanExceptionRows(rows *sql.Rows) ([]contracts.PolicyExceptionRecord, error) {
	var records []contracts.PolicyExceptionRecord
	for rows.Next() {
		record, err := scanExceptionRecord(rows)
		if err != nil {
			return nil, err
		}
		records = append(records, *record)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return records, nil
}

func (a *PostgresPolicyRepositoryAdapter) UpdateExceptionStatus(ctx context.Context, tenantID string, id string, newStatus contracts.ExceptionStatus, expectedVersion int64) error {
	return instrument.ClientSpan(ctx, SpanUpdateExceptionStatus, func(ctx context.Context) error {
		if err := validateTenantAndID(tenantID, id); err != nil {
			return err
		}
		err := a.withTenantTx(ctx, tenantID, func(tx *sql.Tx) error {
			res, execErr := tx.ExecContext(ctx, queries.FLOW_UPDATE_EXCEPTION_STATUS, string(newStatus), time.Now().UTC(), tenantID, id, expectedVersion)
			if execErr != nil {
				return execErr
			}
			return checkRowsAffected(res, ErrExceptionConflictMsg)
		})
		if err != nil {
			return err
		}
		return nil
	}, attribute.String(AttrTenantID, tenantID), attribute.String(AttrPolicyID, id))
}

func (a *PostgresPolicyRepositoryAdapter) ReconcileExpiredExceptions(ctx context.Context, tenantID string, now time.Time) (int, error) {
	return instrument.ClientSpanResult(ctx, SpanReconcileExpiredExceptions, func(ctx context.Context) (int, error) {
		if strings.TrimSpace(tenantID) == "" {
			err := errors.NewValidationError(ErrEmptyTenantIDMsg)
			return 0, err
		}
		var rowsAffected int64
		err := a.withTenantTx(ctx, tenantID, func(tx *sql.Tx) error {
			res, execErr := tx.ExecContext(ctx, queries.FLOW_RECONCILE_EXPIRED_EXCEPTIONS, now, tenantID, now)
			if execErr != nil {
				return execErr
			}
			rowsAffected, execErr = res.RowsAffected()
			return execErr
		})
		if err != nil {
			return 0, err
		}
		return int(rowsAffected), nil
	}, attribute.String(AttrTenantID, tenantID))
}

type rowScanner interface {
	Scan(dest ...interface{}) error
}

func scanPolicyRecord(scanner rowScanner) (*contracts.PolicyRecord, error) {
	var rec contracts.PolicyRecord
	var source, enforcement, severity, lifecycle string

	err := scanner.Scan(
		&rec.ID, &rec.PublicID, &rec.TenantID, &source, &rec.ExternalID,
		&rec.CorrelationID, &rec.Name, &rec.Description, &enforcement,
		&severity, &lifecycle, &rec.RuleExpression, &rec.Exceptable,
		&rec.DetectionPair, &rec.Version, &rec.CreatedAt, &rec.UpdatedAt, &rec.DeletedAt,
		(*pq.StringArray)(&rec.AppliesToProviders), (*pq.StringArray)(&rec.AppliesToTiers), (*[]byte)(&rec.Rule),
	)
	if err != nil {
		return nil, err
	}

	rec.Source = contracts.PolicySource(source)
	rec.EnforcementPoint = contracts.EnforcementPoint(enforcement)
	rec.Severity = contracts.PolicySeverity(severity)
	rec.LifecycleState = contracts.PolicyLifecycleState(lifecycle)
	return &rec, nil
}

func scanExceptionRecord(scanner rowScanner) (*contracts.PolicyExceptionRecord, error) {
	var rec contracts.PolicyExceptionRecord
	var status string

	err := scanner.Scan(
		&rec.ID, &rec.PublicID, &rec.TenantID, &rec.PolicyID, &rec.WorkloadID,
		&rec.Namespace, &rec.ApproverID, &rec.Justification, &status, &rec.ExpiresAt,
		&rec.CorrelationID, &rec.Version, &rec.CreatedAt, &rec.UpdatedAt, &rec.DeletedAt,
	)
	if err != nil {
		return nil, err
	}

	rec.Status = contracts.ExceptionStatus(status)
	return &rec, nil
}

func (a *PostgresPolicyRepositoryAdapter) SaveViolation(ctx context.Context, v contracts.PolicyViolationRecord) error {
	return instrument.ClientSpan(ctx, SpanSaveViolation, func(ctx context.Context) error {
		if err := v.Validate(); err != nil {
			return err
		}
		if err := a.execInsertViolation(ctx, v); err != nil {
			return conflictFrom(err)
		}
		return nil
	}, violationSpanAttrs(v)...)
}

func violationSpanAttrs(v contracts.PolicyViolationRecord) []attribute.KeyValue {
	return []attribute.KeyValue{
		attribute.String(AttrTenantID, v.TenantID),
		attribute.String(AttrPolicyID, v.PolicyID),
		attribute.String(AttrPublicID, v.PublicID),
		attribute.String(AttrWorkloadID, v.WorkloadID),
		attribute.String(AttrNamespace, v.Namespace),
		attribute.String(AttrSeverity, string(v.Severity)),
		attribute.String(AttrEnforcementPoint, string(v.EnforcementPoint)),
		attribute.String(AttrSource, v.Source),
	}
}

func (a *PostgresPolicyRepositoryAdapter) execInsertViolation(ctx context.Context, v contracts.PolicyViolationRecord) error {
	return a.withTenantTx(ctx, v.TenantID, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, queries.FLOW_INSERT_VIOLATION,
			v.ID, v.PublicID, v.TenantID, v.PolicyID, v.Source, v.ExternalID,
			correlationUUID(v.CorrelationID), v.WorkloadID, v.Namespace, string(v.Severity),
			string(v.EnforcementPoint), string(v.Status), v.Message, v.DetectionPair,
			v.Version, v.CreatedAt, v.UpdatedAt,
		)
		return err
	})
}

func (a *PostgresPolicyRepositoryAdapter) ListActiveViolationsByPolicy(ctx context.Context, tenantID string, policyID string) ([]contracts.PolicyViolationRecord, error) {
	return instrument.ClientSpanResult(ctx, SpanListActiveViolationsByPolicy, func(ctx context.Context) ([]contracts.PolicyViolationRecord, error) {
		var result []contracts.PolicyViolationRecord
		err := a.withTenantTx(ctx, tenantID, func(tx *sql.Tx) error {
			rows, qErr := tx.QueryContext(ctx, queries.FLOW_SELECT_ACTIVE_VIOLATIONS_BY_POLICY, tenantID, policyID)
			if qErr != nil {
				return mapPolicyDBError(qErr)
			}
			defer rows.Close()
			result, qErr = scanViolationRows(rows)
			return qErr
		})
		if err != nil {
			return nil, err
		}
		return result, nil
	}, attribute.String(AttrTenantID, tenantID), attribute.String(AttrPolicyID, policyID))
}

func scanViolationRows(rows *sql.Rows) ([]contracts.PolicyViolationRecord, error) {
	var result []contracts.PolicyViolationRecord
	for rows.Next() {
		rec, err := scanViolationRecord(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, *rec)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

func (a *PostgresPolicyRepositoryAdapter) CountActiveViolationsByPolicy(ctx context.Context, tenantID string, policyID string) (int, error) {
	return instrument.ClientSpanResult(ctx, SpanCountActiveViolationsByPolicy, func(ctx context.Context) (int, error) {
		var count int
		err := a.withTenantTx(ctx, tenantID, func(tx *sql.Tx) error {
			return tx.QueryRowContext(ctx, queries.FLOW_COUNT_ACTIVE_VIOLATIONS_BY_POLICY, tenantID, policyID).Scan(&count)
		})
		if err != nil {
			return 0, err
		}
		return count, nil
	}, attribute.String(AttrTenantID, tenantID), attribute.String(AttrPolicyID, policyID))
}

func (a *PostgresPolicyRepositoryAdapter) ResolveViolation(ctx context.Context, tenantID string, violationID string, expectedVersion int64) error {
	return instrument.ClientSpan(ctx, SpanResolveViolation, func(ctx context.Context) error {
		err := a.withTenantTx(ctx, tenantID, func(tx *sql.Tx) error {
			res, execErr := tx.ExecContext(ctx, queries.FLOW_RESOLVE_VIOLATION, time.Now().UTC(), tenantID, violationID, expectedVersion)
			if execErr != nil {
				return mapPolicyDBError(execErr)
			}
			return checkRowsAffected(res, "violation conflict or not found")
		})
		if err != nil {
			return err
		}
		return nil
	}, attribute.String(AttrTenantID, tenantID), attribute.String(AttrViolationID, violationID))
}

func scanViolationRecord(scanner rowScanner) (*contracts.PolicyViolationRecord, error) {
	var rec contracts.PolicyViolationRecord
	var severity, enforcement, status string

	err := scanner.Scan(
		&rec.ID, &rec.PublicID, &rec.TenantID, &rec.PolicyID, &rec.Source,
		&rec.ExternalID, &rec.CorrelationID, &rec.WorkloadID, &rec.Namespace,
		&severity, &enforcement, &status, &rec.Message, &rec.DetectionPair,
		&rec.Version, &rec.CreatedAt, &rec.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}

	rec.Severity = contracts.PolicySeverity(severity)
	rec.EnforcementPoint = contracts.EnforcementPoint(enforcement)
	rec.Status = contracts.PolicyViolationStatus(status)
	return &rec, nil
}

func normalizePageLimit(pageSize int) int {
	if pageSize <= 0 {
		return contracts.DefaultPageSize
	}
	if pageSize > contracts.MaxPageSize {
		return contracts.MaxPageSize
	}
	return pageSize
}

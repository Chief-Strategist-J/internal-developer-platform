/*
ALGORITHM & ARCHITECTURE BLUEPRINT: POSTGRES SQLSTATE & CONSTRAINT MAPPER (AP-37a, DC-105)

 1. Role:
    - Maps PostgreSQL driver errors (by constraint name first, then SQLSTATE class) into typed PortError
    values and catalog ApplicationError instances without leaking SQL or database internals.
 2. Invariants:
    - Zero inline comments inside function bodies (C-01).
*/
package db

import (
	stdErrors "errors"
	"strings"

	"github.com/lib/pq"

	"internal-developer-platform/src/shared/constants"
	sharedErrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/kernel"
)

func MapPostgresError(err error, naturalConstraints map[string]string, ruleByConstraint map[string]string) error {
	if err == nil {
		return nil
	}
	var pqErr *pq.Error
	if !stdErrors.As(err, &pqErr) {
		return err
	}
	if mapped := mapConstraintViolation(pqErr, naturalConstraints, ruleByConstraint); mapped != nil {
		return mapped
	}
	return mapStorageCondition(pqErr)
}

func mapConstraintViolation(pqErr *pq.Error, nat, rules map[string]string) error {
	switch pqErr.Code {
	case "23505":
		if msg, isNat := nat[pqErr.Constraint]; isNat || strings.Contains(pqErr.Constraint, "natural") {
			if msg == "" {
				msg = "resource with natural key already exists"
			}
			return &kernel.PortError{Kind: kernel.PortErrorConflict, Reason: constants.ErrCodeDuplicateResource, Message: msg}
		}
		return &kernel.PortError{Kind: kernel.PortErrorInternal, Message: "identifier uniqueness violation"}
	case "23503":
		if ruleID, ok := rules[pqErr.Constraint]; ok {
			return sharedErrors.NewRuleViolationError(ruleID, "referenced resource does not exist")
		}
		return &kernel.PortError{Kind: kernel.PortErrorInternal, Message: "foreign key constraint violation"}
	case "23514", "23P01":
		ruleID := pqErr.Constraint
		if mapped, ok := rules[pqErr.Constraint]; ok {
			ruleID = mapped
		}
		if ruleID == "" {
			ruleID = "DB_CONSTRAINT"
		}
		return sharedErrors.NewRuleViolationError(ruleID, "constraint rule violated")
	case "23502":
		if ruleID, ok := rules[pqErr.Constraint]; ok {
			return sharedErrors.NewRuleViolationError(ruleID, "required value missing")
		}
		return &kernel.PortError{Kind: kernel.PortErrorInternal, Message: "required column null violation"}
	}
	return nil
}

func mapStorageCondition(pqErr *pq.Error) error {
	switch pqErr.Code {
	case "40001", "40P01", "53300":
		return &kernel.PortError{Kind: kernel.PortErrorUnavailable, Message: "storage temporarily overloaded", Retryable: true}
	case "25006":
		return &kernel.PortError{Kind: kernel.PortErrorUnavailable, Message: "storage in read-only failover mode", Retryable: true}
	case "57014":
		return sharedErrors.NewDeadlineExceededError("storage statement deadline exceeded")
	case "42501":
		return &kernel.PortError{Kind: kernel.PortErrorInternal, Message: "storage security policy refusal"}
	case "22023":
		return &kernel.PortError{Kind: kernel.PortErrorInternal, Message: "storage tenant context error"}
	default:
		if strings.HasPrefix(string(pqErr.Code), "08") || strings.HasPrefix(string(pqErr.Code), "53") {
			return &kernel.PortError{Kind: kernel.PortErrorUnavailable, Message: "storage dependency unavailable", Retryable: true}
		}
		return &kernel.PortError{Kind: kernel.PortErrorInternal, Message: "storage execution error"}
	}
}

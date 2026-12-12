/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY DOMAIN ERRORS (V.3 role 05, H-30, H-32)

 1. Role:
    - Typed domain errors. Store failures are kernel.PortError values tagged with exactly one of the nine kinds by the adapters.
 2. Invariants:
    - InvalidError carries one pointer per offending input so the REST layer fills errors[] without parsing messages.
    - ErrNotFound means "no visible spans for this tenant", never a vendor 404.
    - Zero inline comments below this header.
*/
package contracts

import (
	"errors"
	"fmt"
)

var (
	ErrInvalid  = errors.New("invalid observability request")
	ErrNotFound = errors.New("trace not found")
	ErrCursor   = errors.New("invalid pagination cursor")
	ErrDisabled = errors.New("centralized observability is switched off")
)

type FieldIssue struct {
	Pointer string
	Detail  string
	Rule    string
}

type InvalidError struct {
	Issues []FieldIssue
}

func (e *InvalidError) Error() string {
	return fmt.Sprintf("%s: %d issue(s)", ErrInvalid.Error(), len(e.Issues))
}

func (e *InvalidError) Is(target error) bool { return target == ErrInvalid }

func QueryIssue(name, detail, rule string) *InvalidError {
	return &InvalidError{Issues: []FieldIssue{{Pointer: QueryPointerPrefix + name, Detail: detail, Rule: rule}}}
}

func PathIssue(name, detail string) *InvalidError {
	return &InvalidError{Issues: []FieldIssue{{Pointer: PathPointerPrefix + name, Detail: detail, Rule: RuleValidation}}}
}

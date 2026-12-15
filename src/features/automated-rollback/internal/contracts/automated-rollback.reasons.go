/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ROLLBACK REASONS CONTRACT (V.3 role 04, DC-75, API v2.0)

 1. Purpose:
    - RollbackReason is one selectable reason {code,label,category}; the standard rows are global reference data,
    tenants may add their own (tenant-scoped, FORCE RLS).
 2. Invariants:
    - Closed request schema; code and label are validated at the boundary; creating the same reason twice is idempotent.
    - Zero inline comments below this header.
*/
package contracts

import (
	"regexp"
	"strings"
	"unicode"

	sharederrors "internal-developer-platform/src/shared/errors"
)

const (
	ReasonCategoryCanaryAbort   = "CANARY_ABORT"
	ReasonCategoryPostPromotion = "POST_PROMOTION"
	MaxReasonLabelLen           = 128
	RuleIDRB16                  = "RB-17"
	MsgReasonCode               = "code must start with a lowercase letter and use lowercase letters, digits and underscores, at most 64 characters"
	MsgReasonLabel              = "label is required, single line, at most 128 characters"
	MsgReasonCategory           = "category must be CANARY_ABORT or POST_PROMOTION"
	MsgReasonConflict           = "a rollback reason with this code already exists with a different label or category"
)

var reasonCodeRegex = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)

type RollbackReason struct {
	Code     string `json:"code"`
	Label    string `json:"label"`
	Category string `json:"category"`
}

func ValidateRollbackReason(in RollbackReason) (RollbackReason, error) {
	out := RollbackReason{Code: strings.TrimSpace(in.Code), Label: strings.TrimSpace(in.Label), Category: strings.TrimSpace(in.Category)}
	if !reasonCodeRegex.MatchString(out.Code) {
		return out, reasonFieldError("/code", MsgReasonCode)
	}
	if out.Label == "" || len(out.Label) > MaxReasonLabelLen || strings.IndexFunc(out.Label, unicode.IsControl) >= 0 {
		return out, reasonFieldError("/label", MsgReasonLabel)
	}
	if out.Category != ReasonCategoryCanaryAbort && out.Category != ReasonCategoryPostPromotion {
		return out, reasonFieldError("/category", MsgReasonCategory)
	}
	return out, nil
}

func reasonFieldError(pointer, detail string) error {
	return sharederrors.NewValidationError(detail, sharederrors.ProblemFieldError{Pointer: pointer, Detail: detail, Rule: RuleIDRB16})
}

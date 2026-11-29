/*
ALGORITHM & ARCHITECTURE BLUEPRINT: COST ALLOCATION INGRESS SCHEMA VALIDATION (V.3 role 03, G-01, I-07, I-140)

1. Purpose:
   - Strict-parse gate for AllocationInput: rejects, never repairs. Checks run in a fixed order:
     identity, months, currency, lines, requests and rule sets.
2. Invariants:
   - One currency per run, equal to the invoice currency; no conversion exists (D-CURRENCY).
   - Statements are keyed by invoice month: every line must carry the run's invoice month (EC-C01).
   - Identifiers are canonical (no leading or trailing whitespace) and unique; unsupported bases are rejected.
   - Each check is a small pure function within the 30-line and complexity-10 limits.
   - Zero inline comments below this header.
*/

package contracts

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

var (
	ErrEmptyRunID           = errors.New("runId must be 1-128 characters of letters, digits, dot, underscore or hyphen")
	ErrInvalidMonth         = errors.New("months must be YYYY-MM")
	ErrInvalidSource        = errors.New("source must be EXPORT or ESTIMATE")
	ErrInvalidCurrency      = errors.New("currency must be a 3-letter uppercase code")
	ErrMixedCurrency        = errors.New("all amounts must use the invoice currency; conversion is not defined")
	ErrInvoiceMonthMismatch = errors.New("every line must carry the run invoice month")
	ErrInvalidLine          = errors.New("billing line is invalid")
	ErrDuplicateLine        = errors.New("billing line ids must be unique")
	ErrInvalidRequests      = errors.New("namespace requests are invalid")
	ErrNoRuleSets           = errors.New("at least one rule set is required")
	ErrUnsupportedBasis     = errors.New("only the REQUESTS allocation basis is supported")
	ErrInvalidIdleSpread    = errors.New("idleSpread must be BY_REQUEST_SHARE or PLATFORM")
	ErrEmptyPlatformCenter  = errors.New("platformCostCenter is required")
)

var (
	monthPattern    = regexp.MustCompile(`^\d{4}-(0[1-9]|1[0-2])$`)
	currencyPattern = regexp.MustCompile(`^[A-Z]{3}$`)
	runIDPattern    = regexp.MustCompile(`^[A-Za-z0-9._-]{1,128}$`)
)

func isCanonical(value string) bool {
	return value != "" && value == strings.TrimSpace(value)
}

func isKnownCostType(value CostType) bool {
	switch value {
	case CostTypeNodeCompute, CostTypeNodeDisk, CostTypeDedicated, CostTypeNetwork,
		CostTypeLogging, CostTypeSystemOverhead, CostTypeIdle, CostTypeOther:
		return true
	}
	return false
}

func isKnownSource(value SourceKind) bool {
	switch value {
	case SourceKindExport, SourceKindEstimate:
		return true
	}
	return false
}

func isKnownIdleSpread(value IdleSpread) bool {
	switch value {
	case IdleSpreadByRequestShare, IdleSpreadPlatform:
		return true
	}
	return false
}

func evaluateIdentity(input AllocationInput) error {
	if !runIDPattern.MatchString(input.RunID) {
		return ErrEmptyRunID
	}
	if !isKnownSource(input.Source) {
		return fmt.Errorf("%w: %s", ErrInvalidSource, input.Source)
	}
	if !isCanonical(input.PlatformCostCenter) {
		return ErrEmptyPlatformCenter
	}
	return nil
}

func evaluateMonthsAndCurrency(input AllocationInput) error {
	if !monthPattern.MatchString(input.InvoiceMonth) || input.Invoice.InvoiceMonth != input.InvoiceMonth {
		return fmt.Errorf("%w: invoiceMonth=%s invoice=%s", ErrInvalidMonth, input.InvoiceMonth, input.Invoice.InvoiceMonth)
	}
	if !currencyPattern.MatchString(input.Invoice.Currency) {
		return fmt.Errorf("%w: %s", ErrInvalidCurrency, input.Invoice.Currency)
	}
	return nil
}

func evaluateLine(input AllocationInput, line BillingLine) error {
	if !isCanonical(line.ID) || !isKnownCostType(line.CostType) {
		return fmt.Errorf("%w: id=%q type=%s", ErrInvalidLine, line.ID, line.CostType)
	}
	if line.InvoiceMonth != input.InvoiceMonth {
		return fmt.Errorf("%w: line %s has %s", ErrInvoiceMonthMismatch, line.ID, line.InvoiceMonth)
	}
	if !monthPattern.MatchString(line.UsageMonth) {
		return fmt.Errorf("%w: line %s usageMonth %s", ErrInvalidMonth, line.ID, line.UsageMonth)
	}
	if line.Currency != input.Invoice.Currency {
		return fmt.Errorf("%w: line %s has %s", ErrMixedCurrency, line.ID, line.Currency)
	}
	return nil
}

func evaluateLines(input AllocationInput) error {
	seen := make(map[string]struct{}, len(input.Lines))
	for _, line := range input.Lines {
		if err := evaluateLine(input, line); err != nil {
			return err
		}
		if _, duplicate := seen[line.ID]; duplicate {
			return fmt.Errorf("%w: %s", ErrDuplicateLine, line.ID)
		}
		seen[line.ID] = struct{}{}
	}
	return nil
}

func evaluateRequests(input AllocationInput) error {
	seen := make(map[string]struct{}, len(input.Requests))
	for _, request := range input.Requests {
		if !isCanonical(request.Namespace) || !isCanonical(request.TenantID) || request.Weight < 0 {
			return fmt.Errorf("%w: namespace=%q", ErrInvalidRequests, request.Namespace)
		}
		if _, duplicate := seen[request.Namespace]; duplicate {
			return fmt.Errorf("%w: duplicate namespace %s", ErrInvalidRequests, request.Namespace)
		}
		seen[request.Namespace] = struct{}{}
	}
	return nil
}

func evaluateRuleSets(input AllocationInput) error {
	if len(input.RuleSets) == 0 {
		return ErrNoRuleSets
	}
	for _, ruleSet := range input.RuleSets {
		if !isCanonical(ruleSet.Version) || !monthPattern.MatchString(ruleSet.EffectiveFrom) {
			return fmt.Errorf("%w: rule set %q effectiveFrom %q", ErrInvalidMonth, ruleSet.Version, ruleSet.EffectiveFrom)
		}
		if ruleSet.Basis != AllocationBasisRequests {
			return fmt.Errorf("%w: %s", ErrUnsupportedBasis, ruleSet.Basis)
		}
		if !isKnownIdleSpread(ruleSet.IdleSpread) {
			return fmt.Errorf("%w: %s", ErrInvalidIdleSpread, ruleSet.IdleSpread)
		}
	}
	return nil
}

func EvaluateInputSchema(input AllocationInput) error {
	checks := []func(AllocationInput) error{
		evaluateIdentity, evaluateMonthsAndCurrency, evaluateLines, evaluateRequests, evaluateRuleSets,
	}
	for _, check := range checks {
		if err := check(input); err != nil {
			return err
		}
	}
	return nil
}

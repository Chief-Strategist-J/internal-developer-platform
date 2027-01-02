/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CLOUD COST & BUDGET DOMAIN RULES (CA-21, I-140)

 1. Role:
    - Pure domain validation for cloud cost date windows, provider filters, forecast bounds,
    decimal string -> minor integer conversion, and budget create/patch validation.
 2. Invariants:
    - Zero float parsing for money inputs; decimals parse purely via integer digits.
    - Every function <= 30 lines, <= 5 parameters, zero inline comments below header.
*/
package rules

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"internal-developer-platform/src/features/cost-allocation/internal/contracts"
	sharederrors "internal-developer-platform/src/shared/errors"
)

var (
	cloudCurrencyRe = regexp.MustCompile(`^[A-Z]{3}$`)
	cloudIDRe       = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,128}$`)
)

type BudgetRuleLimits struct {
	MaxThresholds int
	MaxChannels   int
	MinPercent    int
	MaxPercent    int
}

func ParseDateWindow(fromRaw, toRaw string) (time.Time, time.Time, error) {
	from, err := time.Parse("2006-01-02", strings.TrimSpace(fromRaw))
	if err != nil {
		return time.Time{}, time.Time{}, sharederrors.NewValidationError("from query parameter must be a valid YYYY-MM-DD date").AtQuery("from")
	}
	to, err := time.Parse("2006-01-02", strings.TrimSpace(toRaw))
	if err != nil {
		return time.Time{}, time.Time{}, sharederrors.NewValidationError("to query parameter must be a valid YYYY-MM-DD date").AtQuery("to")
	}
	if to.Before(from) {
		return time.Time{}, time.Time{}, sharederrors.NewValidationError("to date must be on or after from date").AtQuery("from", "to")
	}
	return from, to, nil
}

func ValidateProviderFilter(provider string) error {
	trimmed := strings.TrimSpace(provider)
	if trimmed != "" && trimmed != "AWS" && trimmed != "GCP" {
		return sharederrors.NewValidationError("provider must be AWS or GCP").AtQuery("provider")
	}
	return nil
}

func ValidateTrendGranularity(raw, defaultGranularity string) (string, error) {
	g := strings.TrimSpace(raw)
	if g == "" {
		g = defaultGranularity
	}
	if g != contracts.GranularityDaily && g != contracts.GranularityMonthly {
		return "", sharederrors.NewValidationError("granularity must be DAILY or MONTHLY").AtQuery("granularity")
	}
	return g, nil
}

func ParseForecastHorizon(raw string, defDays, maxDays int) (int, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return defDays, nil
	}
	v, err := strconv.Atoi(trimmed)
	if err != nil || v < 1 || v > maxDays {
		return 0, sharederrors.NewValidationError(fmt.Sprintf("horizonDays must be between 1 and %d", maxDays)).At("horizonDays")
	}
	return v, nil
}

func ParseBudgetIfMatch(raw string) (int64, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return 0, sharederrors.NewPreconditionRequiredError("If-Match header is required for budget mutations")
	}
	v, err := strconv.ParseInt(strings.Trim(strings.TrimPrefix(trimmed, "W/"), "\""), 10, 64)
	if err != nil || v < 1 {
		return 0, sharederrors.NewPreconditionFailedError("If-Match must be a positive integer ETag version")
	}
	return v, nil
}

func ParseMoneyToMinor(m contracts.CloudMoney) (int64, error) {
	if !cloudCurrencyRe.MatchString(m.Currency) {
		return 0, sharederrors.NewValidationError("money currency must be a 3-letter ISO code").At("currency")
	}
	raw := strings.TrimSpace(m.Amount)
	if raw == "" || strings.HasPrefix(raw, "-") {
		return 0, sharederrors.NewValidationError("money amount must be a non-negative decimal string").At("amount")
	}
	parts := strings.Split(raw, ".")
	if len(parts) > 2 {
		return 0, sharederrors.NewValidationError("money amount is malformed").At("amount")
	}
	whole, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return 0, sharederrors.NewValidationError("money amount integer part is invalid").At("amount")
	}
	frac := int64(0)
	if len(parts) == 2 {
		f := (parts[1] + "00")[:2]
		frac, err = strconv.ParseInt(f, 10, 64)
		if err != nil {
			return 0, sharederrors.NewValidationError("money amount fractional part is invalid").At("amount")
		}
	}
	return whole*100 + frac, nil
}

func FormatMinorAsMoney(minor int64, currency string) contracts.CloudMoney {
	sign := ""
	if minor < 0 {
		sign = "-"
		minor = -minor
	}
	return contracts.CloudMoney{
		Amount:   fmt.Sprintf("%s%d.%02d", sign, minor/100, minor%100),
		Currency: currency,
	}
}

func ValidateCreateBudget(req contracts.CreateBudgetRequest, lim BudgetRuleLimits) (int64, error) {
	if len(strings.TrimSpace(req.Name)) < 3 || len(req.Name) > 64 {
		return 0, sharederrors.NewValidationError("budget name must be between 3 and 64 characters").At("name")
	}
	if !isValidBudgetScope(req.Scope) {
		return 0, sharederrors.NewValidationError("budget scope.type must be TENANT, PROVIDER, ACCOUNT, PROJECT, or ENVIRONMENT").At("scope/type")
	}
	if req.Period != "MONTHLY" && req.Period != "QUARTERLY" && req.Period != "YEARLY" {
		return 0, sharederrors.NewValidationError("budget period must be MONTHLY, QUARTERLY, or YEARLY").At("period")
	}
	if err := validateThresholds(req.Thresholds, lim); err != nil {
		return 0, err
	}
	if err := validateChannels(req.NotificationChannels, lim.MaxChannels); err != nil {
		return 0, err
	}
	return ParseMoneyToMinor(req.Amount)
}

func ApplyBudgetPatch(cur contracts.BudgetRecord, req contracts.UpdateBudgetRequest, lim BudgetRuleLimits) (contracts.BudgetRecord, error) {
	if req.Name == nil && req.Amount == nil && req.Thresholds == nil && req.NotificationChannels == nil {
		return cur, sharederrors.NewValidationError("at least one field must be provided to update a budget")
	}
	next := cur
	if req.Name != nil {
		trimmed := strings.TrimSpace(*req.Name)
		if len(trimmed) < 3 || len(trimmed) > 64 {
			return cur, sharederrors.NewValidationError("budget name must be between 3 and 64 characters").At("name")
		}
		next.Name = trimmed
	}
	if req.Amount != nil {
		minor, err := ParseMoneyToMinor(*req.Amount)
		if err != nil {
			return cur, err
		}
		next.AmountMinor, next.Currency = minor, req.Amount.Currency
	}
	return applyBudgetLists(next, req, lim)
}

func applyBudgetLists(next contracts.BudgetRecord, req contracts.UpdateBudgetRequest, lim BudgetRuleLimits) (contracts.BudgetRecord, error) {
	if req.Thresholds != nil {
		if err := validateThresholds(*req.Thresholds, lim); err != nil {
			return next, err
		}
		next.Thresholds = *req.Thresholds
	}
	if req.NotificationChannels != nil {
		if err := validateChannels(*req.NotificationChannels, lim.MaxChannels); err != nil {
			return next, err
		}
		next.NotificationChannels = *req.NotificationChannels
	}
	return next, nil
}

func isValidBudgetScope(s contracts.BudgetScope) bool {
	switch s.Type {
	case "TENANT", "PROVIDER", "ACCOUNT", "PROJECT", "ENVIRONMENT":
		return len(s.ScopeID) <= 128
	default:
		return false
	}
}

func validateThresholds(items []contracts.BudgetThreshold, lim BudgetRuleLimits) error {
	if len(items) < 1 || len(items) > lim.MaxThresholds {
		return sharederrors.NewValidationError(fmt.Sprintf("thresholds must contain between 1 and %d items", lim.MaxThresholds)).At("thresholds")
	}
	for _, item := range items {
		if item.Percent < lim.MinPercent || item.Percent > lim.MaxPercent {
			return sharederrors.NewValidationError(fmt.Sprintf("threshold percent must be between %d and %d", lim.MinPercent, lim.MaxPercent)).At("thresholds")
		}
		if item.Action != "NOTIFY" && item.Action != "REQUIRE_APPROVAL" && item.Action != "BLOCK_PROVISIONING" {
			return sharederrors.NewValidationError("threshold action must be NOTIFY, REQUIRE_APPROVAL, or BLOCK_PROVISIONING").At("thresholds")
		}
	}
	return nil
}

func validateChannels(items []contracts.BudgetNotificationChannel, maxItems int) error {
	if len(items) > maxItems {
		return sharederrors.NewValidationError(fmt.Sprintf("notificationChannels cannot exceed %d items", maxItems)).At("notificationChannels")
	}
	for _, ch := range items {
		if ch.Type != "EMAIL" && ch.Type != "SLACK" && ch.Type != "WEBHOOK" {
			return sharederrors.NewValidationError("notification channel type must be EMAIL, SLACK, or WEBHOOK").At("notificationChannels")
		}
		if strings.TrimSpace(ch.Target) == "" || len(ch.Target) > 256 {
			return sharederrors.NewValidationError("notification channel target must be between 1 and 256 characters").At("notificationChannels")
		}
	}
	return nil
}

func ComputeBudgetStatus(amountMinor, spendMinor int64, thresholds []contracts.BudgetThreshold) string {
	if amountMinor > 0 && spendMinor >= amountMinor {
		return contracts.BudgetStatusExceed
	}
	if amountMinor <= 0 {
		return contracts.BudgetStatusOK
	}
	pct := (spendMinor * 100) / amountMinor
	for _, th := range thresholds {
		if int(pct) >= th.Percent {
			return contracts.BudgetStatusWarning
		}
	}
	return contracts.BudgetStatusOK
}

func ValidateBudgetID(id string) bool {
	return cloudIDRe.MatchString(strings.TrimSpace(id))
}

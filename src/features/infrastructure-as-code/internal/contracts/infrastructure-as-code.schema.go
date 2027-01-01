/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INFRASTRUCTURE AS CODE ANTI-CORRUPTION SCHEMA (V.3 role 03)

1. Purpose:
   - FromAPI validators map wire DTOs to domain inputs; ToAPI mappers shape outbound views.
   - Wire DTOs deliberately carry NO tenant, requester or approver field: identity comes only from the verified principal.
2. Invariants:
   - Pure functions; unknown JSON fields are rejected by the strict decoder at ingress.
   - Zero inline comments below this header.
*/

package contracts

import (
	"encoding/json"
	"regexp"
	"strings"

	sharederrors "internal-developer-platform/src/shared/errors"
)

const (
	identifierPattern = `^[a-z0-9][a-z0-9._-]{0,127}$`
	versionPattern    = `^[0-9]+\.[0-9]+\.[0-9]+([-+][0-9A-Za-z.-]+)?$`
	maxInputKeys      = 64
)

var (
	identifierRe = regexp.MustCompile(identifierPattern)
	versionRe    = regexp.MustCompile(versionPattern)
)

type RequestBody struct {
	Cloud   string         `json:"cloud"`
	Env     string         `json:"env"`
	Module  string         `json:"module"`
	Version string         `json:"version"`
	Inputs  map[string]any `json:"inputs"`
}

type ApproveBody struct {
	PlanHash string `json:"planHash"`
}

type CancelBody struct {
	Reason string `json:"reason"`
}

type PatchResourceBody struct {
	Inputs map[string]any `json:"inputs"`
}

type DeleteResourceBody struct {
	RetentionDecision string `json:"retentionDecision"`
}

type ResolveDriftBody struct {
	Action string `json:"action"`
}

type SettingsBody struct {
	BudgetUSD       *float64 `json:"budgetUsd"`
	ChangeThreshold *float64 `json:"changeThresholdUsd"`
}

type CreateInput struct {
	Cloud   string
	Env     string
	Module  string
	Version string
	Inputs  map[string]any
	DryRun  bool
}

func fieldErr(pointer, detail string) sharederrors.ProblemFieldError {
	return sharederrors.ProblemFieldError{Pointer: pointer, Detail: detail}
}

func checkIdentifier(pointer, value string, out *[]sharederrors.ProblemFieldError) {
	if !identifierRe.MatchString(value) {
		*out = append(*out, fieldErr(pointer, "must be a lowercase identifier"))
	}
}

func FromAPIRequest(body RequestBody) (CreateInput, error) {
	in := CreateInput{
		Cloud: strings.ToLower(strings.TrimSpace(body.Cloud)), Env: strings.ToLower(strings.TrimSpace(body.Env)),
		Module: strings.ToLower(strings.TrimSpace(body.Module)), Version: strings.TrimSpace(body.Version), Inputs: body.Inputs,
	}
	var errs []sharederrors.ProblemFieldError
	checkIdentifier("/cloud", in.Cloud, &errs)
	checkIdentifier("/env", in.Env, &errs)
	checkIdentifier("/module", in.Module, &errs)
	if !versionRe.MatchString(in.Version) {
		errs = append(errs, fieldErr("/version", "must be a semantic version"))
	}
	if len(in.Inputs) > maxInputKeys {
		errs = append(errs, fieldErr("/inputs", "too many input keys"))
	}
	if len(errs) > 0 {
		return CreateInput{}, sharederrors.NewValidationError("request validation failed", errs...)
	}
	return in, nil
}

func FromAPIPatch(body PatchResourceBody) (map[string]any, error) {
	if len(body.Inputs) == 0 || len(body.Inputs) > maxInputKeys {
		return nil, sharederrors.NewValidationError("inputs required", fieldErr("/inputs", "must contain at least one and a bounded number of keys")).At("inputs")
	}
	return body.Inputs, nil
}

func FromAPIApprove(body ApproveBody) (string, error) {
	hash := strings.TrimSpace(body.PlanHash)
	if hash == "" {
		return "", sharederrors.NewValidationError("planHash required", fieldErr("/planHash", "required")).At("planHash")
	}
	return hash, nil
}

func FromAPIDelete(body DeleteResourceBody) string {
	return strings.ToLower(strings.TrimSpace(body.RetentionDecision))
}

func FromAPIResolve(body ResolveDriftBody) (string, error) {
	action := strings.ToLower(strings.TrimSpace(body.Action))
	switch action {
	case ResolveCodify, ResolveRevert, ResolveImport:
		return action, nil
	}
	return "", sharederrors.NewValidationError("invalid action", fieldErr("/action", "must be codify, revert or import")).At("action")
}

func FromAPISettings(body SettingsBody) (float64, float64, error) {
	if body.BudgetUSD == nil || body.ChangeThreshold == nil || *body.BudgetUSD < 0 || *body.ChangeThreshold < 0 {
		return 0, 0, sharederrors.NewValidationError("budgetUsd and changeThresholdUsd are required and must not be negative",
			fieldErr("/budgetUsd", "required, >= 0"), fieldErr("/changeThresholdUsd", "required, >= 0"))
	}
	return *body.BudgetUSD, *body.ChangeThreshold, nil
}

func MarshalJSONBytes(v any) []byte {
	raw, _ := json.Marshal(v)
	return raw
}

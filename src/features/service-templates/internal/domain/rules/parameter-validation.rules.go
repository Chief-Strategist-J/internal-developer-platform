/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SCAFFOLD AUTHORIZATION, PARAMETER & PATH CONTAINMENT RULES (§4.1..§4.3)

 1. Role:
    - Enforces template invocation authorization (caller in AllowedGroups AND OwnerGroup).
    - Validates DNS-label naming, reserved names, tenant uniqueness, schema-typed answers,
      strict undefined missing variables, shell-metacharacter injection (E-01), template expression
      injection (E-02), and symlink/path-traversal containment (E-03).
 2. Invariants:
    - Rejects authorization failures with DomainErrForbidden (403), uniqueness collisions with
      DomainErrDuplicate (409), and parameter/injection errors with DomainErrValidation/DomainErrRuleViolated.
    - Zero I/O, <= 30 lines and <= 5 params per function, zero comments below package.
*/
package rules

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"internal-developer-platform/src/features/service-templates/internal/contracts"
)

var (
	rxDNSLabel        = regexp.MustCompile(`^[a-z0-9]([a-z0-9\-]{0,61}[a-z0-9])?$`)
	rxShellMeta       = regexp.MustCompile(`[;|&$\x60><\n\r\\]|\$\(`)
	rxTemplateExpr    = regexp.MustCompile(`\{\{|\}\}|\{%|%\}`)
	reservedNameTable = map[string]bool{
		"kube-system": true, "kube-public": true, "kube-node-lease": true,
		"argocd": true, "istio-system": true, "gatekeeper-system": true,
		"default": true, "platform": true, "cert-manager": true,
	}
)

func AuthorizeTemplateInstantiation(tpl contracts.TemplateVersion, cmd contracts.InstantiateCommand) error {
	if tpl.Status == contracts.TemplateStatusYanked || tpl.Status == contracts.TemplateStatusDraft {
		return contracts.NewDomainError(contracts.DomainErrRuleViolated, "ST-AUTH-01", fmt.Sprintf("template version in status %s cannot be instantiated", tpl.Status))
	}
	if !hasGroupIntersection(cmd.CallerGroups, tpl.AllowedGroups) {
		return contracts.NewDomainError(contracts.DomainErrForbidden, "ST-AUTH-02", "caller group is not permitted to run this template")
	}
	if !containsString(cmd.CallerGroups, cmd.OwnerGroup) {
		return contracts.NewDomainError(contracts.DomainErrForbidden, "ST-AUTH-03", "caller must belong to the requested ownerGroup")
	}
	return nil
}

func ValidateScaffoldParameters(
	tpl contracts.TemplateVersion,
	cmd contracts.InstantiateCommand,
	cfg contracts.ServiceTemplatesPolicyConfig,
) error {
	if err := validateServiceAndNamespace(cmd, cfg); err != nil {
		return err
	}
	if containsString(cmd.ExistingServices, cmd.ServiceName) {
		return contracts.NewDomainDuplicateError("service name is already used by another workload in tenant", cmd.ServiceName)
	}
	if len(cmd.Answers) > cfg.MaxParametersCount {
		return contracts.NewDomainError(contracts.DomainErrValidation, "ST-PARAM-02", "answer count exceeds configured limit")
	}
	return validateAnswersAgainstSchema(tpl.ParameterSchema, cmd.Answers)
}

func validateServiceAndNamespace(cmd contracts.InstantiateCommand, cfg contracts.ServiceTemplatesPolicyConfig) error {
	if len(cmd.ServiceName) == 0 || len(cmd.ServiceName) > cfg.MaxServiceNameLength || !rxDNSLabel.MatchString(cmd.ServiceName) {
		return contracts.NewDomainFieldError("invalid serviceName", []contracts.DomainFieldViolation{{
			Pointer: "/serviceName", Detail: "must be RFC-1123 DNS label within configured max length", RuleID: "ST-DNS-01",
		}})
	}
	if reservedNameTable[cmd.ServiceName] || reservedNameTable[cmd.Namespace] {
		return contracts.NewDomainFieldError("reserved name is prohibited", []contracts.DomainFieldViolation{{
			Pointer: "/serviceName", Detail: "serviceName or namespace is in reserved platform name list", RuleID: "ST-DNS-02",
		}})
	}
	if !rxDNSLabel.MatchString(cmd.Namespace) {
		return contracts.NewDomainFieldError("invalid namespace", []contracts.DomainFieldViolation{{
			Pointer: "/namespace", Detail: "namespace must match RFC-1123 DNS label", RuleID: "ST-DNS-03",
		}})
	}
	return nil
}

func validateAnswersAgainstSchema(schema []contracts.ParameterSpec, answers []contracts.TemplateAnswer) error {
	answerMap := indexAnswers(answers)
	var violations []contracts.DomainFieldViolation
	for _, spec := range schema {
		val, exists := answerMap[spec.Key]
		if spec.Required && (!exists || strings.TrimSpace(val) == "") {
			violations = append(violations, contracts.DomainFieldViolation{Pointer: "/answers/" + spec.Key, Detail: "required parameter is missing (strict undefined)", RuleID: "ST-PARAM-03"})
			continue
		}
		if exists {
			violations = append(violations, validateSingleAnswer(spec, val)...)
		}
	}
	if len(violations) > 0 {
		return contracts.NewDomainFieldError("template parameter validation failed", violations)
	}
	return nil
}

func indexAnswers(answers []contracts.TemplateAnswer) map[string]string {
	out := make(map[string]string, len(answers))
	for _, a := range answers {
		out[a.Key] = a.Value
	}
	return out
}

func validateSingleAnswer(spec contracts.ParameterSpec, val string) []contracts.DomainFieldViolation {
	var out []contracts.DomainFieldViolation
	ptr := "/answers/" + spec.Key
	if rxShellMeta.MatchString(val) {
		out = append(out, contracts.DomainFieldViolation{Pointer: ptr, Detail: "shell metacharacters are forbidden", RuleID: "ST-INJ-01"})
	}
	if rxTemplateExpr.MatchString(val) {
		out = append(out, contracts.DomainFieldViolation{Pointer: ptr, Detail: "template expression delimiters are forbidden", RuleID: "ST-INJ-02"})
	}
	if spec.MaxLength > 0 && len(val) > spec.MaxLength {
		out = append(out, contracts.DomainFieldViolation{Pointer: ptr, Detail: "exceeds max length", RuleID: "ST-PARAM-04"})
	}
	return append(out, validateAnswerTypeAndRegex(spec, val, ptr)...)
}

func validateAnswerTypeAndRegex(spec contracts.ParameterSpec, val string, ptr string) []contracts.DomainFieldViolation {
	switch spec.Type {
	case contracts.ParamTypeInt:
		if _, err := strconv.Atoi(val); err != nil {
			return []contracts.DomainFieldViolation{{Pointer: ptr, Detail: "must be integer", RuleID: "ST-TYPE-01"}}
		}
	case contracts.ParamTypeBool:
		if val != "true" && val != "false" {
			return []contracts.DomainFieldViolation{{Pointer: ptr, Detail: "must be true or false", RuleID: "ST-TYPE-02"}}
		}
	case contracts.ParamTypeEnum:
		if !containsString(spec.EnumValues, val) {
			return []contracts.DomainFieldViolation{{Pointer: ptr, Detail: "must match allowed enum values", RuleID: "ST-TYPE-03"}}
		}
	case contracts.ParamTypeString:
		if err := validateStringAllowlist(spec.AllowlistRegex, val, ptr); err != nil {
			return []contracts.DomainFieldViolation{*err}
		}
	}
	return nil
}

func validateStringAllowlist(pattern string, val string, ptr string) *contracts.DomainFieldViolation {
	if pattern == "" {
		return nil
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		return &contracts.DomainFieldViolation{Pointer: ptr, Detail: "invalid parameter allowlist regex", RuleID: "ST-PARAM-05"}
	}
	if !re.MatchString(val) {
		return &contracts.DomainFieldViolation{Pointer: ptr, Detail: "value fails allowlist regex", RuleID: "ST-PARAM-06"}
	}
	return nil
}

func ValidateOutputPathContainment(files []contracts.RenderedFile, cfg contracts.ServiceTemplatesPolicyConfig) error {
	if len(files) > cfg.MaxRenderedFiles {
		return contracts.NewDomainError(contracts.DomainErrPlanLimitReached, "ST-PATH-01", "rendered file count exceeds limit")
	}
	totalBytes := 0
	for _, f := range files {
		totalBytes += len(f.Content)
		if err := validateSingleRenderedPath(f); err != nil {
			return err
		}
	}
	if totalBytes > cfg.MaxRenderedTotalBytes {
		return contracts.NewDomainError(contracts.DomainErrPlanLimitReached, "ST-PATH-02", "rendered output size exceeds limit")
	}
	return nil
}

func validateSingleRenderedPath(f contracts.RenderedFile) error {
	if f.IsSymlink || f.LinkDest != "" {
		return contracts.NewDomainError(contracts.DomainErrRuleViolated, "ST-PATH-03", fmt.Sprintf("symlinks are prohibited in template output: %s", f.Path))
	}
	cleaned := filepath.ToSlash(filepath.Clean(f.Path))
	if f.Path == "" || strings.HasPrefix(cleaned, "/") || strings.HasPrefix(f.Path, "/") || cleaned == ".." || strings.HasPrefix(cleaned, "../") || strings.Contains(cleaned, "/../") || strings.Contains(f.Path, "\\") {
		return contracts.NewDomainError(contracts.DomainErrRuleViolated, "ST-PATH-04", fmt.Sprintf("path escapes output root: %s", f.Path))
	}
	return nil
}

func hasGroupIntersection(callerGroups []string, allowedGroups []string) bool {
	for _, g := range callerGroups {
		if containsString(allowedGroups, g) {
			return true
		}
	}
	return false
}

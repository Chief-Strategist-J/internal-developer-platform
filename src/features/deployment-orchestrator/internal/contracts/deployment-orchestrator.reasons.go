/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR FAILURE REASONS CONTRACT (V.3 role 04)

 1. Role:
    - Defines the full list of reasons a stage failed (every security finding and every policy refusal, not only the first), the error that carries it from a stage to the run, and the builder that turns a gate assessment into that list.
 2. Invariants:
    - The list is sorted most severe first and bounded by MaxStageReasons; each reason says what is wrong and how to fix it.
    - User-facing text lives here so the portal never invents explanations.
    - Zero inline comments below this header.
*/
package contracts

import (
	"fmt"
	"slices"
	"strings"
)

const (
	ReasonSeverityCritical = "critical"
	ReasonSeverityHigh     = "high"
	ReasonSeverityMedium   = "medium"
	ReasonSeverityLow      = "low"
	ReasonSeverityUnknown  = "unknown"

	ReasonCodePolicy  = "IMAGE-POLICY"
	MaxStageReasons   = 500
	reasonRankUnknown = 99

	MsgReasonFindingTitle  = "%s in %s %s"
	MsgReasonFindingDetail = "The image contains %s %s, which is affected by %s."
	MsgReasonFixWithFix    = "Upgrade %s to %s or later in your Dockerfile or dependency file, then rebuild."
	MsgReasonFixNoFix      = "No fixed version is published yet. Switch to a base image without %s, remove the package, or ask a security reviewer for a time-limited waiver."
	MsgReasonPolicyDetail  = "The image security policy refused this image."
	MsgReasonPolicyFix     = "Resolve the item named above and rebuild. A security reviewer can grant a time-limited waiver if it cannot be fixed now."
)

type FailureReason struct {
	Code     string `json:"code"`
	Severity string `json:"severity"`
	Title    string `json:"title"`
	Detail   string `json:"detail,omitempty"`
	Fix      string `json:"fix,omitempty"`
}

type GateFinding struct {
	ID               string
	Package          string
	InstalledVersion string
	FixedVersion     string
	Severity         string
	HasFix           bool
}

type GateAssessment struct {
	Admitted    bool
	Status      string
	BlockReason string
	Violations  []string
	Findings    []GateFinding
}

type ReasonsError struct {
	Message string
	Reasons []FailureReason
}

func (e *ReasonsError) Error() string { return e.Message }

var reasonRank = map[string]int{
	ReasonSeverityCritical: 0, ReasonSeverityHigh: 1, ReasonSeverityMedium: 2, ReasonSeverityLow: 3, ReasonSeverityUnknown: 4,
}

func GateFailureReasons(a GateAssessment) []FailureReason {
	out := policyReasons(a)
	for _, f := range a.Findings {
		out = append(out, findingReason(f))
	}
	slices.SortStableFunc(out, func(x, y FailureReason) int {
		return reasonSeverityRank(x.Severity) - reasonSeverityRank(y.Severity)
	})
	return out[:min(len(out), MaxStageReasons)]
}

func reasonSeverityRank(severity string) int {
	if rank, ok := reasonRank[severity]; ok {
		return rank
	}
	return reasonRankUnknown
}

func policyReasons(a GateAssessment) []FailureReason {
	var out []FailureReason
	for _, text := range append([]string{a.BlockReason}, a.Violations...) {
		if text = strings.TrimSpace(text); text != "" {
			out = append(out, FailureReason{Code: ReasonCodePolicy, Severity: ReasonSeverityHigh, Title: text, Detail: MsgReasonPolicyDetail, Fix: MsgReasonPolicyFix})
		}
	}
	return out
}

func findingReason(f GateFinding) FailureReason {
	fix := fmt.Sprintf(MsgReasonFixNoFix, f.Package)
	if f.HasFix && f.FixedVersion != "" {
		fix = fmt.Sprintf(MsgReasonFixWithFix, f.Package, f.FixedVersion)
	}
	return FailureReason{
		Code: f.ID, Severity: normalizeReasonSeverity(f.Severity),
		Title:  fmt.Sprintf(MsgReasonFindingTitle, f.ID, f.Package, f.InstalledVersion),
		Detail: fmt.Sprintf(MsgReasonFindingDetail, f.Package, f.InstalledVersion, f.ID), Fix: fix,
	}
}

func normalizeReasonSeverity(severity string) string {
	level := strings.ToLower(strings.TrimSpace(severity))
	if _, ok := reasonRank[level]; ok {
		return level
	}
	return ReasonSeverityUnknown
}

package rules

import (
	"fmt"
	"strings"
	"time"

	"internal-developer-platform/src/features/image-security/internal/contracts"
)

func ClassifyVulnerabilityPriority(v contracts.VulnerabilityItem, exposure contracts.WorkloadExposure) contracts.PriorityClass {
	if v.IsBackdoor || strings.Contains(strings.ToUpper(v.CVEID), "BACKDOOR") || strings.Contains(strings.ToUpper(v.CVEID), "MALICIOUS") {
		return contracts.PriorityPrio0
	}
	if v.Exploitation == contracts.ExploitActiveInTheWild {
		return contracts.PriorityPrio0
	}
	if v.Exploitation == contracts.ExploitPublicPOC && (v.HasFix || strings.TrimSpace(v.FixedVersion) != "") {
		return contracts.PriorityPrio1
	}
	if v.Exploitation == contracts.ExploitPublicPOC && exposure == contracts.ExposureInternetFacing {
		return contracts.PriorityPrio1
	}
	if (v.Severity == contracts.SeverityCritical || v.Severity == contracts.SeverityHigh) && (v.HasFix || strings.TrimSpace(v.FixedVersion) != "") {
		return contracts.PriorityPrio2
	}
	if v.Severity == contracts.SeverityMedium || v.Severity == contracts.SeverityLow {
		return contracts.PriorityPrio3
	}
	if v.Severity == "" {
		return contracts.PriorityPrioU
	}
	return contracts.PriorityPrio3
}

func ValidatePodSlotsAdmission(slots []contracts.PodSlotImageRef, isProd bool) (bool, []string) {
	if len(slots) == 0 {
		return true, nil
	}
	violations := make([]string, 0)
	for _, slot := range slots {
		if !strings.Contains(slot.ImageDigest, "sha256:") {
			violations = append(violations, fmt.Sprintf("IMG-02 violation: slot %s (%s) must reference immutable @sha256: digest", slot.Slot, slot.ImageName))
		}
		if isProd && !slot.Attested {
			violations = append(violations, fmt.Sprintf("A01 violation: slot %s (%s) missing verifier attestation", slot.Slot, slot.ImageName))
		}
	}
	if len(violations) > 0 {
		return false, violations
	}
	return true, nil
}

func ValidateImageProvenance(prov *contracts.ProvenanceAttestation, trustedBuilders, repoAllowlist []string) (bool, string) {
	if prov == nil {
		return false, "B01 violation: provenance attestation required"
	}
	if !prov.IsTriggerBuild {
		return false, "B01 violation: manual builds prohibited; trigger-invoked provenance required"
	}
	if len(trustedBuilders) > 0 && !isItemInList(prov.BuilderID, trustedBuilders) {
		return false, fmt.Sprintf("B01 violation: untrusted builder %s", prov.BuilderID)
	}
	if len(repoAllowlist) > 0 && !isItemInList(prov.SourceRepo, repoAllowlist) {
		return false, fmt.Sprintf("B02 violation: source repo %s not in allowlist", prov.SourceRepo)
	}
	if !prov.IsBranchProtected || !prov.IsSignedCommit {
		return false, "B02 violation: commit must be signed and on a protected branch"
	}
	return true, ""
}

func ValidateDigestVEX(vex []contracts.VEXStatement, targetDigest, cveID string, now time.Time) (bool, string) {
	for _, st := range vex {
		if strings.TrimSpace(st.TargetDigest) == "" {
			return false, "D05 violation: image-level VEX prohibited; VEX must be bound to specific digest"
		}
		if st.TargetDigest == targetDigest && st.CVEID == cveID && st.Status == "not_affected" && st.ExpiresAt.After(now) {
			return true, ""
		}
	}
	return false, "no valid active digest-level VEX statement"
}

func isItemInList(item string, list []string) bool {
	for _, candidate := range list {
		if candidate == item {
			return true
		}
	}
	return false
}

func evaluateSlotAndProvenanceGuards(cmd contracts.ImageScanCommand, isProd bool) (bool, string, []string) {
	if len(cmd.PodSlots) > 0 {
		slotOk, slotViolations := ValidatePodSlotsAdmission(cmd.PodSlots, isProd)
		if !slotOk {
			return false, strings.Join(slotViolations, "; "), slotViolations
		}
	}
	if isProd && cmd.Provenance != nil {
		trusted := []string{"cloud-build", "github-actions-idp"}
		allowedRepos := []string{cmd.ImageRepository}
		if provOk, provErr := ValidateImageProvenance(cmd.Provenance, trusted, allowedRepos); !provOk {
			return false, provErr, nil
		}
	}
	return true, "", nil
}

func resolveHighestPriority(p0, p1, p2, pU int) contracts.PriorityClass {
	if p0 > 0 {
		return contracts.PriorityPrio0
	}
	if p1 > 0 {
		return contracts.PriorityPrio1
	}
	if p2 > 0 {
		return contracts.PriorityPrio2
	}
	if pU > 0 {
		return contracts.PriorityPrioU
	}
	return contracts.PriorityPrio3
}

type imageVulnSummary struct {
	criticalWithFix int
	criticalZeroDay int
	highOldFix      int
	highCount       int
	p0Count         int
	p1Count         int
	p2Count         int
	pUCount         int
	pUBreached      int
	vexBlockReason  string
}

func EvaluateImageSecurityPolicy(cmd contracts.ImageScanCommand, now time.Time) contracts.ImageAdmissionVerdict {
	if verdict, blocked := checkPreScanPolicyBlocks(cmd); blocked {
		return verdict
	}
	summary := summarizeCommandVulnerabilities(cmd, now)
	if summary.vexBlockReason != "" {
		return contracts.ImageAdmissionVerdict{Admitted: false, ScanStatus: contracts.ScanStatusBlocked, BlockReason: summary.vexBlockReason, HasValidSBOM: cmd.SBOM != nil, HighestPriority: contracts.PriorityPrio0}
	}
	return verdictFromVulnSummary(cmd, summary, now)
}

func checkPreScanPolicyBlocks(cmd contracts.ImageScanCommand) (contracts.ImageAdmissionVerdict, bool) {
	if len(cmd.SecretsFound) > 0 {
		return contracts.ImageAdmissionVerdict{
			ScanStatus: contracts.ScanStatusBlocked, BlockReason: fmt.Sprintf("CRITICAL security violation: %d embedded secrets or private keys detected in image", len(cmd.SecretsFound)),
			SecretsCount: len(cmd.SecretsFound), HasValidSBOM: cmd.SBOM != nil, HighestPriority: contracts.PriorityPrio0, Prio0Count: len(cmd.SecretsFound),
		}, true
	}
	isProd := strings.Contains(strings.ToLower(cmd.Namespace), "prod")
	if isProd && (cmd.SBOM == nil || strings.TrimSpace(cmd.SBOM.Signature) == "") {
		return contracts.ImageAdmissionVerdict{ScanStatus: contracts.ScanStatusBlocked, BlockReason: "P0-02 violation: production workloads require cryptographically signed SBOM attestation", HighestPriority: contracts.PriorityPrio0}, true
	}
	if guardOk, guardMsg, slotViolations := evaluateSlotAndProvenanceGuards(cmd, isProd); !guardOk {
		return contracts.ImageAdmissionVerdict{ScanStatus: contracts.ScanStatusBlocked, BlockReason: guardMsg, SlotViolations: slotViolations, HasValidSBOM: cmd.SBOM != nil, HighestPriority: contracts.PriorityPrio0}, true
	}
	return contracts.ImageAdmissionVerdict{}, false
}

type vulnEvalClock struct {
	exposure   contracts.WorkloadExposure
	unknownSLA time.Duration
	highSLA    time.Duration
	now        time.Time
}

func summarizeCommandVulnerabilities(cmd contracts.ImageScanCommand, now time.Time) imageVulnSummary {
	var s imageVulnSummary
	clock := vulnEvalClock{exposure: cmd.Exposure, unknownSLA: 48 * time.Hour, highSLA: 30 * 24 * time.Hour, now: now}
	if cmd.UnknownTriageSLAHours > 0 {
		clock.unknownSLA = time.Duration(cmd.UnknownTriageSLAHours) * time.Hour
	}
	if cmd.HighFixSLADays > 0 {
		clock.highSLA = time.Duration(cmd.HighFixSLADays) * 24 * time.Hour
	}
	for _, v := range cmd.Vulnerabilities {
		if vexOk, vexMsg := checkVulnVEX(cmd, v, now); vexMsg != "" {
			s.vexBlockReason = vexMsg
			return s
		} else if vexOk {
			continue
		}
		recordVulnMetrics(&s, v, clock)
	}
	return s
}

func checkVulnVEX(cmd contracts.ImageScanCommand, v contracts.VulnerabilityItem, now time.Time) (bool, string) {
	if len(cmd.VEXStatements) == 0 {
		return false, ""
	}
	vexOk, vexMsg := ValidateDigestVEX(cmd.VEXStatements, cmd.ImageDigest, v.CVEID, now)
	if strings.Contains(vexMsg, "D05 violation") {
		return false, vexMsg
	}
	return vexOk, ""
}

func recordVulnMetrics(s *imageVulnSummary, v contracts.VulnerabilityItem, cfg vulnEvalClock) {
	switch ClassifyVulnerabilityPriority(v, cfg.exposure) {
	case contracts.PriorityPrio0:
		s.p0Count++
	case contracts.PriorityPrio1:
		s.p1Count++
	case contracts.PriorityPrio2:
		s.p2Count++
	case contracts.PriorityPrioU:
		s.pUCount++
		if !v.DetectedAt.IsZero() && cfg.now.Sub(v.DetectedAt) > cfg.unknownSLA {
			s.pUBreached++
		}
	}
	if v.Severity == contracts.SeverityCritical {
		if v.HasFix || strings.TrimSpace(v.FixedVersion) != "" {
			s.criticalWithFix++
		} else {
			s.criticalZeroDay++
		}
	} else if v.Severity == contracts.SeverityHigh {
		s.highCount++
		if v.HasFix && cfg.now.Sub(v.PublishedDate) > cfg.highSLA {
			s.highOldFix++
		}
	}
}

func verdictFromVulnSummary(cmd contracts.ImageScanCommand, s imageVulnSummary, now time.Time) contracts.ImageAdmissionVerdict {
	highestPrio := resolveHighestPriority(s.p0Count, s.p1Count, s.p2Count, s.pUCount)
	base := contracts.ImageAdmissionVerdict{
		ScanStatus: contracts.ScanStatusBlocked, HighCVECount: s.highCount, HasValidSBOM: cmd.SBOM != nil,
		HighestPriority: highestPrio, Prio0Count: s.p0Count, Prio1Count: s.p1Count, Prio2Count: s.p2Count, PrioUCount: s.pUCount,
	}
	switch {
	case s.p0Count > 0:
		base.CriticalCVECount, base.BlockReason = s.criticalWithFix+s.criticalZeroDay, fmt.Sprintf("PRIO-0 breach: %d critical active exploit or malicious package detected; waivers strictly forbidden", s.p0Count)
		return base
	case s.criticalWithFix > 0:
		base.CriticalCVECount, base.BlockReason = s.criticalWithFix+s.criticalZeroDay, fmt.Sprintf("P0-01 violation: %d CRITICAL CVE(s) with available fixes detected in image", s.criticalWithFix)
		return base
	case s.highOldFix > 0:
		base.CriticalCVECount, base.BlockReason = s.criticalZeroDay, fmt.Sprintf("Rule 2 violation: %d HIGH CVE(s) with available fixes exceeded remediation SLA", s.highOldFix)
		return base
	case s.pUBreached > 0:
		base.BlockReason = fmt.Sprintf("D04 violation: %d PRIO-U vulnerability exceeded triage SLA", s.pUBreached)
		return base
	case s.criticalZeroDay > 0:
		return evaluateZeroDayWaiver(cmd, s, base, now)
	}
	base.Admitted, base.ScanStatus = true, contracts.ScanStatusPassed
	return base
}

func evaluateZeroDayWaiver(cmd contracts.ImageScanCommand, s imageVulnSummary, base contracts.ImageAdmissionVerdict, now time.Time) contracts.ImageAdmissionVerdict {
	base.CriticalCVECount = s.criticalZeroDay
	if cmd.ActiveWaiver != nil && cmd.ActiveWaiver.ExpiresAt.After(now) && strings.TrimSpace(cmd.ActiveWaiver.ApprovedBy) != "" {
		base.Admitted, base.ScanStatus, base.WaiverApplied = true, contracts.ScanStatusException, true
		return base
	}
	base.BlockReason = fmt.Sprintf("Tier 3 violation: %d unpatched zero-day CRITICAL CVE(s) without valid active SecOps waiver", s.criticalZeroDay)
	return base
}

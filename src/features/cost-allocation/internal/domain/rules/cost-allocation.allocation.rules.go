/*
ALGORITHM & ARCHITECTURE BLUEPRINT: COST ALLOCATION ALLOCATION RULES (V.3 role 07, Invariant B, CA-01, CA-02, CA-03, CA-08)

1. Purpose:
   - Pure, deterministic allocation of billing lines into statement lines:
       system overhead            -> PLATFORM line
       idle node capacity         -> IDLE lines spread by request share, or one platform IDLE line
       owned costs                -> TENANT line (by namespace, then project, then validated labels)
       unowned or unvalidated     -> UNLABELLED line held in the platform cost center
   - Amounts are integer minor units. Splits use the largest-remainder method so shares always sum exactly,
     which is what lets the allocated total reconcile to the invoice with zero difference (CA-01).
   - The run is reproducible: the same input and rule version always produce the same lines and hash (CA-02).
   - Rule versions apply by invoice month, never retroactively (CA-03).
2. Invariants:
   - Zero IO, clocks, randomness, floats or shared state; PLATFORM and IDLE rows are always emitted (CA-08).
   - Zero inline comments below this header.
*/

package rules

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"hash"
	"math/big"
	"sort"
	"strings"

	"internal-developer-platform/src/features/cost-allocation/internal/contracts"
	"internal-developer-platform/src/shared/constants"
)

func evaluateNetMinor(line contracts.BillingLine) int64 {
	return line.CostMinor + line.CreditsMinor
}

func EvaluateSplitShares(total int64, weights []int64) ([]int64, bool) {
	sum := int64(0)
	for _, weight := range weights {
		sum += weight
	}
	if sum <= 0 {
		return nil, false
	}
	magnitude := new(big.Int).Abs(big.NewInt(total))
	shares, remainders := make([]int64, len(weights)), make([]int64, len(weights))
	allocated := int64(0)
	for index, weight := range weights {
		product := new(big.Int).Mul(magnitude, big.NewInt(weight))
		quotient, remainder := new(big.Int).QuoRem(product, big.NewInt(sum), new(big.Int))
		shares[index], remainders[index] = quotient.Int64(), remainder.Int64()
		allocated += shares[index]
	}
	distributeLeftover(shares, remainders, magnitude.Int64()-allocated)
	if total < 0 {
		for index := range shares {
			shares[index] = -shares[index]
		}
	}
	return shares, true
}

func distributeLeftover(shares, remainders []int64, leftover int64) {
	order := make([]int, len(shares))
	for index := range order {
		order[index] = index
	}
	sort.SliceStable(order, func(a, b int) bool { return remainders[order[a]] > remainders[order[b]] })
	for position := int64(0); position < leftover; position++ {
		shares[order[position]]++
	}
}

func SelectRuleSet(ruleSets []contracts.RuleSet, invoiceMonth string) (contracts.RuleSet, bool) {
	var selected contracts.RuleSet
	found := false
	for _, candidate := range ruleSets {
		if candidate.EffectiveFrom > invoiceMonth {
			continue
		}
		if !found || candidate.EffectiveFrom > selected.EffectiveFrom ||
			(candidate.EffectiveFrom == selected.EffectiveFrom && candidate.Version > selected.Version) {
			selected, found = candidate, true
		}
	}
	return selected, found
}

type allocationContext struct {
	requests map[string]contracts.NamespaceRequests
	projects map[string]contracts.ProjectOwner
	catalog  contracts.CatalogValues
	rule     contracts.RuleSet
	platform string
	currency string
}

func mapInputToContext(input contracts.AllocationInput, rule contracts.RuleSet) allocationContext {
	context := allocationContext{
		requests: make(map[string]contracts.NamespaceRequests, len(input.Requests)),
		projects: make(map[string]contracts.ProjectOwner, len(input.Projects)),
		catalog:  input.Catalog, rule: rule, platform: input.PlatformCostCenter, currency: input.Invoice.Currency,
	}
	for _, request := range input.Requests {
		context.requests[request.Namespace] = request
	}
	for _, project := range input.Projects {
		context.projects[project.ProjectID] = project
	}
	return context
}

func containsValue(values []string, wanted string) bool {
	for _, value := range values {
		if value == wanted {
			return true
		}
	}
	return false
}

func mapLineToOwner(context allocationContext, line contracts.BillingLine) (contracts.StatementLine, bool) {
	base := contracts.StatementLine{Kind: contracts.LineKindTenant, InvoiceMonth: line.InvoiceMonth,
		UsageMonth: line.UsageMonth, CostType: line.CostType, Currency: context.currency, SourceLineIDs: []string{line.ID}}
	if request, ok := context.requests[line.Namespace]; ok && line.Namespace != "" {
		base.TenantID, base.ServiceID, base.CostCenter = request.TenantID, request.ServiceID, request.CostCenter
		return base, true
	}
	if project, ok := context.projects[line.ProjectID]; ok {
		base.TenantID, base.CostCenter = project.TenantID, project.CostCenter
		return base, true
	}
	owner, center := line.Labels[constants.LabelCostOwner], line.Labels[constants.LabelCostCenter]
	if containsValue(context.catalog.Owners, owner) && containsValue(context.catalog.CostCenters, center) {
		base.TenantID, base.CostCenter = owner, center
		return base, true
	}
	return base, false
}

func mapToPlatformLine(context allocationContext, line contracts.BillingLine, kind contracts.LineKind, net int64) contracts.StatementLine {
	return contracts.StatementLine{Kind: kind, CostCenter: context.platform, InvoiceMonth: line.InvoiceMonth,
		UsageMonth: line.UsageMonth, CostType: line.CostType, NetMinor: net, Currency: context.currency,
		SourceLineIDs: []string{line.ID}}
}

func mapToIdleLines(context allocationContext, line contracts.BillingLine, net int64) []contracts.StatementLine {
	names := make([]string, 0, len(context.requests))
	for name, request := range context.requests {
		if request.Weight > 0 {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	weights := make([]int64, len(names))
	for index, name := range names {
		weights[index] = context.requests[name].Weight
	}
	shares, ok := EvaluateSplitShares(net, weights)
	if context.rule.IdleSpread == contracts.IdleSpreadPlatform || !ok {
		return []contracts.StatementLine{mapToPlatformLine(context, line, contracts.LineKindIdle, net)}
	}
	lines := make([]contracts.StatementLine, 0, len(names))
	for index, name := range names {
		request := context.requests[name]
		shared := mapToPlatformLine(context, line, contracts.LineKindIdle, shares[index])
		shared.TenantID, shared.ServiceID, shared.CostCenter = request.TenantID, request.ServiceID, request.CostCenter
		lines = append(lines, shared)
	}
	return lines
}

func mapLineToStatementLines(context allocationContext, line contracts.BillingLine) []contracts.StatementLine {
	net := evaluateNetMinor(line)
	switch line.CostType {
	case contracts.CostTypeSystemOverhead:
		return []contracts.StatementLine{mapToPlatformLine(context, line, contracts.LineKindPlatform, net)}
	case contracts.CostTypeIdle:
		return mapToIdleLines(context, line, net)
	}
	owned, ok := mapLineToOwner(context, line)
	if ok {
		owned.NetMinor = net
		return []contracts.StatementLine{owned}
	}
	return []contracts.StatementLine{mapToPlatformLine(context, line, contracts.LineKindUnlabelled, net)}
}

func mapToLineKey(line contracts.StatementLine) string {
	return strings.Join([]string{string(line.Kind), line.TenantID, line.ServiceID, line.CostCenter,
		line.UsageMonth, string(line.CostType)}, "|")
}

func mergeStatementLines(lines []contracts.StatementLine) []contracts.StatementLine {
	merged := map[string]*contracts.StatementLine{}
	for _, line := range lines {
		key := mapToLineKey(line)
		if existing, ok := merged[key]; ok {
			existing.NetMinor += line.NetMinor
			existing.SourceLineIDs = append(existing.SourceLineIDs, line.SourceLineIDs...)
			continue
		}
		copied := line
		merged[key] = &copied
	}
	out := make([]contracts.StatementLine, 0, len(merged))
	for _, line := range merged {
		sort.Strings(line.SourceLineIDs)
		out = append(out, *line)
	}
	sort.Slice(out, func(a, b int) bool { return mapToLineKey(out[a]) < mapToLineKey(out[b]) })
	return out
}

func ensureSharedRows(context allocationContext, month string, lines []contracts.StatementLine) []contracts.StatementLine {
	hasKind := map[contracts.LineKind]bool{}
	for _, line := range lines {
		hasKind[line.Kind] = true
	}
	for _, kind := range []contracts.LineKind{contracts.LineKindPlatform, contracts.LineKindIdle} {
		if !hasKind[kind] {
			lines = append(lines, contracts.StatementLine{Kind: kind, CostCenter: context.platform, InvoiceMonth: month,
				UsageMonth: month, CostType: contracts.CostTypeOther, Currency: context.currency, SourceLineIDs: []string{}})
		}
	}
	return lines
}

func AllocateLines(input contracts.AllocationInput, rule contracts.RuleSet) []contracts.StatementLine {
	context := mapInputToContext(input, rule)
	var lines []contracts.StatementLine
	for _, line := range input.Lines {
		lines = append(lines, mapLineToStatementLines(context, line)...)
	}
	return mergeStatementLines(ensureSharedRows(context, input.InvoiceMonth, lines))
}

func EvaluateAllocatedTotal(lines []contracts.StatementLine) int64 {
	total := int64(0)
	for _, line := range lines {
		total += line.NetMinor
	}
	return total
}

func writeHashString(h hash.Hash, v string) {
	var lenBuf [4]byte
	binary.BigEndian.PutUint32(lenBuf[:], uint32(len(v)))
	_, _ = h.Write(lenBuf[:])
	_, _ = h.Write([]byte(v))
}

func writeHashInt64(h hash.Hash, v int64) {
	var buf [8]byte
	binary.BigEndian.PutUint64(buf[:], uint64(v))
	_, _ = h.Write(buf[:])
}

func writeHashStringSlice(h hash.Hash, vals []string) {
	writeHashInt64(h, int64(len(vals)))
	for _, s := range vals {
		writeHashString(h, s)
	}
}

func writeHashLabels(h hash.Hash, labels map[string]string) {
	keys := make([]string, 0, len(labels))
	for k := range labels {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	writeHashInt64(h, int64(len(keys)))
	for _, k := range keys {
		writeHashString(h, k)
		writeHashString(h, labels[k])
	}
}

func writeHashBillingLine(h hash.Hash, l contracts.BillingLine) {
	writeHashString(h, l.ID)
	writeHashString(h, l.UsageMonth)
	writeHashString(h, l.InvoiceMonth)
	writeHashString(h, l.ProjectID)
	writeHashString(h, string(l.CostType))
	writeHashString(h, l.Namespace)
	writeHashLabels(h, l.Labels)
	writeHashInt64(h, l.CostMinor)
	writeHashInt64(h, l.CreditsMinor)
	writeHashString(h, l.Currency)
}

func writeHashInputMeta(h hash.Hash, input contracts.AllocationInput) {
	writeHashString(h, input.RunID)
	writeHashString(h, input.InvoiceMonth)
	writeHashString(h, string(input.Source))
	writeHashString(h, input.Invoice.InvoiceMonth)
	writeHashInt64(h, input.Invoice.NetMinor)
	writeHashString(h, input.Invoice.Currency)
	writeHashStringSlice(h, input.Catalog.Owners)
	writeHashStringSlice(h, input.Catalog.CostCenters)
	writeHashString(h, input.PlatformCostCenter)
	writeHashStringSlice(h, input.ExportGapDays)
}

func writeHashInputSlices(h hash.Hash, input contracts.AllocationInput) {
	writeHashInt64(h, int64(len(input.Lines)))
	for _, l := range input.Lines {
		writeHashBillingLine(h, l)
	}
	writeHashInt64(h, int64(len(input.Requests)))
	for _, r := range input.Requests {
		writeHashString(h, r.Namespace)
		writeHashString(h, r.TenantID)
		writeHashString(h, r.ServiceID)
		writeHashString(h, r.CostCenter)
		writeHashInt64(h, r.Weight)
	}
	writeHashInt64(h, int64(len(input.Projects)))
	for _, p := range input.Projects {
		writeHashString(h, p.ProjectID)
		writeHashString(h, p.TenantID)
		writeHashString(h, p.CostCenter)
	}
	writeHashInt64(h, int64(len(input.RuleSets)))
	for _, rs := range input.RuleSets {
		writeHashString(h, rs.Version)
		writeHashString(h, rs.EffectiveFrom)
		writeHashString(h, string(rs.Basis))
		writeHashString(h, string(rs.IdleSpread))
	}
}

func EvaluateInputsHash(input contracts.AllocationInput) string {
	h := sha256.New()
	writeHashInputMeta(h, input)
	writeHashInputSlices(h, input)
	return hex.EncodeToString(h.Sum(nil))
}

func writeHashStatementLine(h hash.Hash, line contracts.StatementLine) {
	writeHashString(h, string(line.Kind))
	writeHashString(h, line.TenantID)
	writeHashString(h, line.ServiceID)
	writeHashString(h, line.CostCenter)
	writeHashString(h, line.InvoiceMonth)
	writeHashString(h, line.UsageMonth)
	writeHashString(h, string(line.CostType))
	writeHashInt64(h, line.NetMinor)
	writeHashString(h, line.Currency)
	writeHashStringSlice(h, line.SourceLineIDs)
}

func EvaluateResultHash(allocation contracts.Allocation) string {
	h := sha256.New()
	writeHashString(h, allocation.RunID)
	writeHashString(h, allocation.InvoiceMonth)
	writeHashString(h, allocation.RuleVersion)
	writeHashInt64(h, allocation.AllocatedMinor)
	writeHashInt64(h, allocation.InvoiceMinor)
	writeHashInt64(h, allocation.DifferenceMinor)
	writeHashString(h, allocation.Currency)
	writeHashString(h, allocation.InputsHash)
	writeHashInt64(h, int64(len(allocation.Lines)))
	for _, line := range allocation.Lines {
		writeHashStatementLine(h, line)
	}
	writeHashInt64(h, int64(len(allocation.Violations)))
	for _, v := range allocation.Violations {
		writeHashString(h, v.Invariant)
		writeHashString(h, v.Code)
		writeHashString(h, string(v.Severity))
		writeHashString(h, v.Message)
	}
	return hex.EncodeToString(h.Sum(nil))
}

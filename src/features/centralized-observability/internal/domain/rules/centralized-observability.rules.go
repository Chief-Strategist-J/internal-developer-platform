/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY RULES (V.3 role 07)

 1. Role:
    - OwnSpans applies tenant visibility to a trace.
    - Bottlenecks walks the critical path: from the end of a span backwards, the child that finishes last is critical;
    time not covered by a critical child is the span's self time.
    - AlertStable is the alert stabilization rule (metrics P0-02).
 2. Invariants:
    - A span without the caller's tenant is never visible.
    - Children are clamped into their parent's bounds, so clock drift cannot produce negative time (display only).
    - Each span is visited once, so a parent cycle cannot recurse forever.
    - Pure functions; zero inline comments below this header.
*/
package rules

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
)

const (
	MinAlertWindow = 2 * time.Minute

	CategoryDatabase = "database"
	CategoryLock     = "lock"
	CategoryService  = "service"

	attrDatabaseSystem = "db.system"
)

func AlertStable(window time.Duration) bool { return window >= MinAlertWindow }

func OwnSpans(spans []contracts.Span, tenantID string) []contracts.Span {
	own := make([]contracts.Span, 0, len(spans))
	for _, s := range spans {
		if tenantID != "" && s.TenantID == tenantID {
			own = append(own, s)
		}
	}
	return own
}

func category(s contracts.Span) string {
	if strings.Contains(strings.ToLower(s.Name), "lock") {
		return CategoryLock
	}
	if s.Attributes[attrDatabaseSystem] != "" {
		return CategoryDatabase
	}
	return CategoryService
}

type walker struct {
	children map[string][]contracts.Span
	seen     map[string]bool
	path     []contracts.Bottleneck
}

func (w *walker) visit(s contracts.Span, start, end int64) {
	if w.seen[s.SpanID] {
		return
	}
	w.seen[s.SpanID] = true
	kids := slices.Clone(w.children[s.SpanID])
	slices.SortFunc(kids, func(a, b contracts.Span) int { return cmp.Compare(b.EndNanos, a.EndNanos) })
	cursor, self := end, int64(0)
	for _, kid := range kids {
		kidStart, kidEnd := max(kid.StartNanos, start), min(kid.EndNanos, cursor)
		if kidEnd <= kidStart {
			continue
		}
		self += cursor - kidEnd
		w.visit(kid, kidStart, kidEnd)
		cursor = kidStart
	}
	self += cursor - start
	w.path = append(w.path, contracts.Bottleneck{SpanID: s.SpanID, Service: s.Service, Name: s.Name, Category: category(s), SelfNanos: self})
}

func roots(spans []contracts.Span) ([]contracts.Span, map[string][]contracts.Span) {
	known := make(map[string]bool, len(spans))
	for _, s := range spans {
		known[s.SpanID] = true
	}
	children := make(map[string][]contracts.Span, len(spans))
	var top []contracts.Span
	for _, s := range spans {
		if known[s.ParentID] {
			children[s.ParentID] = append(children[s.ParentID], s)
			continue
		}
		top = append(top, s)
	}
	return top, children
}

func Bottlenecks(spans []contracts.Span, limit int) []contracts.Bottleneck {
	top, children := roots(spans)
	if len(top) == 0 {
		return nil
	}
	root := slices.MaxFunc(top, func(a, b contracts.Span) int { return cmp.Compare(a.EndNanos-a.StartNanos, b.EndNanos-b.StartNanos) })
	w := &walker{children: children, seen: make(map[string]bool, len(spans))}
	w.visit(root, root.StartNanos, root.EndNanos)
	slices.SortStableFunc(w.path, func(a, b contracts.Bottleneck) int { return cmp.Compare(b.SelfNanos, a.SelfNanos) })
	return w.path[:min(limit, len(w.path))]
}

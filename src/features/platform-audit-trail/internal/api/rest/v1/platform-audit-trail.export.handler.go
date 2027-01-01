/*
ALGORITHM & ARCHITECTURE BLUEPRINT: PLATFORM AUDIT TRAIL EXPORT HANDLER (V.3 role 02, BR-AUD-07)

 1. Role:
    - Downloads the caller's filtered events as CSV or JSON, newest first.
 2. Invariants:
    - One request holds at most api.page.max_limit events; X-Next-Cursor carries the rest.
    - Sensitive events are included only for a caller with the read-sensitive permission.
    - CSV cells that a spreadsheet would run as a formula are prefixed with a quote.
    - Zero inline comments below this header.
*/
package restv1

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"internal-developer-platform/src/features/platform-audit-trail/internal/contracts"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability/instrument"
)

var csvHeader = []string{"id", "time", "type", "source", "actor", "verb", "targetType", "targetId", "outcome", "category", "sensitive", "before", "after"}

func (h *AuditHandler) HandleExport(w http.ResponseWriter, r *http.Request) {
	_ = instrument.Span(r.Context(), contracts.SpanAPIExport, func(ctx context.Context) error {
		return h.export(w, r.WithContext(ctx))
	})
}

func exportRequest(r *http.Request) (middleware.PageRequest, string, error) {
	values := r.URL.Query()
	if err := closedQuery(values, contracts.ExportQueryParams); err != nil {
		return middleware.PageRequest{}, "", err
	}
	if err := validFilters(values); err != nil {
		return middleware.PageRequest{}, "", err
	}
	format := values.Get(contracts.QueryParamFormat)
	if format != contracts.FormatCSV && format != contracts.FormatJSON {
		return middleware.PageRequest{}, "", queryError(contracts.QueryParamFormat, contracts.MsgInvalidFormat)
	}
	req, err := middleware.ParsePageRequest(r, filterHash(values))
	req.Limit = middleware.CurrentAPIConfig().Page.MaxLimit
	return req, format, err
}

func (h *AuditHandler) export(w http.ResponseWriter, r *http.Request) error {
	subject, err := caller(r)
	if err != nil {
		return fail(w, r, err)
	}
	req, format, err := exportRequest(r)
	if err != nil {
		return fail(w, r, instrument.Originate("validation", err))
	}
	query := h.listQuery(r, subject, req)
	query.Descending = true
	found, err := h.svc.Export(r.Context(), subject.ID, query, format)
	if err != nil {
		return fail(w, r, err)
	}
	if len(found) > req.Limit {
		found = found[:req.Limit]
		w.Header().Set(contracts.HeaderNextCursor, middleware.EncodeCursor(req.Tenant, req.FilterHash, contracts.ListSortKeyDesc, found[len(found)-1].ID))
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Disposition", `attachment; filename="audit-events.`+format+`"`)
	if err := writeExport(w, format, found); err != nil {
		return instrument.FromExternal(err)
	}
	return nil
}

func writeExport(w http.ResponseWriter, format string, events []contracts.AuditEvent) error {
	if format == contracts.FormatJSON {
		w.Header().Set("Content-Type", contracts.DataContentType)
		return json.NewEncoder(w).Encode(exportViews(events))
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	out := csv.NewWriter(w)
	rows := [][]string{csvHeader}
	for _, ev := range events {
		row, err := csvRow(ev)
		if err != nil {
			return err
		}
		rows = append(rows, row)
	}
	return out.WriteAll(rows)
}

func exportViews(events []contracts.AuditEvent) []eventView {
	views := make([]eventView, 0, len(events))
	for _, ev := range events {
		views = append(views, viewEvent(ev))
	}
	return views
}

func csvRow(ev contracts.AuditEvent) ([]string, error) {
	before, err := json.Marshal(ev.Data.Before)
	if err != nil {
		return nil, err
	}
	after, err := json.Marshal(ev.Data.After)
	if err != nil {
		return nil, err
	}
	sensitive := ""
	if ev.Data.Sensitive {
		sensitive = contracts.QueryValueTrue
	}
	row := []string{ev.ID, ev.Time.UTC().Format(time.RFC3339Nano), ev.Type, ev.Source, ev.Data.Actor.SubjectID, ev.Data.Action.Verb,
		ev.Data.Target.Type, ev.Data.Target.ResourceID, ev.Data.Outcome.Status, ev.Data.Category, sensitive, string(before), string(after)}
	for i, cell := range row {
		if cell != "" && strings.ContainsRune("=+-@\t\r", rune(cell[0])) {
			row[i] = "'" + cell
		}
	}
	return row, nil
}

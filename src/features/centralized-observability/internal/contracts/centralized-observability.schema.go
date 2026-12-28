/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY SCHEMA (V.3 role 03)

 1. Role:
    - FromQuery validates the closed set of search parameters and maps them in; ToLogViews and ToTraceView map out.
 2. Invariants:
    - Unknown or repeated parameters are rejected with one pointer each (AP-06); tenant is never read from the request.
    - Times are RFC 3339; nanosecond durations leave as strings (AP-05).
    - With a cursor the window is the one fixed when paging began; from and to may not be sent again.
    - Zero inline comments below this header.
*/
package contracts

import (
	"encoding/hex"
	"maps"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

var logParams = []string{"service", "level", "traceId", "q", "from", "to", QueryParamLimit, QueryParamCursor}

var logLevels = []string{"", "DEBUG", "INFO", "WARN", "ERROR", "FATAL", "UNKNOWN"}

type LogView struct {
	Timestamp time.Time `json:"timestamp"`
	Service   string    `json:"service"`
	Level     string    `json:"level"`
	TraceID   string    `json:"traceId,omitempty"`
	SpanID    string    `json:"spanId,omitempty"`
	Line      string    `json:"line"`
}

type SpanView struct {
	SpanID        string            `json:"spanId"`
	ParentSpanID  string            `json:"parentSpanId,omitempty"`
	Service       string            `json:"service"`
	Name          string            `json:"name"`
	StartTime     time.Time         `json:"startTime"`
	DurationNanos string            `json:"durationNanos"`
	Failed        bool              `json:"failed"`
	Attributes    map[string]string `json:"attributes,omitempty"`
}

type BottleneckView struct {
	SpanID        string `json:"spanId"`
	Service       string `json:"service"`
	Name          string `json:"name"`
	Category      string `json:"category"`
	SelfTimeNanos string `json:"selfTimeNanos"`
}

type TraceView struct {
	TraceID     string           `json:"traceId"`
	Truncated   bool             `json:"truncated"`
	Spans       []SpanView       `json:"spans"`
	Bottlenecks []BottleneckView `json:"bottlenecks"`
}

func isLowerHex(id string, length int) bool {
	_, err := hex.DecodeString(id)
	return err == nil && len(id) == length && id == strings.ToLower(id)
}

func ValidTraceID(id string) bool { return isLowerHex(id, TraceIDHexLength) }

func ValidSpanID(id string) bool { return isLowerHex(id, SpanIDHexLength) }

func ClosedQuery(values url.Values, allowed []string) *InvalidError {
	var issues []FieldIssue
	for _, name := range slices.Sorted(maps.Keys(values)) {
		switch {
		case !slices.Contains(allowed, name):
			issues = append(issues, FieldIssue{Pointer: QueryPointerPrefix + name, Detail: "unsupported query parameter", Rule: RuleClosedSchema})
		case len(values[name]) != 1:
			issues = append(issues, FieldIssue{Pointer: QueryPointerPrefix + name, Detail: "parameter must be given once", Rule: RuleClosedSchema})
		}
	}
	if len(issues) == 0 {
		return nil
	}
	return &InvalidError{Issues: issues}
}

func LogQueryParams() []string { return slices.Clone(logParams) }

func LogLevels() []string { return slices.Clone(logLevels) }

func timeParam(values url.Values, name string, fallback time.Time) (time.Time, *InvalidError) {
	raw := values.Get(name)
	if raw == "" {
		return fallback, nil
	}
	at, err := time.Parse(time.RFC3339Nano, raw)
	if err != nil {
		return time.Time{}, QueryIssue(name, "time must be RFC 3339", RuleValidation)
	}
	return at, nil
}

func window(values url.Values, now time.Time, lim Limits) (time.Time, time.Time, *InvalidError) {
	to, bad := timeParam(values, QueryParamTo, now)
	if bad != nil {
		return time.Time{}, time.Time{}, bad
	}
	from, bad := timeParam(values, QueryParamFrom, to.Add(-lim.DefaultLookback))
	if bad != nil {
		return time.Time{}, time.Time{}, bad
	}
	if !from.Before(to) || to.Sub(from) > lim.MaxLookback {
		return time.Time{}, time.Time{}, QueryIssue(QueryParamFrom, "time range is empty or wider than the maximum lookback", RuleValidation)
	}
	return from, to, nil
}

func checkFilters(q LogQuery, lim Limits) *InvalidError {
	switch {
	case len(q.Contains) > lim.MaxSearchLength:
		return QueryIssue("q", "filter is longer than the maximum search length", RuleValidation)
	case len(q.Service) > lim.MaxServiceLength:
		return QueryIssue("service", "filter is longer than the maximum service length", RuleValidation)
	case !slices.Contains(logLevels, q.Level):
		return QueryIssue("level", "unknown level", RuleValidation)
	case q.TraceID != "" && !ValidTraceID(q.TraceID):
		return QueryIssue("traceId", "traceId must be 32 lower-case hex characters", RuleValidation)
	}
	return nil
}

func fixedWindow(values url.Values, after *LogPosition) (time.Time, time.Time, *InvalidError) {
	for _, name := range []string{QueryParamFrom, QueryParamTo} {
		if values.Has(name) {
			return time.Time{}, time.Time{}, QueryIssue(name, "the window is fixed by the cursor; omit from and to when sending a cursor", RuleValidation)
		}
	}
	return time.Unix(0, after.FromNanos).UTC(), time.Unix(0, after.ToNanos).UTC(), nil
}

func FromQuery(values url.Values, now time.Time, lim Limits, after *LogPosition) (LogQuery, error) {
	if bad := ClosedQuery(values, logParams); bad != nil {
		return LogQuery{}, bad
	}
	from, to, bad := time.Time{}, time.Time{}, (*InvalidError)(nil)
	if after != nil {
		from, to, bad = fixedWindow(values, after)
	} else {
		from, to, bad = window(values, now, lim)
	}
	if bad != nil {
		return LogQuery{}, bad
	}
	q := LogQuery{
		Service: values.Get("service"), Level: strings.ToUpper(values.Get("level")),
		TraceID: values.Get("traceId"), Contains: values.Get("q"), From: from, To: to, After: after,
	}
	if bad = checkFilters(q, lim); bad != nil {
		return LogQuery{}, bad
	}
	return q, nil
}

func ToLogViews(records []LogRecord) []LogView {
	out := make([]LogView, 0, len(records))
	for _, r := range records {
		out = append(out, LogView{Timestamp: r.Time.UTC(), Service: r.Service, Level: r.Level, TraceID: r.TraceID, SpanID: r.SpanID, Line: r.Line})
	}
	return out
}

func toSpanView(s Span) SpanView {
	return SpanView{
		SpanID: s.SpanID, ParentSpanID: s.ParentID, Service: s.Service, Name: s.Name,
		StartTime: time.Unix(0, s.StartNanos).UTC(), DurationNanos: strconv.FormatInt(s.EndNanos-s.StartNanos, 10),
		Failed: s.Failed, Attributes: s.Attributes,
	}
}

func ToTraceView(t Trace) TraceView {
	view := TraceView{TraceID: t.TraceID, Truncated: t.Truncated, Spans: make([]SpanView, 0, len(t.Spans)), Bottlenecks: make([]BottleneckView, 0, len(t.Bottlenecks))}
	for _, s := range t.Spans {
		view.Spans = append(view.Spans, toSpanView(s))
	}
	for _, b := range t.Bottlenecks {
		view.Bottlenecks = append(view.Bottlenecks, BottleneckView{
			SpanID: b.SpanID, Service: b.Service, Name: b.Name, Category: b.Category, SelfTimeNanos: strconv.FormatInt(b.SelfNanos, 10),
		})
	}
	return view
}

func NormalizeLevel(raw string) string {
	level := strings.ToUpper(strings.TrimSpace(raw))
	if level == "" || !slices.Contains(logLevels, level) {
		return "UNKNOWN"
	}
	return level
}

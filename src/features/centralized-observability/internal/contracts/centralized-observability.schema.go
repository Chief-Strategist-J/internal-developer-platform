/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY SCHEMA (V.3 role 03)

 1. Role:
    - FromQuery validates the closed set of search parameters and maps them in; ToLogView and ToTraceView map out.
 2. Invariants:
    - Unknown or repeated parameters are rejected (AP-06); tenant is never read from the request.
    - Times are RFC 3339; nanosecond durations leave as strings (AP-05).
    - Zero inline comments below this header.
*/
package contracts

import (
	"encoding/hex"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

var logParams = []string{"service", "level", "traceId", "q", "from", "to", "limit", "cursor"}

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
	Spans       []SpanView       `json:"spans"`
	Bottlenecks []BottleneckView `json:"bottlenecks"`
}

func ValidTraceID(id string) bool {
	_, err := hex.DecodeString(id)
	return err == nil && len(id) == TraceIDHexLength && id == strings.ToLower(id)
}

func closedParams(values url.Values) error {
	for name, given := range values {
		if !slices.Contains(logParams, name) || len(given) != 1 {
			return fmt.Errorf("%w: unsupported parameter %q", ErrInvalid, name)
		}
	}
	return nil
}

func timeParam(raw string, fallback time.Time) (time.Time, error) {
	if raw == "" {
		return fallback, nil
	}
	at, err := time.Parse(time.RFC3339Nano, raw)
	if err != nil {
		return time.Time{}, fmt.Errorf("%w: time must be RFC 3339", ErrInvalid)
	}
	return at, nil
}

func window(values url.Values, now time.Time, maxLookback time.Duration) (time.Time, time.Time, error) {
	to, err := timeParam(values.Get("to"), now)
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	from, err := timeParam(values.Get("from"), to.Add(-DefaultLookback))
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	if !from.Before(to) || to.Sub(from) > maxLookback {
		return time.Time{}, time.Time{}, fmt.Errorf("%w: time range is empty or too wide", ErrInvalid)
	}
	return from, to, nil
}

func checkFilters(q LogQuery) error {
	if len(q.Contains) > MaxSearchLength || len(q.Service) > MaxServiceLength {
		return fmt.Errorf("%w: filter is too long", ErrInvalid)
	}
	if !slices.Contains(logLevels, q.Level) {
		return fmt.Errorf("%w: unknown level", ErrInvalid)
	}
	if q.TraceID != "" && !ValidTraceID(q.TraceID) {
		return fmt.Errorf("%w: traceId must be 32 lower-case hex characters", ErrInvalid)
	}
	return nil
}

func FromQuery(values url.Values, now time.Time, maxLookback time.Duration) (LogQuery, error) {
	if err := closedParams(values); err != nil {
		return LogQuery{}, err
	}
	from, to, err := window(values, now, maxLookback)
	if err != nil {
		return LogQuery{}, err
	}
	q := LogQuery{
		Service: values.Get("service"), Level: strings.ToUpper(values.Get("level")),
		TraceID: values.Get("traceId"), Contains: values.Get("q"), From: from, To: to,
	}
	return q, checkFilters(q)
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
	view := TraceView{TraceID: t.TraceID, Spans: make([]SpanView, 0, len(t.Spans)), Bottlenecks: make([]BottleneckView, 0, len(t.Bottlenecks))}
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

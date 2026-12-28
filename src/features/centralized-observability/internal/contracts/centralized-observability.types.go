/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY TYPES (V.3 role 04)

 1. Role:
    - Query and result types for log search and trace retrieval, and the feature configuration with its fail-closed validation.
 2. Invariants:
    - Tenant always comes from the verified principal; no type carries a caller-chosen tenant.
    - Trace and span ids are lower-case hex.
    - Every limit is read from configuration; a limit without an owner-sourced value stays unset and blocks startup while the feature is enabled.
    - Zero inline comments below this header.
*/
package contracts

import (
	"fmt"
	"net/url"
	"strings"
	"time"
)

const (
	FeatureName = "centralized-observability"

	TraceIDHexLength = 32
	SpanIDHexLength  = 16
	RecordKeyLength  = 16

	QueryPointerPrefix = "/query/"
	PathPointerPrefix  = "/path/"
	QueryParamCursor   = "cursor"
	QueryParamLimit    = "limit"
	QueryParamFrom     = "from"
	QueryParamTo       = "to"
	ListSortKey        = "timestamp_desc_key_desc"
	RuleClosedSchema   = "AP-06"
	RuleValidation     = "AP-21"
	RedactedValue      = "[REDACTED]"
)

type Config struct {
	Enabled                bool
	LokiURL                string
	TempoURL               string
	PrometheusURL          string
	RequestTimeout         time.Duration
	MaxResponseBytes       int64
	DefaultLookback        time.Duration
	MaxLookback            time.Duration
	MaxSearchLength        int
	MaxServiceLength       int
	MaxSpans               int
	MaxAttributesPerSpan   int
	MaxAttributeValueBytes int
	MaxBottlenecks         int
	DefaultStepSeconds     int
	MaxStepSeconds         int
	DefaultAppLogLimit     int
}

type Limits struct {
	DefaultLookback    time.Duration
	MaxLookback        time.Duration
	MaxSearchLength    int
	MaxServiceLength   int
	DefaultStepSeconds int
	MaxStepSeconds     int
	DefaultAppLogLimit int
}

type TraceBounds struct {
	MaxSpans               int
	MaxAttributesPerSpan   int
	MaxAttributeValueBytes int
	MaxBottlenecks         int
}

func (c Config) Limits() Limits {
	return Limits{
		DefaultLookback: c.DefaultLookback, MaxLookback: c.MaxLookback,
		MaxSearchLength: c.MaxSearchLength, MaxServiceLength: c.MaxServiceLength,
		DefaultStepSeconds: c.DefaultStepSeconds, MaxStepSeconds: c.MaxStepSeconds, DefaultAppLogLimit: c.DefaultAppLogLimit,
	}
}

func (c Config) Bounds() TraceBounds {
	return TraceBounds{MaxSpans: c.MaxSpans, MaxAttributesPerSpan: c.MaxAttributesPerSpan, MaxAttributeValueBytes: c.MaxAttributeValueBytes, MaxBottlenecks: c.MaxBottlenecks}
}

func validStoreURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

func (c Config) missing() []string {
	var out []string
	checks := []struct {
		key string
		ok  bool
	}{
		{"loki_url (env LOKI_URL, an http(s) URL)", validStoreURL(c.LokiURL)},
		{"tempo_url (env TEMPO_URL, an http(s) URL)", validStoreURL(c.TempoURL)},
		{"request_timeout_seconds", c.RequestTimeout > 0},
		{"max_response_bytes", c.MaxResponseBytes > 0},
		{"default_lookback_seconds", c.DefaultLookback > 0},
		{"max_lookback_seconds", c.MaxLookback >= c.DefaultLookback && c.MaxLookback > 0},
		{"max_search_length", c.MaxSearchLength > 0},
		{"max_service_length", c.MaxServiceLength > 0},
		{"max_spans", c.MaxSpans > 0},
		{"max_attributes_per_span", c.MaxAttributesPerSpan > 0},
		{"max_attribute_value_bytes", c.MaxAttributeValueBytes > 0},
		{"max_bottlenecks", c.MaxBottlenecks > 0},
	}
	for _, check := range checks {
		if !check.ok {
			out = append(out, check.key)
		}
	}
	return out
}

func (c Config) Validate() error {
	if !c.Enabled {
		return nil
	}
	if gaps := c.missing(); len(gaps) > 0 {
		return fmt.Errorf("centralized_observability is enabled but %s must be set to an owner-declared value", strings.Join(gaps, ", "))
	}
	return nil
}

type LogPosition struct {
	FromNanos int64
	ToNanos   int64
	LastNanos int64
	LastKey   string
	Skip      int
}

type LogQuery struct {
	TenantID  string
	Service   string
	Namespace string
	Level     string
	TraceID   string
	Contains  string
	From      time.Time
	To        time.Time
	Limit     int
	After     *LogPosition
}

type LogRecord struct {
	Time      time.Time
	UnixNanos int64
	Key       string
	Service   string
	Level     string
	TraceID   string
	SpanID    string
	Line      string
}

type LogPage struct {
	Records []LogRecord
	Next    *LogPosition
}

type Span struct {
	SpanID     string
	ParentID   string
	TenantID   string
	Service    string
	Name       string
	StartNanos int64
	EndNanos   int64
	Failed     bool
	Attributes map[string]string
}

type Bottleneck struct {
	SpanID    string
	Service   string
	Name      string
	Category  string
	SelfNanos int64
}

type Trace struct {
	TraceID     string
	Spans       []Span
	Bottlenecks []Bottleneck
	Truncated   bool
}

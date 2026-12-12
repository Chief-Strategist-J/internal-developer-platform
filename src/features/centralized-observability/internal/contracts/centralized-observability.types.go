/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY TYPES (V.3 role 04)

 1. Role:
    - Query and result types for log search and trace retrieval, domain errors and configuration defaults.
 2. Invariants:
    - Tenant always comes from the verified principal; no type carries a caller-chosen tenant.
    - Trace and span ids are lower-case hex.
    - Zero inline comments below this header.
*/
package contracts

import (
	"errors"
	"time"
)

const (
	FeatureName = "centralized-observability"

	DefaultLookback    = time.Hour
	DefaultMaxLookback = 7 * 24 * time.Hour
	DefaultTimeout     = 5 * time.Second
	MaxSearchLength    = 256
	MaxServiceLength   = 128
	MaxResponseBytes   = 16 << 20
	MaxBottlenecks     = 5

	TraceIDHexLength = 32
)

var (
	ErrInvalid     = errors.New("invalid observability request")
	ErrNotFound    = errors.New("trace not found")
	ErrUnavailable = errors.New("telemetry store unavailable")
)

type Config struct {
	LokiURL     string
	TempoURL    string
	Timeout     time.Duration
	MaxLookback time.Duration
}

func (c Config) WithDefaults() Config {
	if c.Timeout <= 0 {
		c.Timeout = DefaultTimeout
	}
	if c.MaxLookback <= 0 {
		c.MaxLookback = DefaultMaxLookback
	}
	return c
}

type LogQuery struct {
	TenantID string
	Service  string
	Level    string
	TraceID  string
	Contains string
	From     time.Time
	To       time.Time
	Limit    int
}

type LogRecord struct {
	Time      time.Time
	UnixNanos int64
	Service   string
	Level     string
	TraceID   string
	SpanID    string
	Line      string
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
}

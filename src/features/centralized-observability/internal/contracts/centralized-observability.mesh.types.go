package contracts

import (
	"encoding/base64"
	"regexp"
	"strings"
	"time"

	sharedErrors "internal-developer-platform/src/shared/errors"
)

const (
	SignalOverview    = "overview"
	SignalTraffic     = "traffic"
	SignalLatency     = "latency"
	SignalErrors      = "errors"
	SignalThroughput  = "throughput"
	SignalConnections = "connections"
	SignalService     = "service"
)

var meshName = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?$`)

type MeshLimits struct {
	MaxWindow    time.Duration
	SampleWindow time.Duration
	MaxItems     int
}

type MeshSettings struct {
	ClusterIDs         []string
	DefaultStepSeconds int
	MaxStepSeconds     int
}

type MeshQuery struct {
	TenantID    string
	Platform    bool
	ClusterID   string
	Namespace   string
	Service     string
	From        time.Time
	To          time.Time
	StepSeconds int
}

func (q MeshQuery) Span() time.Duration { return q.To.Sub(q.From) }

func (q MeshQuery) Step(seconds int) time.Duration { return time.Duration(seconds) * time.Second }

func ValidMeshName(value string) bool { return meshName.MatchString(value) }

func MeshServiceID(namespace, name string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(namespace + "/" + name))
}

func ParseMeshServiceID(id string) (string, string, bool) {
	raw, err := base64.RawURLEncoding.Strict().DecodeString(id)
	namespace, name, found := strings.Cut(string(raw), "/")
	return namespace, name, err == nil && found && ValidMeshName(namespace) && ValidMeshName(name)
}

func ErrMeshService() error { return sharedErrors.NewNotFoundError("service not found") }

func ToMeshLogLines(records []LogRecord) []MeshLogLine {
	out := make([]MeshLogLine, 0, len(records))
	for _, r := range records {
		out = append(out, MeshLogLine{Timestamp: r.Time.UTC(), Level: r.Level, Message: r.Line, TraceID: r.TraceID})
	}
	return out
}

type MeshPoint struct {
	Timestamp time.Time `json:"timestamp"`
	Value     float64   `json:"value"`
}

type MeshSeries struct {
	Metric string            `json:"metric"`
	Unit   string            `json:"unit"`
	Labels map[string]string `json:"labels,omitempty"`
	Points []MeshPoint       `json:"points"`
}

type MeshSeriesView struct {
	From   time.Time    `json:"from"`
	To     time.Time    `json:"to"`
	Series []MeshSeries `json:"series"`
}

type MeshNode struct {
	ID        string `json:"id"`
	Namespace string `json:"namespace"`
	Name      string `json:"name"`
	Version   string `json:"version,omitempty"`
}

type MeshEdge struct {
	SourceID          string   `json:"sourceId"`
	TargetID          string   `json:"targetId"`
	RequestsPerSecond *float64 `json:"requestsPerSecond,omitempty"`
	ErrorRatio        *float64 `json:"errorRatio,omitempty"`
}

type MeshTopologyView struct {
	From  time.Time  `json:"from"`
	To    time.Time  `json:"to"`
	Nodes []MeshNode `json:"nodes"`
	Edges []MeshEdge `json:"edges"`
}

type MeshTraceSummary struct {
	TraceID     string    `json:"traceId"`
	RootService string    `json:"rootService"`
	RootName    string    `json:"rootName"`
	StartTime   time.Time `json:"startTime"`
	DurationMs  float64   `json:"durationMs"`
}

type MeshServiceVersion struct {
	Version           string   `json:"version"`
	RequestsPerSecond *float64 `json:"requestsPerSecond,omitempty"`
	ErrorRatio        *float64 `json:"errorRatio,omitempty"`
}

type MeshLogLine struct {
	Timestamp time.Time `json:"timestamp"`
	Level     string    `json:"level"`
	Message   string    `json:"message"`
	TraceID   string    `json:"traceId,omitempty"`
}

type MeshTrafficSample struct {
	ErrorRatio   float64
	P99LatencyMs float64
}

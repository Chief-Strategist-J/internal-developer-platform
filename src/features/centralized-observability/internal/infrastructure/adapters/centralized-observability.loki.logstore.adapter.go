/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY LOKI ADAPTER (V.3 role 11)

 1. Role:
    - Reads log records from Loki query_range, newest first, and gives every row a stable key so equal timestamps keep a total order.
 2. Invariants:
    - No tenant, no request. Rows whose stream is not the caller tenant are dropped even if Loki returned them.
    - A 200 answer with status "error" or an unexpected result type is a failure, never an empty page (I-145).
    - A continuation asks Loki for the rows already delivered at the last timestamp on top of the page size and drops them by key.
    - Zero inline comments below this header.
*/
package adapters

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	"internal-developer-platform/src/features/centralized-observability/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/kernel"
)

const (
	vendorLoki  = "loki"
	lokiOK      = "success"
	lokiStreams = "streams"
)

type LokiAdapter struct {
	baseURL string
	vendor  vendorClient
}

func NewLokiAdapter(baseURL string, client *http.Client, opts VendorOptions) *LokiAdapter {
	return &LokiAdapter{baseURL: strings.TrimRight(baseURL, "/"), vendor: newVendorClient(vendorLoki, client, opts)}
}

type lokiStream struct {
	Stream map[string]string `json:"stream"`
	Values [][]string        `json:"values"`
}

type lokiResponse struct {
	Status    string `json:"status"`
	ErrorType string `json:"errorType"`
	Data      struct {
		ResultType string       `json:"resultType"`
		Result     []lokiStream `json:"result"`
	} `json:"data"`
}

type lokiLine struct {
	Body    json.RawMessage `json:"body"`
	TraceID string          `json:"traceid"`
	SpanID  string          `json:"spanid"`
}

func lokiFailure(body lokiResponse) error {
	if body.Status == lokiOK && body.Data.ResultType == lokiStreams {
		return nil
	}
	switch body.ErrorType {
	case "timeout", "canceled", "unavailable":
		return portError(kernel.PortErrorUnavailable, "loki reported "+body.ErrorType, nil)
	case "bad_data", "execution", "internal":
		return portError(kernel.PortErrorInternal, "loki reported "+body.ErrorType, nil)
	}
	return portError(kernel.PortErrorUnknown, "loki answered an unexpected result", nil)
}

func recordKey(stream map[string]string, nanos int64, line string) string {
	labels := make([]string, 0, len(stream))
	for name, value := range stream {
		labels = append(labels, name+"="+value)
	}
	slices.Sort(labels)
	sum := sha256.Sum256([]byte(strings.Join(labels, ",") + "\x00" + strconv.FormatInt(nanos, 10) + "\x00" + line))
	return hex.EncodeToString(sum[:contracts.RecordKeyLength/2])
}

func record(stream map[string]string, value []string) (contracts.LogRecord, bool) {
	if len(value) < 2 {
		return contracts.LogRecord{}, false
	}
	nanos, err := strconv.ParseInt(value[0], 10, 64)
	if err != nil || nanos < 0 {
		return contracts.LogRecord{}, false
	}
	out := contracts.LogRecord{
		Time: time.Unix(0, nanos), UnixNanos: nanos, Key: recordKey(stream, nanos, value[1]),
		Service: stream["service_name"], Level: contracts.NormalizeLevel(stream["level"]), Line: value[1],
	}
	var line lokiLine
	if json.Unmarshal([]byte(value[1]), &line) == nil && len(line.Body) > 0 {
		out.Line = bodyText(line.Body)
		if contracts.ValidTraceID(line.TraceID) {
			out.TraceID = line.TraceID
		}
		if contracts.ValidSpanID(line.SpanID) {
			out.SpanID = line.SpanID
		}
	}
	return out, true
}

func bodyText(body json.RawMessage) string {
	var text string
	if json.Unmarshal(body, &text) == nil {
		return text
	}
	return string(body)
}

func (a *LokiAdapter) params(q contracts.LogQuery) url.Values {
	limit, end := q.Limit, q.To.UnixNano()
	if q.After != nil {
		limit, end = limit+q.After.Skip, q.After.LastNanos+1
	}
	return url.Values{
		"query": {queries.FlowSelectLogsByTenant(q)}, "direction": {"backward"}, "limit": {strconv.Itoa(limit)},
		"start": {strconv.FormatInt(q.From.UnixNano(), 10)}, "end": {strconv.FormatInt(end, 10)},
	}
}

func (a *LokiAdapter) SearchLogs(ctx context.Context, q contracts.LogQuery) ([]contracts.LogRecord, error) {
	if q.TenantID == "" {
		return nil, portError(kernel.PortErrorInvalid, "log search without a tenant", nil)
	}
	var body lokiResponse
	err := instrument.Span(ctx, contracts.FeatureName+".adapter.loki.query_range", func(ctx context.Context) error {
		raw, err := a.vendor.get(ctx, q.TenantID, "query_range", a.baseURL, "/loki/api/v1/query_range?"+a.params(q).Encode())
		if err != nil {
			return err
		}
		if err := json.Unmarshal(raw, &body); err != nil {
			return portError(kernel.PortErrorUnknown, "loki response is not readable", err)
		}
		return lokiFailure(body)
	})
	if err != nil {
		return nil, err
	}
	return selectRows(ctx, body.Data.Result, q), nil
}

func selectRows(ctx context.Context, streams []lokiStream, q contracts.LogQuery) []contracts.LogRecord {
	var out []contracts.LogRecord
	unreadable := 0
	for _, s := range streams {
		if s.Stream["tenant_id"] != q.TenantID {
			continue
		}
		for _, value := range s.Values {
			r, ok := record(s.Stream, value)
			if !ok {
				unreadable++
			}
			if ok && r.UnixNanos >= q.From.UnixNano() && r.UnixNanos < q.To.UnixNano() && (q.After == nil || q.After.Before(r.UnixNanos, r.Key)) {
				out = append(out, r)
			}
		}
	}
	if unreadable > 0 {
		instrument.AddEvent(ctx, "error.recovered", attribute.String("recovery.kind", "row_skipped"), attribute.Int("row.count", unreadable))
	}
	slices.SortStableFunc(out, func(a, b contracts.LogRecord) int {
		return cmp.Or(cmp.Compare(b.UnixNanos, a.UnixNanos), cmp.Compare(b.Key, a.Key))
	})
	return out[:min(q.Limit, len(out))]
}

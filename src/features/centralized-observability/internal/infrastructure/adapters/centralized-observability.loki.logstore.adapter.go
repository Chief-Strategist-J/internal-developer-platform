/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY LOKI ADAPTER (V.3 role 11)

 1. Role:
    - Reads log records from Loki query_range, newest first, and owns the bounded GET shared by the store adapters.
 2. Invariants:
    - No tenant, no request. Upstream status and body never reach the caller; failures are ErrUnavailable.
    - Response size is bounded; the client carries the timeout.
    - Records with an identical nanosecond across a page boundary are skipped by the time cursor.
    - Zero inline comments below this header.
*/
package adapters

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	"internal-developer-platform/src/features/centralized-observability/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/observability/instrument"
)

type LokiAdapter struct {
	baseURL string
	client  *http.Client
}

func NewLokiAdapter(baseURL string, client *http.Client) *LokiAdapter {
	return &LokiAdapter{baseURL: strings.TrimRight(baseURL, "/"), client: client}
}

type lokiStream struct {
	Stream map[string]string `json:"stream"`
	Values [][]string        `json:"values"`
}

type lokiResponse struct {
	Data struct {
		Result []lokiStream `json:"result"`
	} `json:"data"`
}

type lokiLine struct {
	Body    json.RawMessage `json:"body"`
	TraceID string          `json:"traceid"`
	SpanID  string          `json:"spanid"`
}

func get(ctx context.Context, client *http.Client, target string, out any) error {
	return instrument.ClientSpan(ctx, contracts.FeatureName+".adapter.get", func(ctx context.Context) error {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
		if err != nil || req.URL.Host == "" {
			return instrument.NewError("unavailable", "telemetry store is not configured", contracts.ErrUnavailable)
		}
		resp, err := client.Do(req)
		if err != nil {
			return instrument.NewError("unavailable", "telemetry store request failed", contracts.ErrUnavailable, err)
		}
		defer func() { _ = resp.Body.Close() }()
		return decodeResponse(resp, out)
	})
}

func decodeResponse(resp *http.Response, out any) error {
	if resp.StatusCode == http.StatusNotFound {
		return instrument.NewError("not_found", "telemetry record not found", contracts.ErrNotFound)
	}
	if resp.StatusCode != http.StatusOK {
		return instrument.NewError("unknown", fmt.Sprintf("telemetry store answered %d", resp.StatusCode), contracts.ErrUnavailable)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, contracts.MaxResponseBytes)).Decode(out); err != nil {
		return instrument.NewError("unknown", "telemetry store response is not readable", contracts.ErrUnavailable, err)
	}
	return nil
}

func record(stream map[string]string, value []string) (contracts.LogRecord, bool) {
	if len(value) < 2 {
		return contracts.LogRecord{}, false
	}
	nanos, err := strconv.ParseInt(value[0], 10, 64)
	if err != nil {
		return contracts.LogRecord{}, false
	}
	out := contracts.LogRecord{
		Time: time.Unix(0, nanos), UnixNanos: nanos,
		Service: stream["service_name"], Level: strings.ToUpper(stream["level"]), Line: value[1],
	}
	var line lokiLine
	if json.Unmarshal([]byte(value[1]), &line) == nil && len(line.Body) > 0 {
		out.TraceID, out.SpanID, out.Line = line.TraceID, line.SpanID, bodyText(line.Body)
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

func (a *LokiAdapter) SearchLogs(ctx context.Context, q contracts.LogQuery) ([]contracts.LogRecord, error) {
	if q.TenantID == "" {
		return nil, instrument.NewError("invalid", "log search without a tenant", contracts.ErrInvalid)
	}
	params := url.Values{
		"query": {queries.FlowSelectLogsByTenant(q)}, "direction": {"backward"}, "limit": {strconv.Itoa(q.Limit)},
		"start": {strconv.FormatInt(q.From.UnixNano(), 10)}, "end": {strconv.FormatInt(q.To.UnixNano(), 10)},
	}
	var body lokiResponse
	if err := get(ctx, a.client, a.baseURL+"/loki/api/v1/query_range?"+params.Encode(), &body); err != nil {
		return nil, err
	}
	return newestFirst(body.Data.Result, q.Limit), nil
}

func newestFirst(streams []lokiStream, limit int) []contracts.LogRecord {
	var out []contracts.LogRecord
	for _, s := range streams {
		for _, value := range s.Values {
			if r, ok := record(s.Stream, value); ok {
				out = append(out, r)
			}
		}
	}
	slices.SortStableFunc(out, func(a, b contracts.LogRecord) int { return cmp.Compare(b.UnixNanos, a.UnixNanos) })
	return out[:min(limit, len(out))]
}

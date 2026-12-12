/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY TEMPO ADAPTER (V.3 role 11)

 1. Role:
    - Reads one trace from Tempo and flattens its batches into spans tagged with their resource tenant.
 2. Invariants:
    - The trace id is validated hex before it enters the URL path.
    - Span ids arrive base64 encoded and leave as hex.
    - Zero inline comments below this header.
*/
package adapters

import (
	"context"
	"encoding/hex"
	"net/http"
	"strconv"
	"strings"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	"internal-developer-platform/src/infra/observability/instrument"
)

type TempoAdapter struct {
	baseURL string
	client  *http.Client
}

func NewTempoAdapter(baseURL string, client *http.Client) *TempoAdapter {
	return &TempoAdapter{baseURL: strings.TrimRight(baseURL, "/"), client: client}
}

type tempoAttribute struct {
	Key   string `json:"key"`
	Value struct {
		String *string `json:"stringValue"`
		Int    *string `json:"intValue"`
		Bool   *bool   `json:"boolValue"`
	} `json:"value"`
}

type tempoSpan struct {
	SpanID     []byte           `json:"spanId"`
	ParentID   []byte           `json:"parentSpanId"`
	Name       string           `json:"name"`
	Start      int64            `json:"startTimeUnixNano,string"`
	End        int64            `json:"endTimeUnixNano,string"`
	Attributes []tempoAttribute `json:"attributes"`
	Status     struct {
		Code string `json:"code"`
	} `json:"status"`
}

type tempoBatch struct {
	Resource struct {
		Attributes []tempoAttribute `json:"attributes"`
	} `json:"resource"`
	ScopeSpans []struct {
		Spans []tempoSpan `json:"spans"`
	} `json:"scopeSpans"`
}

type tempoTrace struct {
	Batches []tempoBatch `json:"batches"`
}

func attributes(list []tempoAttribute) map[string]string {
	out := make(map[string]string, len(list))
	for _, a := range list {
		switch {
		case a.Value.String != nil:
			out[a.Key] = *a.Value.String
		case a.Value.Int != nil:
			out[a.Key] = *a.Value.Int
		case a.Value.Bool != nil:
			out[a.Key] = strconv.FormatBool(*a.Value.Bool)
		}
	}
	return out
}

func batchSpans(batch tempoBatch) []contracts.Span {
	resource := attributes(batch.Resource.Attributes)
	var out []contracts.Span
	for _, scope := range batch.ScopeSpans {
		for _, s := range scope.Spans {
			out = append(out, contracts.Span{
				SpanID: hex.EncodeToString(s.SpanID), ParentID: hex.EncodeToString(s.ParentID),
				TenantID: resource["tenant.id"], Service: resource["service.name"], Name: s.Name,
				StartNanos: s.Start, EndNanos: s.End, Failed: s.Status.Code == "STATUS_CODE_ERROR",
				Attributes: attributes(s.Attributes),
			})
		}
	}
	return out
}

func (a *TempoAdapter) FetchSpans(ctx context.Context, traceID string) ([]contracts.Span, error) {
	if !contracts.ValidTraceID(traceID) {
		return nil, instrument.NewError("invalid", "malformed trace id", contracts.ErrInvalid)
	}
	var body tempoTrace
	if err := get(ctx, a.client, a.baseURL+"/api/traces/"+traceID, &body); err != nil {
		return nil, err
	}
	var out []contracts.Span
	for _, batch := range body.Batches {
		out = append(out, batchSpans(batch)...)
	}
	return out, nil
}

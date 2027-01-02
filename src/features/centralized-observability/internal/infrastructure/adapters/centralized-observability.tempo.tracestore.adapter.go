/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY TEMPO ADAPTER (V.3 role 11)

 1. Role:
    - Reads one trace from Tempo and flattens its batches into spans tagged with their tenant: the resource one, else the span one.
 2. Invariants:
    - A span tenant is only ever set by platform servers: the node agent and the browser relay delete it from others.
    - The trace id is validated hex before it enters the URL path.
    - Span ids arrive base64 encoded and leave as hex.
    - Only a Tempo 404 is "trace not found"; a 200 answer carrying an error is a failure (I-145).
    - Zero inline comments below this header.
*/
package adapters

import (
	"cmp"
	"context"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/kernel"
)

const vendorTempo = "tempo"

type TempoAdapter struct {
	baseURL string
	vendor  vendorClient
}

func NewTempoAdapter(baseURL string, client *http.Client, opts VendorOptions) *TempoAdapter {
	return &TempoAdapter{baseURL: strings.TrimRight(baseURL, "/"), vendor: newVendorClient(vendorTempo, client, opts)}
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
	Error   string       `json:"error"`
	Message string       `json:"message"`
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
			attrs := attributes(s.Attributes)
			out = append(out, contracts.Span{
				SpanID: hex.EncodeToString(s.SpanID), ParentID: hex.EncodeToString(s.ParentID),
				TenantID: cmp.Or(resource["tenant.id"], attrs["tenant.id"]), Service: resource["service.name"], Name: s.Name,
				StartNanos: s.Start, EndNanos: s.End, Failed: s.Status.Code == "STATUS_CODE_ERROR",
				Attributes: attrs,
			})
		}
	}
	return out
}

func (a *TempoAdapter) fetch(ctx context.Context, tenantID, traceID string) (tempoTrace, error) {
	var body tempoTrace
	err := instrument.Span(ctx, contracts.FeatureName+".adapter.tempo.trace", func(ctx context.Context) error {
		raw, err := a.vendor.get(ctx, tenantID, "trace", a.baseURL, "/api/traces/"+traceID)
		if err != nil {
			return err
		}
		if err := json.Unmarshal(raw, &body); err != nil {
			return portError(kernel.PortErrorUnknown, "tempo response is not readable", err)
		}
		if body.Error != "" || body.Message != "" {
			return portError(kernel.PortErrorInternal, "tempo answered an error body", nil)
		}
		return nil
	})
	return body, err
}

func (a *TempoAdapter) FetchSpans(ctx context.Context, tenantID, traceID string) ([]contracts.Span, error) {
	if !contracts.ValidTraceID(traceID) {
		return nil, portError(kernel.PortErrorInvalid, "malformed trace id", nil)
	}
	body, err := a.fetch(ctx, tenantID, traceID)
	if err != nil {
		return nil, err
	}
	var out []contracts.Span
	for _, batch := range body.Batches {
		out = append(out, batchSpans(batch)...)
	}
	return out, nil
}

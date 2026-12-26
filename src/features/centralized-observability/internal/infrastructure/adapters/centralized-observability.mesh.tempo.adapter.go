/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY MESH TRACE SEARCH ADAPTER (V.3 role 11)

 - Searches Tempo with a tenant-scoped TraceQL query, one bounded attempt, newest trace first.
*/
package adapters

import (
	"cmp"
	"context"
	"encoding/json"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	"internal-developer-platform/src/features/centralized-observability/internal/infrastructure/ports"
	"internal-developer-platform/src/features/centralized-observability/internal/infrastructure/queries"
	"internal-developer-platform/src/shared/kernel"
)

var _ ports.MeshTraceSearchPort = (*TempoAdapter)(nil)

type tempoHit struct {
	TraceID     string  `json:"traceID"`
	RootService string  `json:"rootServiceName"`
	RootName    string  `json:"rootTraceName"`
	Start       int64   `json:"startTimeUnixNano,string"`
	DurationMs  float64 `json:"durationMs"`
}

func toSummary(h tempoHit) contracts.MeshTraceSummary {
	padded := strings.Repeat("0", max(0, contracts.TraceIDHexLength-len(h.TraceID))) + strings.ToLower(h.TraceID)
	return contracts.MeshTraceSummary{TraceID: padded, RootService: h.RootService, RootName: h.RootName,
		StartTime: time.Unix(0, h.Start).UTC(), DurationMs: h.DurationMs}
}

func (a *TempoAdapter) SearchTraces(ctx context.Context, scope ports.MeshScope, window ports.MeshWindow, limit int) ([]contracts.MeshTraceSummary, error) {
	namespace := ""
	if len(scope.Namespaces) == 1 {
		namespace = scope.Namespaces[0]
	}
	params := url.Values{
		"q": {queries.TraceQL(scope.TenantID, namespace, scope.ServiceName)}, "limit": {strconv.Itoa(limit)},
		"start": {strconv.FormatInt(window.From.Unix(), 10)}, "end": {strconv.FormatInt(window.To.Unix()+1, 10)},
	}
	raw, err := a.vendor.get(ctx, "search", a.baseURL+"/api/search?"+params.Encode())
	if err != nil {
		return nil, err
	}
	var body struct {
		Traces []tempoHit `json:"traces"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		return nil, portError(kernel.PortErrorUnknown, "tempo search response is not readable", err)
	}
	out := make([]contracts.MeshTraceSummary, 0, len(body.Traces))
	for _, hit := range body.Traces {
		out = append(out, toSummary(hit))
	}
	slices.SortFunc(out, func(x, y contracts.MeshTraceSummary) int {
		return cmp.Or(y.StartTime.Compare(x.StartTime), cmp.Compare(x.TraceID, y.TraceID))
	})
	return out, nil
}

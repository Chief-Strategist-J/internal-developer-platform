/*
ALGORITHM & ARCHITECTURE BLUEPRINT: PEER SIGNALS ADAPTER (V.3 role 11, I-03, OB v4.0, EC-R02, D-RB-EXTERNAL)

1. Purpose:
   - Implements PeerSignalsPort on the Prometheus adapter: error ratios of sibling services that call the same
     dependency, so a shared dependency outage is not blamed on the release (EC-R02 second signal).
2. Invariants:
   - The PromQL template arrives from config (rollback.peer_error_query); with no template the port fails closed.
   - Tenant, dependency and excluded service are validated identifiers before they are substituted into the template.
   - An empty or malformed result is an error, never "no peers degraded".
   - Zero inline comments below this header.
*/

package adapters

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"internal-developer-platform/src/features/automated-rollback/internal/contracts"
	"internal-developer-platform/src/features/automated-rollback/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/observability/instrument"
	sharederrors "internal-developer-platform/src/shared/errors"
)

const peerServiceLabel = "service"

type peerVectorResponse struct {
	Status string `json:"status"`
	Data   struct {
		Result []struct {
			Metric map[string]string `json:"metric"`
			Value  [2]any            `json:"value"`
		} `json:"result"`
	} `json:"data"`
}

func (p *HTTPPrometheusSignalsAdapter) WithPeerQuery(template string) *HTTPPrometheusSignalsAdapter {
	p.peerQuery = strings.TrimSpace(template)
	return p
}

func (p *HTTPPrometheusSignalsAdapter) PeerErrorSamples(ctx context.Context, tenantID, dependency, excludeService string) ([]contracts.PeerSample, error) {
	start := time.Now()
	samples, err := instrument.ClientSpanResult(ctx, "GET prometheus peer_error_ratio", func(cctx context.Context) ([]contracts.PeerSample, error) {
		if p.peerQuery == "" {
			return nil, instrument.NewError("unavailable", "peer error query is not configured: fail-closed")
		}
		q := queries.BuildPeerErrorQuery(p.peerQuery, tenantID, dependency, excludeService)
		req, reqErr := http.NewRequestWithContext(cctx, http.MethodGet, p.baseURL+"/api/v1/query?query="+q, nil)
		if reqErr != nil {
			return nil, instrument.FromExternal(reqErr)
		}
		instrument.InjectHTTPHeaders(cctx, req.Header)
		return p.fetchPeerSamples(req, excludeService)
	})
	return samples, recordCPMetric("automated-rollback-prometheus-signals", "peer_error_samples", start, err)
}

func (p *HTTPPrometheusSignalsAdapter) fetchPeerSamples(req *http.Request, excludeService string) ([]contracts.PeerSample, error) {
	resp, doErr := p.client.Do(req)
	if doErr != nil {
		return nil, instrument.FromExternal(sharederrors.NewDownstreamUnavailableError("prometheus peer query failed"))
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, instrument.NewError("unavailable", "prometheus peer query returned a non-200 status")
	}
	return parsePeerSamples(io.LimitReader(resp.Body, maxControlPlaneBody), excludeService)
}

func parsePeerSamples(body io.Reader, excludeService string) ([]contracts.PeerSample, error) {
	var parsed peerVectorResponse
	if err := json.NewDecoder(body).Decode(&parsed); err != nil {
		return nil, instrument.FromExternal(err)
	}
	if parsed.Status != "success" || len(parsed.Data.Result) == 0 {
		return nil, instrument.NewError("unavailable", "prometheus peer query returned no usable result")
	}
	samples := make([]contracts.PeerSample, 0, len(parsed.Data.Result))
	for _, row := range parsed.Data.Result {
		raw, isString := row.Value[1].(string)
		ratio, parseErr := strconv.ParseFloat(raw, 64)
		if !isString || parseErr != nil {
			return nil, instrument.NewError("unavailable", "prometheus peer sample value is not a number")
		}
		if name := row.Metric[peerServiceLabel]; name != excludeService {
			samples = append(samples, contracts.PeerSample{Service: name, ErrorRatio: ratio})
		}
	}
	return samples, nil
}

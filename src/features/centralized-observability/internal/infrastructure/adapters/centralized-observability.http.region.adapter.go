/*
ALGORITHM & ARCHITECTURE BLUEPRINT: REGION PROBE HTTP ADAPTER (V.3 role 11, BR-REG-02)

 1. Role:
    - Calls a regional runner through the guarded client.
 2. Invariants:
    - The secret is sent only over the https endpoint the rules accept; the answer is size bounded. Zero inline comments below this header.
*/
package adapters

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

type RegionProbeAdapter struct {
	client   *http.Client
	maxBytes int64
}

func NewRegionProbeAdapter(client *http.Client, maxBytes int64) *RegionProbeAdapter {
	return &RegionProbeAdapter{client: client, maxBytes: maxBytes}
}

func (a *RegionProbeAdapter) Probe(ctx context.Context, endpoint, secret string, request contracts.ProbeRequest) (contracts.ProbeResponse, error) {
	var out contracts.ProbeResponse
	err := instrument.ClientSpan(ctx, contracts.FeatureName+".adapter.region.probe", func(ctx context.Context) error {
		started := time.Now()
		var err error
		if out, err = a.call(ctx, strings.TrimRight(endpoint, "/")+contracts.ProbeRunnerPath, secret, request); err != nil {
			return err
		}
		if out.DurationSeconds < 0 || out.DurationSeconds > time.Since(started).Seconds() {
			return sharedErrors.NewDownstreamUnavailableError(contracts.MsgSourceUnreadable)
		}
		return nil
	})
	return out, err
}

func (a *RegionProbeAdapter) call(ctx context.Context, target, secret string, request contracts.ProbeRequest) (contracts.ProbeResponse, error) {
	var out struct {
		Data *contracts.ProbeResponse `json:"data"`
	}
	body, err := json.Marshal(request)
	if err != nil {
		return contracts.ProbeResponse{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, bytes.NewReader(body))
	if err != nil {
		return contracts.ProbeResponse{}, err
	}
	req.Header.Set("Authorization", "Bearer "+secret)
	req.Header.Set("Content-Type", "application/json")
	instrument.InjectHTTPHeaders(ctx, req.Header)
	response, err := a.client.Do(req)
	if err != nil {
		return contracts.ProbeResponse{}, err
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return contracts.ProbeResponse{}, sharedErrors.NewDownstreamUnavailableError(contracts.MsgSourceUnreadable)
	}
	if err = json.NewDecoder(io.LimitReader(response.Body, a.maxBytes)).Decode(&out); err != nil || out.Data == nil {
		return contracts.ProbeResponse{}, sharedErrors.NewDownstreamUnavailableError(contracts.MsgSourceUnreadable)
	}
	return *out.Data, nil
}

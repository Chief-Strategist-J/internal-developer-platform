/*
ALGORITHM & ARCHITECTURE BLUEPRINT: REGIONAL PROBE RUNNER HANDLER (V.3 role 02, BR-REG-02)

 1. Role:
    - Runs one HTTP or TCP check for the platform from the region it is deployed in.
 2. Invariants:
    - The shared secret is compared in constant time; an HTTP target is a plain http or https address without credentials; private addresses are refused unless the operator allows them. Zero inline comments below this header.
*/
package restv1

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"time"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	"internal-developer-platform/src/infra/middleware"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

type ProbeRunner struct {
	Secret     string
	Client     *http.Client
	Dialer     *net.Dialer
	MaxTimeout time.Duration
}

func (p ProbeRunner) probe(ctx context.Context, in contracts.ProbeRequest) bool {
	if in.Type == contracts.CheckTCP {
		conn, err := p.Dialer.DialContext(ctx, "tcp", in.Target)
		if err != nil {
			return false
		}
		return conn.Close() == nil
	}
	if !contracts.ProbeHTTPTarget.MatchString(in.Target) {
		return false
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, in.Target, nil)
	if err != nil {
		return false
	}
	response, err := p.Client.Do(req)
	if err != nil {
		return false
	}
	return response.Body.Close() == nil && response.StatusCode >= http.StatusOK && response.StatusCode < http.StatusMultipleChoices
}

func (p ProbeRunner) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost || r.URL.Path != contracts.ProbeRunnerPath {
		middleware.WriteDomainError(w, r, sharedErrors.NewNotFoundError(contracts.MsgResourceNotFound), http.StatusNotFound)
		return
	}
	if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+p.Secret)) != 1 {
		middleware.WriteDomainError(w, r, sharedErrors.NewUnauthorizedError(contracts.MsgProbeSecret), http.StatusUnauthorized)
		return
	}
	var in contracts.ProbeRequest
	if err := decodeProbe(http.MaxBytesReader(w, r.Body, http.DefaultMaxHeaderBytes), &in); err != nil || in.TimeoutSeconds < 1 || (in.Type != contracts.CheckHTTP && in.Type != contracts.CheckTCP) {
		middleware.WriteDomainError(w, r, sharedErrors.NewValidationError(contracts.MsgProbeRequest), http.StatusBadRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), min(time.Duration(in.TimeoutSeconds)*time.Second, p.MaxTimeout))
	defer cancel()
	start := time.Now()
	success := p.probe(ctx, in)
	middleware.WriteSuccessEnvelope(w, r, http.StatusOK, contracts.ProbeResponse{Success: success, DurationSeconds: time.Since(start).Seconds()})
}

func decodeProbe(body io.Reader, in *contracts.ProbeRequest) error {
	decoder := json.NewDecoder(body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(in); err != nil {
		return err
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		return errors.New(contracts.MsgProbeRequest)
	}
	return nil
}

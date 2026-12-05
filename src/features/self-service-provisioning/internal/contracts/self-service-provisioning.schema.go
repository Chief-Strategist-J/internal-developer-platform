/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SELF-SERVICE PROVISIONING SCHEMA ACL (V.3 role 03)

 1. Role:
    - Strict anti-corruption decoding (DisallowUnknownFields) and envelope serialization.
 2. Invariants:
    - Zero inline comments inside function bodies.
*/
package contracts

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"internal-developer-platform/src/shared/constants"
	appErrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/types"
)

func decodeClosedJSON(body io.Reader, dst interface{}) error {
	dec := json.NewDecoder(body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return fmt.Errorf("unexpected trailing JSON payload")
	}
	return nil
}

func DecodeClusterSpec(body io.Reader) (ClusterSpec, error) {
	var spec ClusterSpec
	err := decodeClosedJSON(body, &spec)
	return spec, err
}

func DecodeWorkloadIdentitySpec(body io.Reader) (WorkloadIdentitySpec, error) {
	var spec WorkloadIdentitySpec
	err := decodeClosedJSON(body, &spec)
	return spec, err
}

func DecodeReconcileLedgerRequest(body io.Reader) (ReconcileLedgerRequest, error) {
	var req ReconcileLedgerRequest
	err := decodeClosedJSON(body, &req)
	return req, err
}

func WriteErrorEnvelope(w http.ResponseWriter, status int, code string, msg string) {
	w.Header().Set(constants.HeaderContentType, "application/problem+json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	appErr := &appErrors.ApplicationError{
		StatusCode:    status,
		CanonicalCode: code,
		Message:       msg,
		Retryable:     status == http.StatusTooManyRequests || status == http.StatusServiceUnavailable,
	}
	_ = json.NewEncoder(w).Encode(appErr.ToProblemDetails("", "", ""))
}

func WriteSuccessEnvelope(w http.ResponseWriter, status int, traceparent string, reqID string, corrID string, startedAt time.Time, data interface{}) error {
	w.Header().Set(constants.HeaderContentType, constants.ContentTypeJSON)
	if traceparent != "" {
		w.Header().Set(constants.HeaderTraceparent, traceparent)
	}
	w.WriteHeader(status)
	return json.NewEncoder(w).Encode(types.ApiResponse{
		Success:    true,
		StatusCode: status,
		Data:       data,
		Meta: types.ResponseMeta{
			RequestID:       reqID,
			CorrelationID:   corrID,
			Timestamp:       time.Now().UTC().Format(time.RFC3339),
			ExecutionTimeMs: time.Since(startedAt).Milliseconds(),
			APIVersion:      "v1",
		},
	})
}

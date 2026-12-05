/*
ALGORITHM & ARCHITECTURE BLUEPRINT: HTTP INGRESS METADATA EXTRACTOR

 1. Role (Layer 1, G-05):
    - Extracts W3C traceparent, correlation, causation, tenant, and idempotency headers from *http.Request.
    - Maps HTTP transport headers into pure shared utils.IngressMetadata without polluting Layer 0 shared/.
 2. Invariants:
    - Zero comments below this header.
*/
package middleware

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"strings"
	"time"

	"go.opentelemetry.io/otel/trace"

	"internal-developer-platform/src/shared/constants"
	"internal-developer-platform/src/shared/utils"
)

func fallbackRequestID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return "req_" + hex.EncodeToString(b)
}

func extractTraceID(r *http.Request) string {
	if r == nil {
		return ""
	}
	sc := trace.SpanFromContext(r.Context()).SpanContext()
	if sc.IsValid() {
		return sc.TraceID().String()
	}
	tp := strings.TrimSpace(r.Header.Get(constants.HeaderTraceparent))
	parts := strings.Split(tp, "-")
	if len(parts) >= 2 && len(parts[1]) == 32 {
		return parts[1]
	}
	return ""
}

func ExtractIngressMetadata(r *http.Request) utils.IngressMetadata {
	idemp := r.Header.Get("Idempotency-Key")
	if idemp == "" {
		idemp = r.Header.Get(constants.HeaderXIdempotencyKey)
	}
	reqID := strings.TrimSpace(r.Header.Get(constants.HeaderXRequestID))
	if reqID == "" {
		reqID = fallbackRequestID()
	}
	return utils.IngressMetadata{
		TraceID:        extractTraceID(r),
		Traceparent:    r.Header.Get(constants.HeaderTraceparent),
		RequestID:      reqID,
		CorrelationID:  r.Header.Get(constants.HeaderXCorrelationID),
		CausationID:    r.Header.Get(constants.HeaderXCausationID),
		TenantID:       r.Header.Get(constants.HeaderXTenantID),
		ClientID:       r.Header.Get(constants.HeaderXClientID),
		UserID:         r.Header.Get(constants.HeaderXUserID),
		IdempotencyKey: idemp,
		APIVersion:     r.Header.Get(constants.HeaderXAPIVersion),
		IfMatch:        r.Header.Get(constants.HeaderIfMatch),
		StartTime:      time.Now(),
	}
}

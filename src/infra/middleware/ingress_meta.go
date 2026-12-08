/*
ALGORITHM & ARCHITECTURE BLUEPRINT: HTTP INGRESS METADATA EXTRACTOR

 1. Role (Layer 1, G-05):
    - Extracts W3C traceparent, traceId, request/correlation/causation IDs, principal headers,
      ETag If-Match, and Idempotency-Key into pure utils.IngressMetadata.
    - Starts a deterministic traceId fallback when traceparent is absent or malformed (AP-20, AP-30).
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

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/trace"

	"internal-developer-platform/src/shared/constants"
	"internal-developer-platform/src/shared/utils"
)

func fallbackHex(numBytes int) string {
	b := make([]byte, numBytes)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func fallbackRequestID() string {
	return "req_" + fallbackHex(8)
}

func isValidTraceHex(s string) bool {
	if len(s) != 32 || s == "00000000000000000000000000000000" {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}

func extractTraceID(r *http.Request) string {
	if r != nil {
		sc := trace.SpanFromContext(r.Context()).SpanContext()
		if sc.IsValid() {
			return sc.TraceID().String()
		}
		tp := strings.TrimSpace(r.Header.Get(constants.HeaderTraceparent))
		parts := strings.Split(tp, "-")
		if len(parts) == 4 && isValidTraceHex(parts[1]) {
			return strings.ToLower(parts[1])
		}
	}
	return fallbackHex(16)
}

func extractHeaderValue(r *http.Request, names ...string) string {
	if r == nil {
		return ""
	}
	for _, name := range names {
		if v := strings.TrimSpace(r.Header.Get(name)); v != "" {
			return v
		}
	}
	return ""
}

func ExtractIngressMetadata(r *http.Request) utils.IngressMetadata {
	idemp := extractHeaderValue(r, "Idempotency-Key", constants.HeaderXIdempotencyKey)
	reqID := extractHeaderValue(r, constants.HeaderXRequestID)
	if reqID == "" {
		reqID = fallbackRequestID()
	}
	corrID := extractHeaderValue(r, constants.HeaderXCorrelationID)
	if corrID == "" {
		corrID = uuid.NewString()
	}
	return utils.IngressMetadata{
		TraceID:        extractTraceID(r),
		Traceparent:    extractHeaderValue(r, constants.HeaderTraceparent),
		RequestID:      reqID,
		CorrelationID:  corrID,
		CausationID:    extractHeaderValue(r, constants.HeaderXCausationID),
		TenantID:       extractHeaderValue(r, constants.HeaderXTenantID),
		ClientID:       extractHeaderValue(r, constants.HeaderXClientID),
		UserID:         extractHeaderValue(r, constants.HeaderXUserID),
		AuditActorID:   extractHeaderValue(r, constants.HeaderXAuditActorID),
		IdempotencyKey: idemp,
		APIVersion:     extractHeaderValue(r, constants.HeaderXAPIVersion),
		IfMatch:        extractHeaderValue(r, constants.HeaderIfMatch),
		Page:           pageMetaFromContext(r.Context()),
		StartTime:      time.Now(),
	}
}

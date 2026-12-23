/*
ALGORITHM & ARCHITECTURE BLUEPRINT: RECORD ONCE AT ORIGIN (OB-30, OB-31, OB-32a, IV.6, OB-37)

 1. Role:
    - RecordOrigin records one exception with stack on the first span that sees an error; later spans only flag it.
    - ErrorKind maps an error to a PortError kind (H-30), validation or denied.
 2. Invariants:
    - The error value handed back to callers is never replaced; the ledger in the context remembers it.
    - Zero inline comments below this header.
*/
package observability

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"sync"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"

	appErrors "internal-developer-platform/src/shared/errors"
)

const (
	attrErrorType   = "error.type"
	attrOriginSpan  = "app.error.origin_span_id"
	attrFingerprint = "app.error.fingerprint"
	kindInternal    = "internal"
)

type ledgerKey struct{}

type ledger struct {
	mu      sync.Mutex
	entries []ledgerEntry
}

type ledgerEntry struct {
	err    error
	spanID string
}

func WithErrorLedger(ctx context.Context) context.Context {
	if _, ok := ctx.Value(ledgerKey{}).(*ledger); ok {
		return ctx
	}
	return context.WithValue(ctx, ledgerKey{}, &ledger{})
}

func originSpanOf(ctx context.Context, err error) string {
	var marked interface{ OriginSpanID() string }
	if errors.As(err, &marked) {
		return marked.OriginSpanID()
	}
	l, ok := ctx.Value(ledgerKey{}).(*ledger)
	if !ok {
		return ""
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, e := range l.entries {
		if errors.Is(err, e.err) {
			return e.spanID
		}
	}
	return ""
}

func remember(ctx context.Context, err error, spanID string) {
	if l, ok := ctx.Value(ledgerKey{}).(*ledger); ok {
		l.mu.Lock()
		defer l.mu.Unlock()
		l.entries = append(l.entries, ledgerEntry{err: err, spanID: spanID})
	}
}

func kindForStatus(status int) string {
	switch status {
	case http.StatusBadRequest:
		return "validation"
	case http.StatusUnauthorized, http.StatusForbidden:
		return "denied"
	case http.StatusNotFound:
		return "not_found"
	case http.StatusConflict, http.StatusPreconditionFailed:
		return "conflict"
	case http.StatusTooManyRequests:
		return "throttled"
	case http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return "unavailable"
	}
	if status >= http.StatusBadRequest && status < http.StatusInternalServerError {
		return "rejected"
	}
	return kindInternal
}

func ErrorKind(err error) string {
	var declared interface{ Kind() string }
	if errors.As(err, &declared) {
		if kind := declared.Kind(); kind != "" && !strings.ContainsAny(kind, "*.") {
			return kind
		}
	}
	var appErr *appErrors.ApplicationError
	if errors.As(err, &appErr) {
		return kindForStatus(appErr.StatusCode)
	}
	return kindInternal
}

func originOf(err error) (stack, function, file string, line int) {
	var stacked interface {
		Origin() (string, string, string, int)
	}
	if errors.As(err, &stacked) {
		return stacked.Origin()
	}
	stack, f := appOrigin()
	return stack, f.Function, RepoRelative(f.File), f.Line
}

func RecordOrigin(ctx context.Context, span trace.Span, err error) string {
	kind := ErrorKind(err)
	span.SetStatus(codes.Error, err.Error())
	if origin := originSpanOf(ctx, err); origin != "" {
		span.SetAttributes(attribute.String(attrErrorType, kind), attribute.String(attrOriginSpan, origin))
		return origin
	}
	stack, function, file, line := originOf(err)
	id := span.SpanContext().SpanID().String()
	span.RecordError(err, trace.WithAttributes(
		attribute.String("exception.stacktrace", stack),
		attribute.String(attrFunction, function),
		attribute.String(attrFile, file),
		attribute.Int(attrLine, line),
	))
	sum := sha256.Sum256([]byte(kind + "|" + function + "|" + strconv.Itoa(line)))
	span.SetAttributes(attribute.String(attrErrorType, kind), attribute.String(attrOriginSpan, id),
		attribute.String(attrFingerprint, hex.EncodeToString(sum[:])))
	remember(ctx, err, id)
	return id
}

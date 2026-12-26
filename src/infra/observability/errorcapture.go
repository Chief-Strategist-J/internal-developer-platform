/*
ALGORITHM & ARCHITECTURE BLUEPRINT: RECORD ONCE AT ORIGIN (OB-30, OB-31, OB-32a, IV.6, OB-37)

 1. Role:
    - RecordOrigin records one exception with stack on the first span that sees an error; later spans only flag it.
    - ErrorKind maps an error to a PortError kind (H-30), validation or denied.
 2. Invariants:
    - The error value handed back to callers is never replaced; the ledger in the context remembers it.
    - A span started with a ledger keeps it until it ends, so RecordError without a context records once too.
    - URL credentials, query strings and fragments never reach a span (Part IX).
    - Zero inline comments below this header.
*/
package observability

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"regexp"
	"runtime"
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

var (
	spanLedgers sync.Map
	urlSecrets  = regexp.MustCompile(`(https?://)(?:[^/\s"@?#]*@)?([^\s"?#]*)(?:[?#][^\s"]*)?`)
)

func redactURLs(text string) string { return urlSecrets.ReplaceAllString(text, "$1$2") }

func trackLedger(ctx context.Context, id trace.SpanID) {
	if l, ok := ctx.Value(ledgerKey{}).(*ledger); ok {
		spanLedgers.Store(id, l)
	}
}

func ledgerContext(span trace.Span) context.Context {
	ctx := context.Background()
	if l, ok := spanLedgers.Load(span.SpanContext().SpanID()); ok {
		return context.WithValue(ctx, ledgerKey{}, l)
	}
	return ctx
}

func recordException(span trace.Span, err error, attrs ...attribute.KeyValue) {
	message := redactURLs(err.Error())
	if message == err.Error() {
		span.RecordError(err, trace.WithAttributes(attrs...))
		return
	}
	attrs = append(attrs, attribute.String("exception.type", fmt.Sprintf("%T", err)), attribute.String("exception.message", message))
	span.AddEvent("exception", trace.WithAttributes(attrs...))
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
	if kind := declaredKind(err); kind != "" {
		if kind != strings.ToUpper(kind) {
			return kind
		}
		spec, _ := appErrors.CatalogProblemSpec(kind)
		return kindForStatus(spec.Status)
	}
	var appErr *appErrors.ApplicationError
	if errors.As(err, &appErr) {
		return kindForStatus(appErr.StatusCode)
	}
	return kindInternal
}

func declaredKind(err error) string {
	for ; err != nil; err = errors.Unwrap(err) {
		kind := ""
		if declared, ok := err.(interface{ Kind() string }); ok {
			kind = declared.Kind()
		} else if v := reflect.Indirect(reflect.ValueOf(err)); v.Kind() == reflect.Struct {
			if f := v.FieldByName("Kind"); f.IsValid() && f.Kind() == reflect.String {
				kind = f.String()
			}
		}
		if kind != "" && !strings.ContainsAny(kind, "*.") {
			return kind
		}
		if joined, ok := err.(interface{ Unwrap() []error }); ok {
			for _, member := range joined.Unwrap() {
				if found := declaredKind(member); found != "" {
					return found
				}
			}
		}
	}
	return ""
}

func constructedAt(err error) (string, runtime.Frame, bool) {
	var appErr *appErrors.ApplicationError
	if !errors.As(err, &appErr) || len(appErr.Callers()) == 0 {
		return "", runtime.Frame{}, false
	}
	frames := runtime.CallersFrames(appErr.Callers())
	var b strings.Builder
	var top runtime.Frame
	for {
		f, more := frames.Next()
		if top.Function == "" {
			top = f
		}
		fmt.Fprintf(&b, "%s\n\t%s:%d\n", f.Function, RepoRelative(f.File), f.Line)
		if !more {
			break
		}
	}
	return b.String(), top, !strings.HasSuffix(top.Function, ".init")
}

func originOf(err error) (stack, function, file string, line int) {
	var stacked interface {
		Origin() (string, string, string, int)
	}
	if errors.As(err, &stacked) {
		return stacked.Origin()
	}
	if stack, f, ok := constructedAt(err); ok {
		return stack, f.Function, RepoRelative(f.File), f.Line
	}
	stack, f := appOrigin()
	return stack, f.Function, RepoRelative(f.File), f.Line
}

func RecordOrigin(ctx context.Context, span trace.Span, err error) string {
	kind := ErrorKind(err)
	span.SetStatus(codes.Error, redactURLs(err.Error()))
	if origin := originSpanOf(ctx, err); origin != "" {
		span.SetAttributes(attribute.String(attrErrorType, kind), attribute.String(attrOriginSpan, origin))
		return origin
	}
	stack, function, file, line := originOf(err)
	id := span.SpanContext().SpanID().String()
	recordException(span, err,
		attribute.String("exception.stacktrace", stack),
		attribute.String(attrFunction, function),
		attribute.String(attrFile, file),
		attribute.Int(attrLine, line),
	)
	sum := sha256.Sum256([]byte(kind + "|" + function + "|" + strconv.Itoa(line)))
	span.SetAttributes(attribute.String(attrErrorType, kind), attribute.String(attrOriginSpan, id),
		attribute.String(attrFingerprint, hex.EncodeToString(sum[:])))
	remember(ctx, err, id)
	return id
}

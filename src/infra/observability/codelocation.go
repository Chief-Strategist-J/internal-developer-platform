/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CODE LOCATION AND BUILD IDENTITY (OB-20, OB-21, III.1)

 1. Role:
    - CodeLocationProcessor stamps code.* on every span that was started without it, whoever started it.
    - SetBuildInfo holds service.version and app.build.revision for the resource and the logs.
 2. Invariants:
    - The location is the first application frame outside the instrumentation packages.
    - A span with no application frame on its stack keeps no location; none is invented.
    - Zero inline comments below this header.
*/
package observability

import (
	"context"
	"fmt"
	"runtime"
	"strings"

	"go.opentelemetry.io/otel/attribute"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

const (
	modulePrefix  = "internal-developer-platform/"
	mainPrefix    = "main."
	libraryPrefix = modulePrefix + "src/infra/observability"
	attrFunction  = "code.function.name"
	attrFile      = "code.file.path"
	attrLine      = "code.line.number"
	maxFrames     = 64
)

var serviceVersion, buildRevision string

func SetBuildInfo(version, revision string) {
	serviceVersion, buildRevision = version, revision
}

func RepoRelative(file string) string {
	if idx := strings.LastIndex(file, modulePrefix); idx >= 0 {
		return file[idx+len(modulePrefix):]
	}
	return file[strings.LastIndex(file, "/")+1:]
}

func isAppFrame(f runtime.Frame) bool {
	if !strings.HasPrefix(f.Function, modulePrefix) && !strings.HasPrefix(f.Function, mainPrefix) {
		return false
	}
	library := strings.HasPrefix(f.Function, libraryPrefix+".") || strings.HasPrefix(f.Function, libraryPrefix+"/instrument.")
	return !library || strings.HasSuffix(f.File, "_test.go")
}

func appOrigin() (string, runtime.Frame) {
	pcs := make([]uintptr, maxFrames)
	frames := runtime.CallersFrames(pcs[:runtime.Callers(2, pcs)])
	var b strings.Builder
	var origin runtime.Frame
	for {
		f, more := frames.Next()
		fmt.Fprintf(&b, "%s\n\t%s:%d\n", f.Function, RepoRelative(f.File), f.Line)
		if f.Function == "runtime.gopanic" {
			origin = runtime.Frame{}
		} else if origin.Function == "" && isAppFrame(f) {
			origin = f
		}
		if !more {
			return b.String(), origin
		}
	}
}

func locationAttrs() []attribute.KeyValue {
	_, f := appOrigin()
	if f.Function == "" {
		return nil
	}
	return []attribute.KeyValue{
		attribute.String(attrFunction, f.Function),
		attribute.String(attrFile, RepoRelative(f.File)),
		attribute.Int(attrLine, f.Line),
	}
}

type CodeLocationProcessor struct{}

func (CodeLocationProcessor) OnStart(parent context.Context, s sdktrace.ReadWriteSpan) {
	trackLedger(parent, s.SpanContext().SpanID())
	if tenant := ExtractTenantID(parent); tenant != "" {
		s.SetAttributes(attribute.String("tenant.id", tenant))
	}
	for _, kv := range s.Attributes() {
		if kv.Key == attrFunction {
			return
		}
	}
	s.SetAttributes(locationAttrs()...)
}

func (CodeLocationProcessor) OnEnd(s sdktrace.ReadOnlySpan) {
	spanLedgers.Delete(s.SpanContext().SpanID())
}
func (CodeLocationProcessor) Shutdown(context.Context) error   { return nil }
func (CodeLocationProcessor) ForceFlush(context.Context) error { return nil }

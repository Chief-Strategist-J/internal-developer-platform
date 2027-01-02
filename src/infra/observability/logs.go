/*
ALGORITHM & ARCHITECTURE BLUEPRINT: OTLP LOG EXPORT

 1. Role:
    - Sends every canonical log entry to the OTLP endpoint traces use, when the standard OTEL_LOGS_EXPORTER=otlp is set.
 2. Invariants:
    - Off by default: in the cluster the collector already reads stdout, and exporting too would store every line twice.
    - Until InitTracer turns it on the global provider discards records. Zero inline comments below this header.
*/
package observability

import (
	"context"
	"fmt"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploghttp"
	otellog "go.opentelemetry.io/otel/log"
	"go.opentelemetry.io/otel/log/global"
	sdklog "go.opentelemetry.io/otel/sdk/log"
	"go.opentelemetry.io/otel/sdk/resource"
)

const (
	logsExporterOTLP  = "otlp"
	logScopeName      = "internal-developer-platform"
	otlpExportTimeout = 2 * time.Second
)

var logsExporter string

func SetLogsExporter(name string) { logsExporter = name }

var logSeverities = map[LogLevel]otellog.Severity{
	LogLevelDebug: otellog.SeverityDebug,
	LogLevelInfo:  otellog.SeverityInfo,
	LogLevelWarn:  otellog.SeverityWarn,
	LogLevelError: otellog.SeverityError,
}

func initLogExport(ctx context.Context, res *resource.Resource, otlpEndpoint ...string) (func(context.Context) error, error) {
	if logsExporter != logsExporterOTLP {
		return func(context.Context) error { return nil }, nil
	}
	exporter, err := otlploghttp.New(ctx,
		otlploghttp.WithEndpoint(otlpHost(otlpEndpoint...)),
		otlploghttp.WithInsecure(),
		otlploghttp.WithTimeout(otlpExportTimeout),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create otlp log exporter: %w", err)
	}
	provider := sdklog.NewLoggerProvider(sdklog.WithProcessor(sdklog.NewBatchProcessor(exporter)), sdklog.WithResource(res))
	global.SetLoggerProvider(provider)
	return provider.Shutdown, nil
}

func exportLogRecord(ctx context.Context, level LogLevel, msg string, fields []Field) {
	var record otellog.Record
	record.SetTimestamp(time.Now())
	record.SetSeverity(logSeverities[level])
	record.SetSeverityText(string(level))
	record.SetBody(attribute.StringValue(msg))
	for _, f := range fields {
		record.AddAttributes(attribute.String(f.Key, fmt.Sprint(f.Value)))
	}
	global.GetLoggerProvider().Logger(logScopeName).Emit(ctx, record)
}

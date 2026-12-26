// Starts portal tracing. The collector address comes from OTEL_EXPORTER_OTLP_ENDPOINT.
import { SpanStatusCode, trace } from "@opentelemetry/api";
import { registerOTel } from "@vercel/otel";
import { version } from "../package.json";

export function register(): void {
  const revision = process.env["APP_BUILD_REVISION"];
  const backend = process.env["BACKEND_URL"];
  registerOTel({
    serviceName: "developer-portal",
    ...(backend ? { instrumentationConfig: { fetch: { propagateContextUrls: [backend] } } } : {}),
    attributes: { "service.version": version, ...(revision ? { "app.build.revision": revision } : {}) }
  });
}

// Next calls this for every uncaught server error: render, route handler, server action and middleware.
export function onRequestError(error: unknown, _request: unknown, context: { routePath: string }): void {
  const active = trace.getActiveSpan();
  const span = active ?? trace.getTracer("developer-portal").startSpan("portal.request.error");
  span.recordException(error instanceof Error ? error : String(error));
  span.setStatus({ code: SpanStatusCode.ERROR });
  span.setAttribute("http.route", context.routePath);
  if (!active) span.end();
}

// Starts portal tracing. The collector address comes from OTEL_EXPORTER_OTLP_ENDPOINT.
import { registerOTel } from "@vercel/otel";

export function register(): void {
  registerOTel({ serviceName: "developer-portal" });
}

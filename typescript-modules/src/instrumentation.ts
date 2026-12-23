// Starts portal tracing. The collector address comes from OTEL_EXPORTER_OTLP_ENDPOINT.
import { registerOTel } from "@vercel/otel";
import { version } from "../package.json";

export function register(): void {
  const revision = process.env["APP_BUILD_REVISION"];
  registerOTel({
    serviceName: "developer-portal",
    attributes: { "service.version": version, ...(revision ? { "app.build.revision": revision } : {}) }
  });
}

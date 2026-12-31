import test from "node:test";
import assert from "node:assert/strict";
import {
  buildCheckResultsPath,
  buildDependencyImpactPath,
  buildEvidencePath,
  buildFeedbackPath,
  buildRecheckPath,
  validateHealthCheckSpec,
  validateInvestigationSpec
} from "../models/health-diagnostics.model";
import { patchHealthCheck, recheckInvestigation, submitInvestigationFeedback } from "../adapter/health-diagnostics.adapter";

type Recorded = { url: string; init: RequestInit | undefined };

function mockFetch(recorder: Recorded[], status = 200): typeof fetch {
  return async (input, init) => {
    recorder.push({ url: String(input), init });
    return new Response(JSON.stringify({ data: { id: "x" } }), { status });
  };
}

test("health and diagnostics paths encode identifiers cleanly", () => {
  assert.equal(buildCheckResultsPath("chk/1"), "/api/v1/health-monitoring/checks/chk%2F1/results");
  assert.equal(buildEvidencePath("inv 1"), "/api/v1/diagnostics/investigations/inv%201/evidence");
  assert.equal(buildFeedbackPath("inv-1"), "/api/v1/diagnostics/investigations/inv-1/feedback");
  assert.equal(buildRecheckPath("inv-1"), "/api/v1/diagnostics/investigations/inv-1/recheck");
  assert.equal(buildDependencyImpactPath("dep/a"), "/api/v1/diagnostics/dependencies/dep%2Fa/impact");
});

test("health check and investigation validators enforce required fields and bounds", () => {
  assert.equal(
    validateHealthCheckSpec({
      name: "api",
      type: "http",
      target: "https://example.com",
      module: "http_2xx",
      serviceName: "api",
      serverId: "s1",
      periodSeconds: 0,
      timeoutSeconds: 1,
      failureThreshold: 3,
      successThreshold: 1
    }),
    "Period and timeout must be positive."
  );
  assert.equal(
    validateInvestigationSpec({ serviceName: "", serverId: "", from: "2026-01-01T00:00:00Z", to: "2026-01-01T01:00:00Z" }),
    "Provide a service name or server ID."
  );
  assert.equal(
    validateInvestigationSpec({ serviceName: "api", serverId: "", from: "2026-01-01T02:00:00Z", to: "2026-01-01T01:00:00Z" }),
    "To must be after From."
  );
  assert.equal(
    validateInvestigationSpec({ serviceName: "api", serverId: "", from: "2026-01-01T01:00:00Z", to: "2026-01-01T02:00:00Z" }),
    null
  );
});

test("health and diagnostics adapter sends numeric If-Match and Idempotency-Key", async () => {
  const calls: Recorded[] = [];
  await patchHealthCheck("http://api", "tok", "chk-1", 7, { target: "https://new" }, mockFetch(calls));
  await submitInvestigationFeedback("http://api", "tok", "inv-1", { helpful: true, comment: "good" }, mockFetch(calls));
  await recheckInvestigation("http://api", "tok", "inv-1", mockFetch(calls, 202));

  assert.equal(calls[0]?.init?.method, "PATCH");
  assert.equal((calls[0]?.init?.headers as Record<string, string>)["If-Match"], '"7"');
  assert.ok((calls[0]?.init?.headers as Record<string, string>)["Idempotency-Key"]);
  assert.equal(calls[1]?.init?.method, "POST");
  assert.ok((calls[1]?.init?.headers as Record<string, string>)["Idempotency-Key"]);
  assert.equal(calls[2]?.init?.method, "POST");
  assert.ok((calls[2]?.init?.headers as Record<string, string>)["Idempotency-Key"]);
});

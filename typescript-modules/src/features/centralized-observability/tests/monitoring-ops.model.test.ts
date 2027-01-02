import test from "node:test";
import assert from "node:assert/strict";
import {
  buildCloudPath,
  buildCloudQuery,
  buildMetricNameQueryBody,
  buildMetricWindowQuery,
  validateRetentionRequest,
  validateSilenceRequest
} from "../models/monitoring-ops.model";
import { acknowledgeAlert, getCloudData, patchDataRetention, silenceAlert } from "../adapter/monitoring-ops.adapter";

type Recorded = { url: string; init: RequestInit | undefined };

function mockFetch(recorder: Recorded[], status = 200, body: unknown = { data: {} }): typeof fetch {
  return async (input, init) => {
    recorder.push({ url: String(input), init });
    return new Response(JSON.stringify(body), { status });
  };
}

test("cloud query builder preserves repeatable dimension parameters", () => {
  const qs = buildCloudQuery({
    region: "us-east-1",
    namespace: "AWS/EC2",
    dimensions: ["InstanceId=i-1", "Env=prod", "  "],
    stepSeconds: 60
  });
  assert.deepEqual(qs.getAll("dimension"), ["InstanceId=i-1", "Env=prod"]);
  assert.equal(qs.get("region"), "us-east-1");
  assert.equal(qs.get("stepSeconds"), "60");
  assert.equal(buildCloudPath("conn/1", "metrics"), "/api/v1/monitoring/cloud/conn%2F1/metrics");
  assert.equal(buildMetricWindowQuery({ from: "2026-01-01T00:00:00Z", stepSeconds: 0 }).toString(), "from=2026-01-01T00%3A00%3A00Z");
});

test("monitoring-ops validators and query body normalizer", () => {
  assert.deepEqual(buildMetricNameQueryBody({ metric: " up ", from: "", to: "2026-01-01T00:00:00Z" }), {
    metric: "up",
    from: null,
    to: "2026-01-01T00:00:00Z",
    stepSeconds: 0
  });
  assert.equal(validateSilenceRequest({ endsAt: "not-a-date", comment: "" }), "End timestamp must be valid RFC3339.");
  assert.equal(validateSilenceRequest({ endsAt: "2026-12-31T23:59:59Z", comment: "maint" }), null);
  assert.equal(validateRetentionRequest({ store: "prometheus", componentId: "", retentionTime: "30d" }), "Store, component ID, and retention time are required.");
  assert.equal(validateRetentionRequest({ store: "prometheus", componentId: "c1", retentionTime: "30d" }), null);
});

test("monitoring-ops adapter sends Idempotency-Key on acknowledge, silence, and retention PATCH", async () => {
  const calls: Recorded[] = [];
  await acknowledgeAlert("http://api", "tok", "a/1", { comment: "on it" }, mockFetch(calls));
  await silenceAlert("http://api", "tok", "a/1", { endsAt: "2026-12-31T23:59:59Z", comment: "maint" }, mockFetch(calls, 201));
  await patchDataRetention("http://api", "tok", { store: "prometheus", componentId: "c1", retentionTime: "14d" }, mockFetch(calls, 202));
  await getCloudData("http://api", "tok", "aws-1", "metrics", { dimensions: ["A=1", "B=2"] }, mockFetch(calls));

  assert.equal(calls[0]?.url, "http://api/api/v1/monitoring/alerts/a%2F1/acknowledge");
  assert.ok((calls[0]?.init?.headers as Record<string, string>)["Idempotency-Key"]);
  assert.equal(calls[1]?.url, "http://api/api/v1/monitoring/alerts/a%2F1/silence");
  assert.ok((calls[1]?.init?.headers as Record<string, string>)["Idempotency-Key"]);
  assert.equal(calls[2]?.init?.method, "PATCH");
  assert.ok((calls[2]?.init?.headers as Record<string, string>)["Idempotency-Key"]);
  assert.equal(calls[3]?.url, "http://api/api/v1/monitoring/cloud/aws-1/metrics?dimension=A%3D1&dimension=B%3D2");
});

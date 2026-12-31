import test from "node:test";
import assert from "node:assert/strict";
import {
  buildLogFieldsQuery,
  buildLogSourcePatchBody,
  buildLogSourcePath,
  buildMetricTargetPath,
  buildTraceSearchQuery,
  drainSseBuffer,
  parseLogLineEvent,
  validateLogSourceSpec
} from "../models/signals.model";
import { deleteLogSource, getMetricTarget, patchLogSource, tailLogs } from "../adapter/signals.adapter";

type Recorded = { url: string; init: RequestInit | undefined };

function mockFetch(recorder: Recorded[], response: Response): typeof fetch {
  return async (input, init) => {
    recorder.push({ url: String(input), init });
    return response;
  };
}

test("signals query builders emit only declared non-empty params", () => {
  assert.equal(
    buildLogFieldsQuery({ query: '{app="web"}', start: "1", end: "", limit: 20 }).toString(),
    "query=%7Bapp%3D%22web%22%7D&start=1&limit=20"
  );
  assert.equal(
    buildTraceSearchQuery({ q: "{status=error}", tags: "env=prod", minDuration: "100ms" }).toString(),
    "q=%7Bstatus%3Derror%7D&tags=env%3Dprod&minDuration=100ms"
  );
  assert.equal(buildLogSourcePath("src/1"), "/api/v1/observability/logs/sources/src%2F1");
  assert.equal(buildMetricTargetPath("node/10.0.0.1:9100"), "/api/v1/observability/metrics/targets/node%2F10.0.0.1%3A9100");
});

test("log source validation and patch builder strip untouched fields", () => {
  assert.equal(validateLogSourceSpec({ name: "", serverId: "", type: "file", path: "/var/log/a", selector: "", enabled: true }), "Name is required.");
  assert.equal(validateLogSourceSpec({ name: "app", serverId: "", type: "file", path: "", selector: "", enabled: true }), "Provide a log path or selector.");
  assert.equal(validateLogSourceSpec({ name: "app", serverId: "", type: "file", path: "/var/log/a", selector: "", enabled: true }), null);
  assert.deepEqual(buildLogSourcePatchBody({ name: " renamed ", enabled: false }), { name: "renamed", enabled: false });
});

test("SSE buffer drains line events and keeps trailing partial chunk", () => {
  const first = drainSseBuffer('event: line\ndata: {"timestamp":"2026-12-31T00:00:00Z","line":"hi","labels":{}}\n\nevent: line\ndata: {"part":');
  assert.equal(first.events.length, 1);
  assert.equal(first.events[0]?.event, "line");
  assert.equal(parseLogLineEvent(first.events[0]!.data)?.line, "hi");
  assert.equal(first.rest, 'event: line\ndata: {"part":');
  assert.equal(parseLogLineEvent("not-json"), null);
});

test("signals adapter sends If-Match version and Idempotency-Key on log source mutations", async () => {
  const calls: Recorded[] = [];
  await patchLogSource("http://api", "tok", "ls-1", 4, { enabled: false }, mockFetch(calls, new Response(JSON.stringify({ data: { id: "ls-1" } }), { status: 200 })));
  await deleteLogSource("http://api", "tok", "ls-1", 4, mockFetch(calls, new Response(null, { status: 204 })));
  await getMetricTarget("http://api", "tok", "prom/a:9090", mockFetch(calls, new Response(JSON.stringify({ data: { job: "prom", instance: "a:9090", health: "up", lastScrape: "" } }), { status: 200 })));

  assert.equal(calls[0]?.init?.method, "PATCH");
  assert.equal((calls[0]?.init?.headers as Record<string, string>)["If-Match"], '"4"');
  assert.ok((calls[0]?.init?.headers as Record<string, string>)["Idempotency-Key"]);
  assert.equal(calls[1]?.init?.method, "DELETE");
  assert.equal((calls[1]?.init?.headers as Record<string, string>)["If-Match"], '"4"');
  assert.ok((calls[1]?.init?.headers as Record<string, string>)["Idempotency-Key"]);
  assert.equal(calls[2]?.url, "http://api/api/v1/observability/metrics/targets/prom%2Fa%3A9090");
});

test("tailLogs parses SSE stream chunks with AbortSignal", async () => {
  const encoder = new TextEncoder();
  const stream = new ReadableStream<Uint8Array>({
    start(controller) {
      controller.enqueue(encoder.encode('event: line\ndata: {"timestamp":"2026-12-31T00:00:00Z","line":"alpha","labels":{"app":"x"}}\n\n'));
      controller.close();
    }
  });
  const seen: string[] = [];
  await tailLogs(
    "http://api",
    "tok",
    '{app="x"}',
    { onLine: (e) => seen.push(e.line) },
    undefined,
    async () => new Response(stream, { status: 200, headers: { "Content-Type": "text/event-stream" } })
  );
  assert.deepEqual(seen, ["alpha"]);
});

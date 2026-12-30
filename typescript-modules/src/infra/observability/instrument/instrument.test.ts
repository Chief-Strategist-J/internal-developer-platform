import test from "node:test";
import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import { createServer, type IncomingMessage, type ServerResponse } from "node:http";

import {
  ATTRS,
  DEFAULTS,
  buildCanonicalLogEntry,
  captureCodeLocation,
  codeLocationAttributes,
  computeFingerprint,
  configureLogger,
  depthAtLeast,
  extractLocationFromStack,
  formatTraceparent,
  fromExternal,
  getGlobalDepth,
  getRecordedOriginSpanId,
  isTelemetryRelayPath,
  isValidSpanId,
  isValidTraceId,
  kindForHttpStatus,
  logLevelForErrorKind,
  markErrorRecorded,
  newError,
  normalizeRouteTemplate,
  parseDebugTracestate,
  parseStackFrame,
  parseTraceparent,
  redactAttributes,
  redactOtlpJsonValue,
  redactSnapshotFields,
  redactString,
  redactUrls,
  resetLoggerTransport,
  sanitizeHeaderMap,
  setGlobalDepth,
  sha256Hex,
  toRepoRelativePath,
  type CanonicalLogEntry,
} from "./index";
import {
  flushBrowserTelemetry,
  getLastTraceId,
  initBrowserTelemetry,
  shutdownBrowserTelemetryForTests,
  span as browserSpan,
  tracedFetch,
} from "./browser";

test("OB-20/OB-21: code location uses current semantic keys and repo-relative paths", () => {
  const loc = captureCodeLocation(0);
  assert.ok(loc, "expected code location to be captured");
  assert.ok(loc.file && !loc.file.startsWith("/"), `expected repo-relative path, got ${loc.file}`);
  assert.ok(loc.file?.includes("instrument.test.ts"), `expected test file path, got ${loc.file}`);
  assert.ok(typeof loc.line === "number" && loc.line > 0, "expected positive line number");

  const attrs = codeLocationAttributes(loc);
  assert.equal(typeof attrs[ATTRS.CODE_FUNCTION_NAME], "string");
  assert.equal(typeof attrs[ATTRS.CODE_FILE_PATH], "string");
  assert.equal(typeof attrs[ATTRS.CODE_LINE_NUMBER], "number");

  for (const deprecated of ["code.function", "code.filepath", "code.lineno", "code.namespace"]) {
    assert.equal(deprecated in attrs, false, `deprecated key ${deprecated} must never be emitted`);
  }

  assert.equal(
    toRepoRelativePath("/home/build/repo/internal-developer-platform/src/features/catalog/service.ts"),
    "src/features/catalog/service.ts",
  );
  assert.equal(
    toRepoRelativePath("webpack-internal:///(app-pages-browser)/./src/app/page.tsx?v=123"),
    "src/app/page.tsx",
  );

  const smFrame = parseStackFrame("loadServices@https://portal.example.com/typescript-modules/src/features/catalog/page.tsx:42:9");
  assert.deepEqual(smFrame, {
    functionName: "loadServices",
    filePath: "typescript-modules/src/features/catalog/page.tsx",
    lineNumber: 42,
  });

  const v8NoFn = parseStackFrame("    at /srv/app/internal-developer-platform/src/api/handler.ts:88:12");
  assert.deepEqual(v8NoFn, {
    functionName: "<anonymous>",
    filePath: "src/api/handler.ts",
    lineNumber: 88,
  });

  const extracted = extractLocationFromStack(
    [
      "Error: boom",
      "    at internal (/repo/internal-developer-platform/typescript-modules/src/infra/observability/instrument/errors.ts:10:5)",
      "    at createCatalog (/repo/internal-developer-platform/typescript-modules/src/features/catalog/handler.ts:55:9)",
    ].join("\n"),
    0,
  );
  assert.deepEqual(extracted, {
    function: "createCatalog",
    file: "typescript-modules/src/features/catalog/handler.ts",
    line: 55,
  });
});

test("OB-30..OB-37: OriginError preserves cause, records once at origin, and matches Go SHA-256 fingerprint", () => {
  assert.equal(
    sha256Hex("abc"),
    "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad",
  );

  const expectedGoParity = createHash("sha256").update("unavailable|loadCatalog|77", "utf8").digest("hex");
  assert.equal(computeFingerprint("unavailable", "loadCatalog", 77), expectedGoParity);

  const rootCause = new TypeError("socket hang up");
  const originErr = newError("unavailable", "backend unreachable at https://user:pass@api.local/v1?token=abc", rootCause);
  assert.equal(originErr.errorKind, "unavailable");
  assert.equal(originErr.cause, rootCause);
  assert.equal(originErr.message.includes("user:pass"), false, "userinfo must be stripped from error message");
  assert.equal(originErr.message.includes("token=abc"), false, "query string must be stripped from error message");
  assert.match(originErr.fingerprint, /^[0-9a-f]{64}$/);

  const wrappedAgain = fromExternal(originErr, "internal", "outer wrapper");
  assert.equal(wrappedAgain, originErr, "fromExternal must not overwrite an existing OriginError");

  const firstSpanId = markErrorRecorded(originErr, "1111111111111111");
  const secondSpanId = markErrorRecorded(originErr, "2222222222222222");
  assert.equal(firstSpanId, "1111111111111111");
  assert.equal(secondSpanId, "1111111111111111", "origin span id must remain immutable across ancestors");
  assert.equal(getRecordedOriginSpanId(originErr), "1111111111111111");

  const external = fromExternal(new Error("raw failure"), "internal");
  assert.equal(external.cause instanceof Error, true);
  assert.equal(kindForHttpStatus(400), "validation");
  assert.equal(kindForHttpStatus(401), "denied");
  assert.equal(kindForHttpStatus(404), "not_found");
  assert.equal(kindForHttpStatus(409), "conflict");
  assert.equal(kindForHttpStatus(429), "throttled");
  assert.equal(kindForHttpStatus(503), "unavailable");
  assert.equal(logLevelForErrorKind("validation"), "WARN");
  assert.equal(logLevelForErrorKind("internal"), "ERROR");
});

test("OB-80: redaction removes secrets, JWTs, bearers, cookies, URL secrets, personal/secret classes", () => {
  const sampleJwt = "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJzdWIiOiIxMjM0NTY3ODkwIn0.dozjgNryP4J3jVmNHl0w5N_XgL0n3I9PlFUP0THsR8U";
  const redacted = redactString(
    `Bearer supersecrettoken123 jwt=${sampleJwt} gh=ghp_1234567890abcdefghij12345 aws=AKIAIOSFODNN7EXAMPLE https://alice:secret@example.com/items?api_key=xyz#frag`,
  );
  assert.equal(redacted.value.includes("supersecrettoken123"), false);
  assert.equal(redacted.value.includes(sampleJwt), false);
  assert.equal(redacted.value.includes("ghp_1234567890abcdefghij12345"), false);
  assert.equal(redacted.value.includes("AKIAIOSFODNN7EXAMPLE"), false);
  assert.equal(redacted.value.includes("alice:secret"), false);
  assert.equal(redacted.value.includes("api_key=xyz"), false);
  assert.equal(redacted.value.includes("#frag"), false);
  assert.equal(redacted.value.split(/\s+/).some((part) => part === "https://example.com/items"), true);

  assert.equal(
    redactUrls("failed calling https://u:p@backend.internal:8080/api/v1/x?token=secret#hash"),
    "failed calling https://backend.internal:8080/api/v1/x",
  );

  const safeHeaders = sanitizeHeaderMap({
    Authorization: "Bearer abc",
    Cookie: "sid=123",
    "X-API-Key": "secret",
    "Traceparent": "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01",
    "Content-Type": "application/json",
  });
  assert.equal("authorization" in safeHeaders, false);
  assert.equal("cookie" in safeHeaders, false);
  assert.equal("x-api-key" in safeHeaders, false);
  assert.equal(safeHeaders["content-type"], "application/json");
  assert.equal(safeHeaders["traceparent"], "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01");

  const attrs = redactAttributes({
    password: "pw",
    api_key: "k",
    safe: "hello",
  });
  assert.equal(attrs["password"], "[REDACTED]");
  assert.equal(attrs["api_key"], "[REDACTED]");
  assert.equal(attrs["safe"], "hello");

  const snapshotAttrs = redactSnapshotFields(
    [
      { key: "email", value: "alice@example.com", dataClass: "personal" },
      { key: "token", value: "secret-val", dataClass: "secret" },
      { key: "longNote", value: "x".repeat(300), dataClass: "public" },
    ],
    256,
  );
  assert.equal(snapshotAttrs["email"], "[REDACTED_PERSONAL]");
  assert.equal("token" in snapshotAttrs, false);
  assert.equal(snapshotAttrs[ATTRS.SNAPSHOT_TRUNCATED], true);

  const otlp = redactOtlpJsonValue({
    resourceSpans: [
      {
        scopeSpans: [
          {
            spans: [
              {
                attributes: [
                  { key: "authorization", value: { stringValue: "Bearer abcdef" } },
                  { key: "url", value: { stringValue: "https://u:p@host/p?secret=1" } },
                ],
              },
            ],
          },
        ],
      },
    ],
  }) as {
    resourceSpans: Array<{ scopeSpans: Array<{ spans: Array<{ attributes: Array<{ key: string; value: { stringValue: string } }> }> }> }>;
  };
  const otlpAttrs = otlp.resourceSpans[0]?.scopeSpans[0]?.spans[0]?.attributes ?? [];
  assert.equal(otlpAttrs[0]?.value.stringValue, "[REDACTED]");
  assert.equal(otlpAttrs[1]?.value.stringValue, "https://host/p");
});

test("W3C Trace Context parsing, formatting, and route normalization", () => {
  const valid = "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01";
  const parsed = parseTraceparent(valid);
  assert.deepEqual(parsed, {
    version: "00",
    traceId: "4bf92f3577b34da6a3ce929d0e0e4736",
    spanId: "00f067aa0ba902b7",
    traceFlags: 1,
    sampled: true,
  });

  assert.equal(formatTraceparent("4bf92f3577b34da6a3ce929d0e0e4736", "00f067aa0ba902b7", 1), valid);
  assert.equal(parseTraceparent("00-00000000000000000000000000000000-00f067aa0ba902b7-01"), null);
  assert.equal(parseTraceparent("ff-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"), null);
  assert.equal(isValidTraceId("00000000000000000000000000000000"), false);
  assert.equal(isValidSpanId("0000000000000000"), false);

  assert.equal(
    normalizeRouteTemplate("https://portal.example.com/api/v1/services/550e8400-e29b-41d4-a716-446655440000/runs/12345?verbose=true#top"),
    "/api/v1/services/:id/runs/:id",
  );
  assert.equal(isTelemetryRelayPath("/telemetry/v1/traces"), true);
  assert.equal(isTelemetryRelayPath("http://localhost:7007/telemetry/v1/logs?batch=1"), true);
  assert.equal(isTelemetryRelayPath("/api/v1/telemetry/status"), false);
});

test("OB-60: canonical log entry matches Go JSON schema", () => {
  const entry = buildCanonicalLogEntry("ERROR", "catalog fetch failed", {
    service: "developer-portal-web",
    serviceVersion: "0.1.0",
    buildRevision: "abc1234",
    tenantId: "tenant-1",
    traceId: "4bf92f3577b34da6a3ce929d0e0e4736",
    spanId: "00f067aa0ba902b7",
    code: { function: "fetchCatalog", file: "src/features/catalog/api.ts", line: 27 },
    error: { type: "unavailable", fingerprint: "deadbeef", origin_span_id: "00f067aa0ba902b7" },
    attributes: { password: "secret", status_code: 503 },
  });

  assert.equal(typeof entry.timestamp, "string");
  assert.equal(entry.level, "ERROR");
  assert.equal(entry.service, "developer-portal-web");
  assert.equal(entry.service_version, "0.1.0");
  assert.equal(entry.build_revision, "abc1234");
  assert.equal(entry.tenant_id, "tenant-1");
  assert.equal(entry.trace_id, "4bf92f3577b34da6a3ce929d0e0e4736");
  assert.equal(entry.span_id, "00f067aa0ba902b7");
  assert.deepEqual(entry.code, { function: "fetchCatalog", file: "src/features/catalog/api.ts", line: 27 });
  assert.deepEqual(entry.error, { type: "unavailable", fingerprint: "deadbeef", origin_span_id: "00f067aa0ba902b7" });
  assert.equal(entry.attributes?.["password"], "[REDACTED]");
  assert.equal(entry.attributes?.["status_code"], 503);
});

test("OB-01..OB-05: depth defaults to D3 and gates tracestate overrides on authorization", () => {
  assert.equal(DEFAULTS.DEBUG_DEPTH, "D3");
  assert.equal(getGlobalDepth(), "D3");
  assert.equal(depthAtLeast("D3", "D2"), true);
  assert.equal(depthAtLeast("D1", "D2"), false);

  assert.equal(parseDebugTracestate("vendor=x,obs_debug=D2", false), undefined);
  assert.equal(parseDebugTracestate("vendor=x,obs_debug=D2", true), "D2");
  assert.equal(parseDebugTracestate("obs-debug=D0", true), "D0");

  setGlobalDepth("D1");
  assert.equal(getGlobalDepth(), "D1");
  setGlobalDepth("D3");
});

test("IF-03: tracedFetch injects traceparent, reads X-Trace-Id/X-Span-Id, logs 4xx/5xx, and skips relay paths against real HTTP server", async () => {
  shutdownBrowserTelemetryForTests();
  const capturedRequests: Array<{ url: string; method: string; traceparent: string | null; body: string }> = [];
  const capturedLogs: CanonicalLogEntry[] = [];

  const backendTraceId = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa";
  const backendSpanId = "bbbbbbbbbbbbbbbb";

  const readBody = (req: IncomingMessage): Promise<string> =>
    new Promise((resolve, reject) => {
      const chunks: Buffer[] = [];
      req.on("data", (chunk: Buffer) => chunks.push(chunk));
      req.on("end", () => resolve(Buffer.concat(chunks).toString("utf8")));
      req.on("error", reject);
    });

  const server = createServer(async (req: IncomingMessage, res: ServerResponse) => {
    const url = req.url ?? "/";
    const method = req.method ?? "GET";
    const tp = typeof req.headers["traceparent"] === "string" ? req.headers["traceparent"] : null;
    const body = await readBody(req);
    capturedRequests.push({ url, method, traceparent: tp, body });

    if (url.startsWith("/telemetry/v1/")) {
      res.writeHead(202, { "content-type": "application/json" });
      res.end("{}");
      return;
    }
    if (url.startsWith("/api/v1/fail-500")) {
      res.writeHead(500, { "X-Trace-Id": backendTraceId, "X-Span-Id": backendSpanId });
      res.end("boom");
      return;
    }
    if (url.startsWith("/api/v1/fail-404")) {
      res.writeHead(404);
      res.end("missing");
      return;
    }
    res.writeHead(200, {
      "content-type": "application/json",
      "X-Trace-Id": backendTraceId,
      "X-Span-Id": backendSpanId,
    });
    res.end(JSON.stringify({ ok: true }));
  });

  await new Promise<void>((resolve) => server.listen(0, "127.0.0.1", resolve));
  const address = server.address();
  assert.ok(address && typeof address === "object", "expected bound TCP address");
  const baseUrl = `http://127.0.0.1:${address.port}`;

  initBrowserTelemetry({
    serviceName: "developer-portal-web",
    traceRelayPath: `${baseUrl}/telemetry/v1/traces`,
    logRelayPath: `${baseUrl}/telemetry/v1/logs`,
    attachGlobalListeners: false,
    instrumentGlobalFetch: false,
  });
  configureLogger({
    transport: (entry) => {
      capturedLogs.push(entry);
    },
  });

  try {
    const okResp = await browserSpan("ui.test.load", () => tracedFetch(`${baseUrl}/api/v1/items/42`));
    assert.equal(okResp.status, 200);
    assert.equal(getLastTraceId(), backendTraceId);

    const apiReq = capturedRequests.find((r) => r.url.includes("/api/v1/items/42"));
    assert.ok(apiReq?.traceparent, "expected traceparent header to be injected");
    const parsedTp = parseTraceparent(apiReq.traceparent);
    assert.ok(parsedTp, "expected valid W3C traceparent");

    await tracedFetch(`${baseUrl}/api/v1/fail-404`);
    const warnLog = capturedLogs.find((l) => l.level === "WARN");
    assert.ok(warnLog, "expected WARN log on 4xx");
    assert.ok(warnLog.trace_id && warnLog.span_id, "4xx log must include trace_id and span_id");

    await tracedFetch(`${baseUrl}/api/v1/fail-500`);
    const errLog = capturedLogs.find((l) => l.level === "ERROR");
    assert.ok(errLog, "expected ERROR log on 5xx");
    assert.ok(errLog.trace_id && errLog.span_id, "5xx log must include trace_id and span_id");

    const beforeRelayCount = capturedRequests.length;
    await tracedFetch(`${baseUrl}/telemetry/v1/traces`, { method: "POST", body: "{}" });
    await flushBrowserTelemetry(false);
    const tracePosts = capturedRequests.slice(beforeRelayCount).filter((r) => r.url.includes("/telemetry/v1/traces"));
    assert.equal(tracePosts.length, 2, "relay calls must pass straight through without creating recursive spans");
    assert.equal(tracePosts[0]?.traceparent, null, "relay pass-through must not inject recursive traceparent");
  } finally {
    resetLoggerTransport();
    shutdownBrowserTelemetryForTests();
    await new Promise<void>((resolve, reject) => server.close((e) => (e ? reject(e) : resolve())));
  }
});

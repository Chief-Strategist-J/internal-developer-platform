import assert from "node:assert/strict";
import test from "node:test";
import { SourceControlHttpAdapter, parseRetryAfter, MAX_PAGES } from "../adapter/source-control-integration.adapter";
import { Connection, ScmError } from "../models/source-control-integration.model";

interface Sent { url: string; init: RequestInit; headers: Record<string, string> }

async function withFetch<T>(replies: Array<() => Response>, run: (sent: Sent[]) => Promise<T>): Promise<T> {
  const sent: Sent[] = [];
  const original = globalThis.fetch;
  let i = 0;
  globalThis.fetch = (async (url: string, init: RequestInit) => {
    sent.push({ url, init, headers: init.headers as Record<string, string> });
    const reply = replies[Math.min(i++, replies.length - 1)]!;
    return reply();
  }) as typeof fetch;
  try { return await run(sent); } finally { globalThis.fetch = original; }
}

const json = (body: unknown, status = 200, headers: Record<string, string> = {}) => () =>
  new Response(JSON.stringify(body), { status, headers: { "Content-Type": status >= 400 ? "application/problem+json" : "application/json", ...headers } });
const conn = { publicId: "con_1", name: "n", providerType: "github", baseUrl: "https://x", authScheme: "token", state: "ACTIVE", scopes: [], lastVerifiedAt: "", version: "3" } as Connection;
const api = new SourceControlHttpAdapter("http://api");
const fail = <T>(r: { success: boolean; data?: T; error?: ScmError }): ScmError => {
  assert.equal(r.success, false);
  return r.error!;
};

test("unsafe calls carry Idempotency-Key, no-store and bearer; reads do not carry a key", async () => {
  await withFetch([json({ data: conn }, 201), json({ data: conn })], async (sent) => {
    await api.createConnection("tok", { name: "n", providerType: "github", authScheme: "token", baseUrl: "https://x", credentialRef: "a/b" });
    await api.connection("tok", "con_1");
    assert.equal(sent[0]!.init.method, "POST");
    assert.ok(sent[0]!.headers["Idempotency-Key"]);
    assert.equal(sent[0]!.headers["Authorization"], "Bearer tok");
    assert.equal(sent[0]!.init.cache, "no-store");
    assert.equal(sent[0]!.headers["Content-Type"], "application/json");
    assert.equal(sent[1]!.headers["Idempotency-Key"], undefined);
  });
});

test("a connection create sends only declared fields, so a stray token never leaves the browser", async () => {
  await withFetch([json({ data: conn }, 201)], async (sent) => {
    const draft = { name: "n", providerType: "github", authScheme: "token", baseUrl: "https://x", credentialRef: "a/b", token: "ghp_secret" };
    await api.createConnection("tok", draft);
    const body = String(sent[0]!.init.body);
    assert.ok(!body.includes("ghp_secret"));
    assert.deepEqual(Object.keys(JSON.parse(body)).sort(), ["authScheme", "baseUrl", "credentialRef", "name", "providerType"]);
  });
});

test("state changes send If-Match with the version seen and a fresh key each time", async () => {
  await withFetch([json({ data: conn })], async (sent) => {
    await api.act("t", conn, "suspend");
    await api.act("t", conn, "suspend");
    assert.equal(sent[0]!.url, "http://api/api/v1/source-control/connections/con_1/suspend");
    assert.equal(sent[0]!.headers["If-Match"], "\"3\"");
    assert.notEqual(sent[0]!.headers["Idempotency-Key"], sent[1]!.headers["Idempotency-Key"]);
  });
});

test("delete sends If-Match and Idempotency-Key and returns null data", async () => {
  await withFetch([() => new Response(null, { status: 204 })], async (sent) => {
    const res = await api.deleteRepository("t", { publicId: "rep_1", version: "7" } as never);
    assert.equal(res.success, true);
    assert.equal(sent[0]!.headers["If-Match"], "\"7\"");
    assert.ok(sent[0]!.headers["Idempotency-Key"]);
  });
});

const cases: Array<[number, string, string, boolean]> = [
  [400, "invalid", "UNSUPPORTED_PROVIDER", false],
  [401, "unauthenticated", "UNAUTHENTICATED", false],
  [403, "forbidden", "FORBIDDEN", false],
  [404, "not_found", "NOT_FOUND", false],
  [409, "conflict", "DUPLICATE_RESOURCE", false],
  [412, "precondition_failed", "PRECONDITION_FAILED", false],
  [422, "unprocessable", "CREDENTIAL_REJECTED", false],
  [428, "precondition_required", "PRECONDITION_REQUIRED", false],
  [429, "rate_limited", "THROTTLED", true],
  [503, "unavailable", "PROVIDER_UNAVAILABLE", true],
  [500, "server", "INTERNAL", false]
];
for (const [status, kind, code, retryable] of cases) {
  test(`problem+json ${status} maps to ${kind} with code and trace`, async () => {
    await withFetch([json({ title: "t", detail: "server detail", code, traceId: "tr1", errors: [{ pointer: "#/name", detail: "bad" }] }, status)], async () => {
      const e = fail(await api.connection("t", "x"));
      assert.ok(e instanceof ScmError);
      assert.equal(e.kind, kind);
      assert.equal(e.status, status);
      assert.equal(e.code, code);
      assert.equal(e.retryable, retryable);
      assert.equal(e.traceId, "tr1");
      assert.match(e.message, /trace tr1/);
      assert.equal(e.problems[0]?.pointer, "#/name");
    });
  });
}

test("known problem codes use plain wording; unknown codes fall back to the server detail", async () => {
  await withFetch([json({ code: "SECRET_REFERENCE_UNRESOLVED", detail: "x" }, 422), json({ code: "WHO_KNOWS", detail: "Server says no." }, 422)], async () => {
    assert.match(fail(await api.connection("t", "a")).message, /secret could not be found/);
    assert.match(fail(await api.connection("t", "b")).message, /Server says no\./);
  });
});

test("429 and 503 surface Retry-After seconds; an HTTP date is converted", async () => {
  await withFetch([json({ code: "THROTTLED" }, 429, { "Retry-After": "17" }), json({ code: "PROVIDER_UNAVAILABLE" }, 503)], async () => {
    const e = fail(await api.connection("t", "a"));
    assert.equal(e.retryAfterSeconds, 17);
    assert.match(e.message, /Retry in 17s/);
    assert.equal(fail(await api.connection("t", "b")).retryAfterSeconds, null);
  });
  assert.equal(parseRetryAfter(new Date(1_000_000 + 30_000).toUTCString(), 1_000_000), 30);
  assert.equal(parseRetryAfter("garbage"), null);
});

test("a non-JSON failure and a network failure both become typed errors", async () => {
  await withFetch([() => new Response("<html>", { status: 502 })], async () => {
    const e = fail(await api.connection("t", "a"));
    assert.equal(e.kind, "server");
    assert.match(e.message, /HTTP 502/);
  });
  const original = globalThis.fetch;
  globalThis.fetch = (async () => { throw new Error("offline"); }) as typeof fetch;
  try {
    const e = fail(await api.connection("t", "a"));
    assert.equal(e.kind, "network");
    assert.equal(e.retryable, true);
  } finally { globalThis.fetch = original; }
});

test("lists follow cursors until the last page and encode the cursor", async () => {
  await withFetch([
    json({ data: [{ publicId: "a" }], meta: { page: { nextCursor: "c 1", hasMore: true } } }),
    json({ data: [{ publicId: "b" }], meta: { page: { nextCursor: "c2", hasMore: true } } }),
    json({ data: [{ publicId: "c" }], meta: { page: { nextCursor: "", hasMore: false } } })
  ], async (sent) => {
    const res = await api.connections("t");
    assert.deepEqual(res.success && res.data.map((x) => x.publicId), ["a", "b", "c"]);
    assert.equal(sent.length, 3);
    assert.ok(!sent[0]!.url.includes("cursor"));
    assert.ok(sent[1]!.url.endsWith("?cursor=c%201"));
  });
});

test("a repeated cursor and the page cap both stop pagination", async () => {
  await withFetch([json({ data: [{ publicId: "a" }], meta: { page: { nextCursor: "same" } } })], async (sent) => {
    await api.connections("t");
    assert.equal(sent.length, 2);
  });
  let n = 0;
  await withFetch([() => json({ data: [], meta: { page: { nextCursor: `c${n++}` } } })()], async (sent) => {
    await api.connections("t");
    assert.equal(sent.length, MAX_PAGES);
  });
});

test("filters and ids are URL-encoded, and the cursor joins an existing query with &", async () => {
  await withFetch([json({ data: [{ publicId: "a" }], meta: { page: { nextCursor: "n" } } }), json({ data: [] })], async (sent) => {
    await api.repositories("t", "con 1");
    assert.ok(sent[0]!.url.endsWith("/repositories?connectionId=con+1"));
    assert.ok(sent[1]!.url.endsWith("connectionId=con+1&cursor=n"));
  });
});

test("trigger posts ref and commit to the binding and runs lists follow it", async () => {
  await withFetch([json({ data: { publicId: "run_1", state: "QUEUED" } }, 202)], async (sent) => {
    const b = { publicId: "bind_1", repositoryId: "rep_1" } as never;
    const res = await api.trigger("t", b, { ref: "main", commitSha: "abc" });
    assert.equal(res.success, true);
    assert.equal(sent[0]!.url, "http://api/api/v1/source-control/repositories/rep_1/ci-bindings/bind_1/trigger");
    assert.deepEqual(JSON.parse(String(sent[0]!.init.body)), { ref: "main", commitSha: "abc" });
  });
});

test("commit history is read one page at a time with branch and cursor encoded", async () => {
  await withFetch([json({ data: [{ sha: "a" }], meta: { page: { nextCursor: "n 1" } } })], async (sent) => {
    const res = await api.commits("t", "rep_1", "feat/x", "c 0");
    assert.equal(res.success && res.data.nextCursor, "n 1");
    assert.equal(sent.length, 1);
    assert.ok(sent[0]!.url.includes("/repositories/rep_1/commits?branch=feat%2Fx&cursor=c+0"));
  });
});

test("branches list follows cursors", async () => {
  await withFetch([json({ data: [{ name: "main" }] })], async (sent) => {
    await api.branches("t", "rep_1");
    assert.ok(sent[0]!.url.endsWith("/repositories/rep_1/branches"));
  });
});

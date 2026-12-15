import assert from "node:assert/strict";
import test from "node:test";
import {
  buildConnectionCreateBody, buildConnectionPatchBody, buildCreateBindingBody, buildLocalGitBody,
  buildOAuthExchangeBody, buildQueryString, buildRegisterRepositoryBody, buildRequestInit,
  buildSyncRepositoriesBody, extractCursorPage, parseRetryAfter, parseScmError, toBinding, toConnection,
  toDetection, toProvider, toRepository, toRun
} from "../adapter/source-control-integration.adapter";

test("pure request body builders align 1:1 with OpenAPI v1 schemas", () => {
  assert.deepEqual(
    buildConnectionCreateBody({
      name: "corp-gh",
      providerType: "github",
      authScheme: "token",
      baseUrl: "https://api.github.com",
      credentialRef: "source-control/github",
      caBundleRef: "certs/corp-ca"
    }),
    {
      provider: "github",
      name: "corp-gh",
      baseUrl: "https://api.github.com",
      authScheme: "token",
      credentialRefs: { token: "source-control/github" },
      caBundleRef: "certs/corp-ca"
    }
  );

  assert.deepEqual(
    buildConnectionPatchBody({ name: "renamed", credentialRef: "source-control/next" }),
    { name: "renamed", credentialRefs: { token: "source-control/next" } }
  );

  assert.deepEqual(
    buildOAuthExchangeBody({
      code: "oauth-code",
      redirectUri: "https://portal.internal/cb",
      baseUrl: "https://api.github.com",
      secretName: "source-control/oauth"
    }),
    {
      code: "oauth-code",
      secretName: "source-control/oauth",
      redirectUri: "https://portal.internal/cb",
      baseUrl: "https://api.github.com"
    }
  );

  assert.deepEqual(
    buildSyncRepositoriesBody({ org: "acme", branchPolicy: "pr-only", purposes: ["read", "webhook"] }),
    { org: "acme", branchPolicy: "pr-only", purposes: ["read", "webhook"] }
  );

  assert.deepEqual(
    buildRegisterRepositoryBody({
      connectionId: "scn_1",
      owner: "acme",
      name: "svc",
      serviceRef: "catalog/svc",
      purposes: ["read"],
      branchPolicy: "pr-only",
      protectedBranches: ["main", "release/*"]
    }),
    {
      connectionId: "scn_1",
      owner: "acme",
      name: "svc",
      purposes: ["read"],
      serviceRef: "catalog/svc",
      branchPolicy: "pr-only",
      protectedBranches: ["main", "release/*"]
    }
  );

  assert.deepEqual(
    buildCreateBindingBody({ ciSystem: "github-actions", pipelineRef: "ci.yml", defaultRef: "main" }),
    { ciSystem: "github-actions", pipelineRef: "ci.yml", defaultRef: "main" }
  );

  assert.deepEqual(
    buildLocalGitBody({
      operation: "commit",
      branch: "feat/x",
      baseBranch: "",
      headBranch: "",
      createBranch: false,
      filePath: "app.yaml",
      fileContent: "port: 8080",
      message: "chore: config"
    }),
    {
      branch: "feat/x",
      message: "chore: config",
      files: [{ path: "app.yaml", content: "port: 8080" }]
    }
  );
});

test("buildRequestInit attaches Bearer, X-Request-Id, Idempotency-Key on unsafe methods, and If-Match", () => {
  const getInit = buildRequestInit({ token: "jwt-1", method: "GET", requestId: "req-1" });
  const getHeaders = getInit.headers as Record<string, string>;
  assert.equal(getHeaders.Authorization, "Bearer jwt-1");
  assert.equal(getHeaders["X-Request-Id"], "req-1");
  assert.equal(getHeaders["Idempotency-Key"], undefined);

  const patchInit = buildRequestInit({
    token: "jwt-1",
    method: "PATCH",
    body: { name: "x" },
    version: "7",
    requestId: "req-2",
    idempotencyKey: "idem-2"
  });
  const patchHeaders = patchInit.headers as Record<string, string>;
  assert.equal(patchHeaders["Idempotency-Key"], "idem-2");
  assert.equal(patchHeaders["If-Match"], '"7"');
  assert.equal(patchHeaders["Content-Type"], "application/json");
  assert.equal(patchInit.body, JSON.stringify({ name: "x" }));
});

test("buildQueryString and extractCursorPage handle filters and cursor pagination", () => {
  assert.equal(buildQueryString({ branch: "main", author: "", limit: 30 }), "?branch=main&limit=30");
  assert.equal(buildQueryString({ a: undefined, b: "" }), "");

  const page = extractCursorPage(
    { data: [{ connectionId: "scn_1", provider: "github", name: "gh", baseUrl: "https://api.github.com", authScheme: "token", state: "ACTIVE", version: 3 }], meta: { page: { nextCursor: "cur_2", hasMore: true } } },
    toConnection
  );
  assert.equal(page.items.length, 1);
  assert.equal(page.items[0]?.publicId, "scn_1");
  assert.equal(page.items[0]?.version, "3");
  assert.equal(page.nextCursor, "cur_2");
  assert.equal(page.hasMore, true);
});

test("wire mappers normalize PascalCase and camelCase responses cleanly", () => {
  const provider = toProvider({
    Type: "github",
    DisplayName: "GitHub",
    DefaultBaseURL: "https://api.github.com",
    AuthSchemes: ["token", "oauth"],
    Capabilities: ["read"],
    CISystems: ["github-actions"]
  });
  assert.equal(provider.type, "github");
  assert.equal(provider.selfHosted, false);

  const detected = toDetection({ Provider: "github", BaseURL: "https://api.github.com", Owner: "acme", Name: "api" });
  assert.equal(detected.providerType, "github");
  assert.equal(detected.owner, "acme");

  const repo = toRepository({
    repositoryId: "scr_1",
    connectionId: "scn_1",
    owner: "acme",
    name: "api",
    purposes: ["read"],
    branchPolicy: "pr-only",
    protectedBranches: ["main"],
    state: "ACTIVE",
    version: 4
  });
  assert.equal(repo.publicId, "scr_1");
  assert.deepEqual(repo.protectedBranches, ["main"]);
  assert.equal(repo.version, "4");

  const binding = toBinding({ bindingId: "scb_1", repositoryId: "scr_1", ciSystem: "github-actions", pipelineRef: "ci.yml", version: 1 });
  assert.equal(binding.publicId, "scb_1");

  const run = toRun({ runId: "scx_1", bindingId: "scb_1", ref: "main", commitSha: "abc", state: "QUEUED", updatedAt: "2026-01-01T00:00:00Z" });
  assert.equal(run.publicId, "scx_1");
});

test("parseScmError and parseRetryAfter handle 401/403/412/428/429/503, SCI_* codes, and traceId", () => {
  assert.equal(parseRetryAfter("45"), 45);
  assert.equal(parseRetryAfter("2026-01-01T00:01:00Z", Date.parse("2026-01-01T00:00:00Z")), 60);

  const e412 = parseScmError(412, { code: "PRECONDITION_FAILED", traceId: "tr-412" }, null);
  assert.equal(e412.kind, "precondition_failed");
  assert.equal(e412.traceId, "tr-412");
  assert.match(e412.message, /trace tr-412/);

  const e428 = parseScmError(428, { code: "PRECONDITION_REQUIRED", traceId: "tr-428" }, null);
  assert.equal(e428.kind, "precondition_required");

  const e429 = parseScmError(429, { code: "SCI_THROTTLED", traceId: "tr-429" }, "12");
  assert.equal(e429.kind, "rate_limited");
  assert.equal(e429.retryAfterSeconds, 12);
  assert.equal(e429.retryable, true);
  assert.match(e429.message, /Retry in 12s/);

  const e503 = parseScmError(503, { code: "SCI_KILL_SWITCH", traceId: "tr-503" }, null);
  assert.equal(e503.kind, "unavailable");
  assert.match(e503.message, /switched off/);
});

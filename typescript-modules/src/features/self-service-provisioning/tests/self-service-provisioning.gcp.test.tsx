import assert from "node:assert/strict";
import test from "node:test";
import React from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { MantineProvider } from "@mantine/core";
import {
  SelfServiceProvisioningHttpAdapter,
  buildGcpConnectionRequest,
  validateGcpConnectionInput,
  type GCPConnectionModel
} from "../adapter/self-service-provisioning.adapter";
import { GcpConnectionPanel, SelfServiceProvisioningViewComponent } from "../ui/self-service-provisioning.view";

function makeToken(tenantId = "tenant-a"): string {
  const header = Buffer.from(JSON.stringify({ alg: "HS256", typ: "JWT" })).toString("base64url");
  const payload = Buffer.from(JSON.stringify({ sub: "user-1", tenantId })).toString("base64url");
  return `${header}.${payload}.sig`;
}

const sampleConn: GCPConnectionModel = {
  tenantId: "tenant-a",
  projectId: "proj-123",
  apiBaseUrl: "https://container.googleapis.com",
  credentialRef: "self-service-provisioning/gcp-connection",
  pollIntervalSeconds: 5,
  operationTimeoutSeconds: 300,
  createdAt: "2026-01-01T00:00:00Z",
  updatedAt: "2026-01-01T00:00:00Z"
};

test("buildGcpConnectionRequest trims strings and normalizes integer timings", () => {
  assert.deepEqual(
    buildGcpConnectionRequest({
      projectId: "  proj-1  ",
      apiBaseUrl: " https://container.googleapis.com ",
      credential: " tok-123 ",
      pollIntervalSeconds: 5.9,
      operationTimeoutSeconds: 120.4
    }),
    {
      projectId: "proj-1",
      apiBaseUrl: "https://container.googleapis.com",
      credential: "tok-123",
      pollIntervalSeconds: 5,
      operationTimeoutSeconds: 120
    }
  );
});

test("validateGcpConnectionInput checks required fields, URL scheme, and positive integer timings", () => {
  const invalid = validateGcpConnectionInput({
    projectId: " ",
    apiBaseUrl: "ftp://invalid.local",
    credential: "",
    pollIntervalSeconds: 0,
    operationTimeoutSeconds: ""
  });
  assert.ok(invalid.projectId);
  assert.ok(invalid.apiBaseUrl);
  assert.ok(invalid.credential);
  assert.ok(invalid.pollIntervalSeconds);
  assert.ok(invalid.operationTimeoutSeconds);

  const valid = validateGcpConnectionInput({
    projectId: "proj-1",
    apiBaseUrl: "https://container.googleapis.com",
    credential: "sa-token",
    pollIntervalSeconds: 5,
    operationTimeoutSeconds: 300
  });
  assert.deepEqual(valid, {});
});

test("getGcpConnection and putGcpConnection hit /api/v1/clusters/gcp-connection and handle 404/200/400", async () => {
  const originalFetch = globalThis.fetch;
  const calls: Array<{ url: string; init?: RequestInit }> = [];
  let nextResponse = new Response(JSON.stringify({ detail: "not found" }), { status: 404 });

  globalThis.fetch = (async (input: string | URL | Request, init?: RequestInit) => {
    calls.push({ url: String(input), init });
    return nextResponse;
  }) as typeof fetch;

  try {
    const adapter = new SelfServiceProvisioningHttpAdapter("https://idp.example");
    const token = makeToken("tenant-gcp");

    const missing = await adapter.getGcpConnection(token);
    assert.equal(missing.success, true);
    if (missing.success) assert.equal(missing.data, null);
    assert.equal(calls[0]?.url, "https://idp.example/api/v1/clusters/gcp-connection");
    assert.equal(calls[0]?.init?.method, "GET");
    const getHeaders = calls[0]?.init?.headers as Record<string, string>;
    assert.equal(getHeaders.Authorization, `Bearer ${token}`);
    assert.equal(getHeaders["X-Tenant-Id"], "tenant-gcp");

    nextResponse = new Response(JSON.stringify({ data: sampleConn }), { status: 200 });
    const saved = await adapter.putGcpConnection(token, {
      projectId: " proj-123 ",
      apiBaseUrl: " https://container.googleapis.com ",
      credential: "secret-tok",
      pollIntervalSeconds: 5,
      operationTimeoutSeconds: 300
    });
    assert.equal(saved.success, true);
    if (saved.success) assert.deepEqual(saved.data, sampleConn);
    assert.equal(calls[1]?.url, "https://idp.example/api/v1/clusters/gcp-connection");
    assert.equal(calls[1]?.init?.method, "PUT");
    assert.equal(
      calls[1]?.init?.body,
      JSON.stringify({
        projectId: "proj-123",
        apiBaseUrl: "https://container.googleapis.com",
        credential: "secret-tok",
        pollIntervalSeconds: 5,
        operationTimeoutSeconds: 300
      })
    );

    nextResponse = new Response(JSON.stringify({ detail: "apiBaseUrl is not allowed", code: "VALIDATION_ERROR", traceId: "tr-1" }), { status: 400 });
    const failed = await adapter.putGcpConnection(token, {
      projectId: "proj-123",
      apiBaseUrl: "https://bad.example",
      credential: "secret-tok",
      pollIntervalSeconds: 5,
      operationTimeoutSeconds: 300
    });
    assert.equal(failed.success, false);
    if (!failed.success) assert.match(failed.error.message, /apiBaseUrl is not allowed.*tr-1/);
  } finally {
    globalThis.fetch = originalFetch;
  }
});

test("GcpConnectionPanel and SelfServiceProvisioningViewComponent render GCP connection form and status", () => {
  const unconfiguredHtml = renderToStaticMarkup(
    <MantineProvider>
      <GcpConnectionPanel connection={null} busy={false} onRefresh={() => undefined} onSave={async () => true} />
    </MantineProvider>
  );
  assert.ok(unconfiguredHtml.includes("Google Cloud Platform connection"));
  assert.ok(unconfiguredHtml.includes("Not configured"));
  assert.ok(unconfiguredHtml.includes("Save GCP connection"));
  assert.ok(unconfiguredHtml.includes("GCP Project ID"));
  assert.ok(unconfiguredHtml.includes("Container API base URL"));
  assert.ok(unconfiguredHtml.includes("GCP credential"));
  assert.ok(unconfiguredHtml.includes("Poll interval (seconds)"));
  assert.ok(unconfiguredHtml.includes("Operation timeout (seconds)"));

  const configuredHtml = renderToStaticMarkup(
    <MantineProvider>
      <GcpConnectionPanel connection={sampleConn} busy={false} onRefresh={() => undefined} onSave={async () => true} />
    </MantineProvider>
  );
  assert.ok(configuredHtml.includes("Connected"));
  assert.ok(configuredHtml.includes("Update GCP connection"));
  assert.ok(configuredHtml.includes("self-service-provisioning/gcp-connection"));
  const containerApiUrlMatch = configuredHtml.match(/https:\/\/[^\s"'<>]+/);
  assert.ok(containerApiUrlMatch);
  const containerApiUrl = new URL(containerApiUrlMatch[0]);
  assert.equal(containerApiUrl.protocol, "https:");
  assert.equal(containerApiUrl.host, "container.googleapis.com");

  const viewHtml = renderToStaticMarkup(
    <MantineProvider>
      <SelfServiceProvisioningViewComponent token={makeToken()} baseUrl="" onSignIn={() => undefined} />
    </MantineProvider>
  );
  assert.ok(viewHtml.includes("Google Cloud Platform connection"));
  assert.ok(viewHtml.includes("Provision hardened Google Kubernetes Engine cluster"));
});

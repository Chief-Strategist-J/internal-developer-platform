import assert from "node:assert/strict";
import test from "node:test";
import { renderToStaticMarkup } from "react-dom/server";
import { MantineProvider } from "@mantine/core";
import {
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
  version: 1,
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

test("SelfServiceProvisioningViewComponent delegates GCP connections and existing cluster management when callbacks are provided", () => {
  const html = renderToStaticMarkup(
    <MantineProvider>
      <SelfServiceProvisioningViewComponent
        token={makeToken()}
        baseUrl=""
        onSignIn={() => undefined}
        onOpenConnectors={() => undefined}
        onOpenClusters={() => undefined}
      />
    </MantineProvider>
  );
  assert.ok(html.includes("Manage cloud connections in Connectors"));
  assert.ok(html.includes("Manage existing clusters in Clusters &amp; Docker"));
  assert.ok(!html.includes("Save GCP connection"));
  assert.ok(!html.includes("Container API base URL"));
});

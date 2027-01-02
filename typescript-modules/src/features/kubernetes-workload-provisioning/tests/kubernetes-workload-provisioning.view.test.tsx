import assert from "node:assert/strict";
import test from "node:test";
import { renderToStaticMarkup } from "react-dom/server";
import { MantineProvider } from "@mantine/core";
import { KubernetesWorkloadProvisioningViewComponent } from "../index";

function makeToken(tenantId = "tenant-a"): string {
  const header = Buffer.from(JSON.stringify({ alg: "HS256", typ: "JWT" })).toString("base64url");
  const payload = Buffer.from(JSON.stringify({ sub: "user-1", tenantId })).toString("base64url");
  return `${header}.${payload}.sig`;
}

test("KubernetesWorkloadProvisioningViewComponent relabels workload event history and toggles Open Incidents button", () => {
  const defaultHtml = renderToStaticMarkup(
    <MantineProvider>
      <KubernetesWorkloadProvisioningViewComponent token={makeToken()} baseUrl="" onSignIn={() => undefined} />
    </MantineProvider>
  );
  assert.ok(defaultHtml.includes("Workload event history"));
  assert.ok(!defaultHtml.includes("Incident timeline events"));
  assert.ok(!defaultHtml.includes("Open Incidents"));

  const linkedHtml = renderToStaticMarkup(
    <MantineProvider>
      <KubernetesWorkloadProvisioningViewComponent
        token={makeToken()}
        baseUrl=""
        onSignIn={() => undefined}
        onOpenIncidents={() => undefined}
      />
    </MantineProvider>
  );
  assert.ok(linkedHtml.includes("Workload event history"));
  assert.ok(linkedHtml.includes("Open Incidents"));
});

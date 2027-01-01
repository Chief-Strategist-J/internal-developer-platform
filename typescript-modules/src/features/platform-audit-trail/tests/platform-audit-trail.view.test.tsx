import assert from "node:assert/strict";
import test from "node:test";
import { renderToStaticMarkup } from "react-dom/server";
import { MantineProvider } from "@mantine/core";
import { PlatformAuditTrailViewComponent } from "../index";

function makeToken(tenantId = "tenant-a"): string {
  const header = Buffer.from(JSON.stringify({ alg: "HS256", typ: "JWT" })).toString("base64url");
  const payload = Buffer.from(JSON.stringify({ sub: "user-1", tenantId })).toString("base64url");
  return `${header}.${payload}.sig`;
}

test("PlatformAuditTrailViewComponent omits tabs when extraTabs is omitted or empty", () => {
  const omittedHtml = renderToStaticMarkup(
    <MantineProvider>
      <PlatformAuditTrailViewComponent token={makeToken()} baseUrl="" onSignIn={() => undefined} />
    </MantineProvider>
  );
  assert.ok(omittedHtml.includes("Audit log"));
  assert.ok(!omittedHtml.includes("portal-tabs-list"));
  assert.ok(!omittedHtml.includes("Platform events"));

  const emptyHtml = renderToStaticMarkup(
    <MantineProvider>
      <PlatformAuditTrailViewComponent token={makeToken()} baseUrl="" onSignIn={() => undefined} extraTabs={[]} />
    </MantineProvider>
  );
  assert.ok(!emptyHtml.includes("portal-tabs-list"));
});

test("PlatformAuditTrailViewComponent wraps content in Mantine Tabs when extraTabs is provided", () => {
  const html = renderToStaticMarkup(
    <MantineProvider>
      <PlatformAuditTrailViewComponent
        token={makeToken()}
        baseUrl=""
        onSignIn={() => undefined}
        extraTabs={[
          { value: "identity-audit", label: "Identity audit", content: <div>Identity audit content</div> }
        ]}
      />
    </MantineProvider>
  );
  assert.ok(html.includes("portal-tabs-list"));
  assert.ok(html.includes("Platform events"));
  assert.ok(html.includes("Identity audit"));
  assert.ok(html.includes("-tab-identity-audit"));
  assert.ok(html.includes("Audit log"));
});

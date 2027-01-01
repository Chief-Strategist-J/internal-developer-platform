import assert from "node:assert/strict";
import test from "node:test";
import { renderToStaticMarkup } from "react-dom/server";
import { MantineProvider } from "@mantine/core";
import { IdentityAuditPanel, IdentityIntegrationViewComponent } from "../index";
import type { OrgPerson } from "../index";
import { orgRows, reportingLine } from "../ui/org-tree";

function makeToken(tenantId = "tenant-a"): string {
  const header = Buffer.from(JSON.stringify({ alg: "HS256", typ: "JWT" })).toString("base64url");
  const payload = Buffer.from(JSON.stringify({ sub: "user-1", tenantId })).toString("base64url");
  return `${header}.${payload}.sig`;
}

test("IdentityAuditPanel renders self-contained audit panel and sign-in gate", () => {
  const signedOutHtml = renderToStaticMarkup(
    <MantineProvider>
      <IdentityAuditPanel token="" baseUrl="" onSignIn={() => undefined} />
    </MantineProvider>
  );
  assert.ok(signedOutHtml.includes("Sign in to inspect identity audit events"));

  const signedInHtml = renderToStaticMarkup(
    <MantineProvider>
      <IdentityAuditPanel token={makeToken()} baseUrl="" onSignIn={() => undefined} />
    </MantineProvider>
  );
  assert.ok(signedInHtml.includes("Identity audit events"));
  assert.ok(signedInHtml.includes("Refresh"));
});

test("IdentityIntegrationViewComponent keeps Audit tab by default and swaps it for header link when onOpenAuditTrail is set", () => {
  const legacyHtml = renderToStaticMarkup(
    <MantineProvider>
      <IdentityIntegrationViewComponent token={makeToken()} baseUrl="" onSignIn={() => undefined} />
    </MantineProvider>
  );
  assert.ok(legacyHtml.includes("-tab-audit"));
  assert.ok(!legacyHtml.includes("View identity audit in Audit trail"));

  const delegatedHtml = renderToStaticMarkup(
    <MantineProvider>
      <IdentityIntegrationViewComponent
        token={makeToken()}
        baseUrl=""
        onSignIn={() => undefined}
        onOpenAuditTrail={() => undefined}
      />
    </MantineProvider>
  );
  assert.ok(delegatedHtml.includes("View identity audit in Audit trail"));
  assert.ok(!delegatedHtml.includes("-tab-audit"));
});

test("org tree nests reports under managers and survives a loop", () => {
  const person = (id: string, managerId: string): OrgPerson => ({ id, email: id, displayName: id, roles: [], self: false, profile: { title: "", team: "", managerId, location: "", timezone: "", joinedOn: "", version: 0 } });
  const people = [person("dev", "lead"), person("lead", "outside"), person("peer", "lead")];
  assert.deepEqual(orgRows(people).map((r) => `${r.person.id}:${r.depth}`), ["lead:0", "dev:1", "peer:1"]);
  assert.deepEqual(reportingLine(people, "dev").map((p) => p.id), ["lead", "dev"]);
  assert.equal(reportingLine([person("a", "b"), person("b", "a")], "a").length, 2);
});

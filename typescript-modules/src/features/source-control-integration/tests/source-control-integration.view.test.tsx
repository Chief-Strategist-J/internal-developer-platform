import assert from "node:assert/strict";
import test from "node:test";
import React from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { MantineProvider } from "@mantine/core";
import { ConnectionWizard } from "../ui/source-control-integration.wizard";
import { StateBadge } from "../ui/source-control-integration.view";
import { Provider, STATE_LABEL, CONNECTION_STATES, RUN_STATES } from "../models/source-control-integration.model";

const providers: Provider[] = [{ type: "p", displayName: "Provider P", authSchemes: ["token"], capabilities: ["read"], ciSystems: [], baseUrlTemplate: "https://p.example", selfHosted: false }];
const html = renderToStaticMarkup(
  <MantineProvider><ConnectionWizard providers={providers} secretPaths={["team/token"]} onDetect={async () => null} onSubmit={() => undefined} /></MantineProvider>
);

test("the wizard has no password input and no free-text token field", () => {
  assert.ok(!/type="password"/i.test(html));
  assert.ok(!/autocomplete="(new-password|current-password)"/i.test(html));
  assert.ok(!/<(label)[^>]*>[^<]*(token|password|api key)[^<]*<\/label>/i.test(html.replace(/Credential \(stored secret\)/g, "")));
});

test("the credential is a pick-list labelled as a stored secret", () => {
  assert.match(html, /Credential \(stored secret\)/);
  assert.match(html, /The platform never accepts a token here/);
});

test("every wizard field has a visible label and the provider comes from the catalogue", () => {
  for (const label of ["Name", "Provider", "Sign-in method", "Host address", "Repository address"]) assert.ok(html.includes(label), label);
  const inputs = (html.match(/<input\b[^>]*>/g) ?? []).filter((i) => !i.includes("type=\"hidden\""));
  assert.ok(inputs.length >= 5, String(inputs.length));
  for (const i of inputs) assert.match(i, /id="[^"]+"/);
  assert.ok(!html.includes("github"));
});

test("state badges always include text, not only colour", () => {
  for (const s of [...CONNECTION_STATES, ...RUN_STATES]) {
    const out = renderToStaticMarkup(<MantineProvider><StateBadge state={s} /></MantineProvider>);
    assert.ok(out.includes(STATE_LABEL[s]), s);
  }
});

import assert from "node:assert/strict";
import test from "node:test";
import { connectionBody, draftOf, patchBody } from "../controller/infrastructure-as-code.controller";
import { type CloudConnectionModel, emptyDraft } from "../models/infrastructure-as-code.model";

const aws: CloudConnectionModel = {
  tenantId: "t1", connectionId: "con_1", name: "prod", provider: "AWS", authType: "WEB_IDENTITY_FEDERATION", status: "CONNECTED",
  defaultRegion: "us-east-1", allowedRegions: ["us-east-1"], version: 2, accountId: "123456789012", roleArn: "arn:aws:iam::123456789012:role/idp"
};

test("an HTTP connection body carries no regions and never the token", () => {
  const body = connectionBody({ ...emptyDraft("HTTP"), name: " api ", token: "s3cret", fields: { baseUrl: "https://example.com", healthPath: "/health" } });
  assert.deepEqual(body, { name: "api", baseUrl: "https://example.com", healthPath: "/health" });
});

test("a private range is sent only when given, and clearing it is sent as empty", () => {
  const draft = { ...emptyDraft("HTTP"), fields: { allowedPrivateCidr: " 10.0.0.0/24 " } };
  assert.equal(connectionBody(draft).allowedPrivateCidr, "10.0.0.0/24");
  const current = { ...aws, provider: "HTTP" as const, allowedRegions: [], defaultRegion: "", allowedPrivateCidr: "10.0.0.0/24" };
  const before = draftOf(current);
  assert.equal(patchBody(current, { ...before, fields: { ...before.fields, allowedPrivateCidr: "" } }).allowedPrivateCidr, "");
});

test("an edit sends only the changed fields, so the status is not reset needlessly", () => {
  assert.deepEqual(patchBody(aws, draftOf(aws)), {});
  assert.deepEqual(patchBody(aws, { ...draftOf(aws), name: "renamed" }), { name: "renamed" });
});

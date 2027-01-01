import assert from "node:assert/strict";
import test from "node:test";
import { cutoffIn, requestHeadline, sharedDate, type AccessRequestModel } from "../models/access-request.model";

const request = { target: "", currentRoles: "Viewer" } as AccessRequestModel;

test("access request headline, cutoff and shared date", () => {
  assert.equal(requestHeadline(request), "asks for a higher workspace role");
  assert.equal(requestHeadline({ ...request, target: "Website" }), "asks for more access in Website");
  assert.equal(requestHeadline({ ...request, target: "Mobile", currentRoles: "" }), "asks to join Mobile");
  assert.equal(cutoffIn("2027-05-08T17:00:00Z", Date.parse("2027-05-06T10:00:00Z")), "cutoff in 2 days 7 hours");
  assert.equal(sharedDate(["a", "a"]), "a");
  assert.equal(sharedDate(["a", "b"]), "");
});

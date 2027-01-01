import assert from "node:assert/strict";
import test from "node:test";
import { RoleModel, matrixStats, roleAllows, togglePermission } from "../models/role-based-access-control.model";

const role = (name: string, holders: string[], permissions: RoleModel["permissions"]): RoleModel => ({
  name, displayName: name, description: "", builtIn: false, version: 1, permissions, holders
});

test("role matrix: wildcards, toggling and sensitive head count", () => {
  const all = role("admin", ["a"], [{ resource: "*", action: "*" }]);
  const none = role("empty", ["a", "b"], []);
  const write = { resource: "auth", action: "write" };
  assert.equal(roleAllows(all, write), true);
  assert.equal(roleAllows(none, write), false);

  const added = togglePermission(none, write);
  assert.deepEqual(added.permissions, [write]);
  assert.deepEqual(togglePermission(role("r", [], added.permissions), write).permissions, []);

  const entry = { ...write, area: "People", label: "Manage", sensitive: true, grantable: true };
  assert.deepEqual(matrixStats({ roles: [all, none], permissions: [entry] }), { people: 2, roles: 2, sensitive: 1 });
});

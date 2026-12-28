import test from "node:test";
import assert from "node:assert/strict";
import { observe } from "../../app/observe";
import { RoleBasedAccessControlController } from "../../features/role-based-access-control/controller/role-based-access-control.controller";
import { RoleBasedAccessControlHttpAdapter } from "../../features/role-based-access-control/adapter/role-based-access-control.adapter";
import { RoleBasedAccessControlState } from "../../features/role-based-access-control/state/role-based-access-control.state";
import { ServiceCatalogController } from "../../features/service-catalog/controller/service-catalog.controller";
import { ServiceCatalogHttpAdapter } from "../../features/service-catalog/adapter/service-catalog.adapter";
import { ServiceCatalogState } from "../../features/service-catalog/state/service-catalog.state";

test("every controller method triggers a re-render", async () => {
  let renders = 0;
  const done = () => { renders++; };

  const catalogState = new ServiceCatalogState();
  const catalog = observe(new ServiceCatalogController(catalogState, new ServiceCatalogHttpAdapter("")), done);
  catalog.setFilter("pay", "all");
  assert.equal(catalogState.filterKeyword, "pay");
  assert.equal(renders, 1);

  // Without a session these fail before any request is sent.
  const rbac = observe(new RoleBasedAccessControlController(new RoleBasedAccessControlState(), new RoleBasedAccessControlHttpAdapter("")), done);
  await rbac.validateRoleHierarchy({});
  await rbac.revokeJITAccess("");
  assert.equal(renders, 3);
});

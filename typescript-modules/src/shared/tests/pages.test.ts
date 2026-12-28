import { test } from "node:test";
import assert from "node:assert/strict";
import { ServiceCatalogHttpAdapter } from "../../features/service-catalog/adapter/service-catalog.adapter";
import { authHeaders } from "../utils.live";
import { fetchAllPages } from "../utils.pages";

const { BACKEND_URL, DEV_BOOTSTRAP_SECRET, DEV_TENANT_ID } = process.env;

// Runs against the real backend, with the same settings as app/dev-login.
test("fetchAllPages follows meta.page.nextCursor to the last page", { skip: !(BACKEND_URL && DEV_BOOTSTRAP_SECRET && DEV_TENANT_ID) }, async () => {
  const issued = await fetch(`${BACKEND_URL}/api/v1/auth/token`, {
    method: "POST",
    headers: { "Content-Type": "application/json", "X-Bootstrap-Secret": DEV_BOOTSTRAP_SECRET! },
    body: JSON.stringify({ subjectId: "pages-test", tenantId: DEV_TENANT_ID, roles: ["PlatformAdmin"], ttlSeconds: 60 })
  });
  const token = ((await issued.json()) as { data: { accessToken: string } }).data.accessToken;
  const catalog = new ServiceCatalogHttpAdapter(BACKEND_URL!);
  const names = [1, 2].map(() => `pages-${crypto.randomUUID()}`);
  for (const name of names) {
    const made = await catalog.registerService({ id: name, tenantId: DEV_TENANT_ID!, name, owner: "pages-test", lifecycle: "experimental" }, token);
    assert.equal(made.success, true, made.error?.message);
  }

  const { response, body } = await fetchAllPages(`${BACKEND_URL}/api/v1/services?limit=1`, { headers: authHeaders(token) });

  assert.equal(response.status, 200);
  const listed = new Set((body.data as { name: string }[]).map((s) => s.name));
  assert.deepEqual(names.filter((n) => !listed.has(n)), []);
});

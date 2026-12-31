import assert from "node:assert/strict";
import test from "node:test";
import { ServerDeploymentHttpAdapter } from "../adapter/server-deployment.adapter";
import { ServerDeploymentOpsAdapter } from "../adapter/server-deployment.ops.adapter";

interface CapturedCall {
  url: string;
  method: string;
  headers: Record<string, string>;
  body: string | undefined;
}

function createHarness(responseData: unknown = { valid: true }, meta?: Record<string, unknown>) {
  const calls: CapturedCall[] = [];
  const origFetch = globalThis.fetch;
  globalThis.fetch = (async (input: RequestInfo | URL, init?: RequestInit) => {
    const headers = (init?.headers ?? {}) as Record<string, string>;
    calls.push({
      url: String(input),
      method: init?.method ?? "GET",
      headers,
      body: typeof init?.body === "string" ? init.body : undefined
    });
    return new Response(JSON.stringify({ success: true, statusCode: 200, data: responseData, meta: meta ?? {} }), {
      status: 200,
      headers: { "Content-Type": "application/json" }
    });
  }) as typeof fetch;

  const baseUrl = "https://idp.example";
  const http = new ServerDeploymentHttpAdapter(baseUrl, "tok-1");
  const ops = new ServerDeploymentOpsAdapter(http);
  const restore = () => { globalThis.fetch = origFetch; };
  return { ops, calls, baseUrl, restore };
}

test("cursorPage reads meta.page and encodes limit and cursor", async () => {
  const h = createHarness([{ id: "job_1" }], { page: { nextCursor: "c2", hasMore: true, partial: false } });
  try {
    const page = await h.ops.listJobs({ limit: 5, cursor: "c1" });
    assert.equal(page.items.length, 1);
    assert.equal(page.hasMore, true);
    assert.equal(page.truncated, true);
    assert.equal(page.nextCursor, "c2");
    assert.equal(h.calls[0]?.url, `${h.baseUrl}/api/v1/server-deployment/jobs?limit=5&cursor=c1`);
    assert.equal(h.calls[0]?.method, "GET");
  } finally {
    h.restore();
  }
});

test("discovery, inventory, activity and rotation routes match router with proper headers and encoding", async () => {
  const h = createHarness({ valid: true });
  try {
    const sid = "srv/1";
    const jid = "disc/1";
    await h.ops.listDiscoveries(sid, { limit: 10 });
    await h.ops.startDiscovery(sid);
    await h.ops.validateDiscovery(sid);
    await h.ops.getDiscovery(sid, jid);
    await h.ops.retryDiscovery(sid, jid);
    await h.ops.validateRetryDiscovery(sid, jid);
    await h.ops.cancelDiscovery(sid, jid);
    await h.ops.validateCancelDiscovery(sid, jid);
    await h.ops.getDiscoveryCapabilities(sid, jid);
    await h.ops.getDiscoveryPermissions(sid, jid);
    await h.ops.getDiscoveryWarnings(sid, jid);
    await h.ops.getDiscoveryAudit(sid, jid);
    await h.ops.getInventory(sid);
    await h.ops.getInventorySection(sid, "systemd/units");
    await h.ops.getRuntimes(sid);
    await h.ops.listServerActivity(sid);
    await h.ops.rotateCredentials(sid, { privateKey: "KEY" });
    await h.ops.validateRotateCredentials(sid, { privateKey: "KEY" });

    const byIndex = (i: number) => h.calls[i]!;
    assert.equal(byIndex(0).url, `${h.baseUrl}/api/v1/server-deployment/servers/srv%2F1/discovery?limit=10`);
    // startDiscovery: POST with Idempotency-Key and empty body
    assert.equal(byIndex(1).method, "POST");
    assert.ok(byIndex(1).headers["Idempotency-Key"]);
    assert.equal(byIndex(1).body, undefined);
    // validateDiscovery: POST WITHOUT Idempotency-Key
    assert.equal(byIndex(2).url, `${h.baseUrl}/api/v1/server-deployment/servers/srv%2F1/discovery:validate`);
    assert.equal(byIndex(2).headers["Idempotency-Key"], undefined);
    // discovery job audit uses /discovery/{jobId}/audit (NOT /discovery/jobs/{jobId}/audit)
    assert.equal(byIndex(11).url, `${h.baseUrl}/api/v1/server-deployment/servers/srv%2F1/discovery/disc%2F1/audit`);
    assert.equal(byIndex(13).url, `${h.baseUrl}/api/v1/server-deployment/servers/srv%2F1/inventory/systemd%2Funits`);
    // rotate vs rotate:validate
    assert.ok(byIndex(16).headers["Idempotency-Key"]);
    assert.equal(byIndex(17).headers["Idempotency-Key"], undefined);
    assert.equal(byIndex(5).headers["Idempotency-Key"], undefined);
    assert.equal(byIndex(7).headers["Idempotency-Key"], undefined);
  } finally {
    h.restore();
  }
});

test("monitoring integrations and plans enforce If-Match and validation twins omit Idempotency-Key", async () => {
  const h = createHarness({ valid: true });
  try {
    const spec = { kind: "collector" as const, monitors: "host", spec: { image: "img:1" } };
    await h.ops.listIntegrations();
    await h.ops.getIntegration("node/exp");
    await h.ops.saveIntegration("node/exp", spec); // create: no If-Match
    await h.ops.saveIntegration("node/exp", spec, 3); // update: If-Match "3"
    await h.ops.deleteIntegration("node/exp", 4); // delete: If-Match "4"

    assert.equal(h.calls[2]!.method, "PUT");
    assert.equal(h.calls[2]!.headers["If-Match"], undefined);
    assert.equal(h.calls[3]!.headers["If-Match"], '"3"');
    assert.equal(h.calls[4]!.method, "DELETE");
    assert.equal(h.calls[4]!.headers["If-Match"], '"4"');

    const start = h.calls.length;
    await h.ops.generatePlan({ serverId: "srv_1" });
    await h.ops.validateGeneratePlan({ serverId: "srv_1" });
    await h.ops.listPlans();
    await h.ops.getPlan("plan_1");
    await h.ops.modifyPlan("plan_1", { items: ["a"] }, 2);
    await h.ops.getPlanExecution("plan_1");
    await h.ops.validatePlan("plan_1");
    await h.ops.approvePlan("plan_1", 2);
    await h.ops.validateApprovePlan("plan_1");
    await h.ops.rejectPlan("plan_1", 2);
    await h.ops.validateRejectPlan("plan_1");
    await h.ops.executePlan("plan_1", 2);
    await h.ops.validateExecutePlan("plan_1");
    await h.ops.rollbackPlan("plan_1", 2);
    await h.ops.validateRollbackPlan("plan_1");

    const p = h.calls.slice(start);
    assert.ok(p[0]!.headers["Idempotency-Key"]); // generate
    assert.equal(p[1]!.headers["Idempotency-Key"], undefined); // generate:validate
    assert.equal(p[4]!.method, "PATCH");
    assert.equal(p[4]!.headers["If-Match"], '"2"');
    assert.ok(p[4]!.headers["Idempotency-Key"]);
    assert.equal(p[6]!.headers["Idempotency-Key"], undefined); // /validate
    assert.equal(p[6]!.headers["If-Match"], undefined);
    assert.equal(p[7]!.headers["If-Match"], '"2"'); // approve
    assert.equal(p[8]!.headers["Idempotency-Key"], undefined); // approve:validate
    assert.equal(p[9]!.headers["If-Match"], '"2"'); // reject
    assert.equal(p[10]!.headers["Idempotency-Key"], undefined); // reject:validate
    assert.equal(p[11]!.headers["If-Match"], '"2"'); // execute
    assert.equal(p[12]!.headers["Idempotency-Key"], undefined); // execute:validate
    assert.equal(p[13]!.headers["If-Match"], '"2"'); // rollback
    assert.equal(p[14]!.headers["Idempotency-Key"], undefined); // rollback:validate
  } finally {
    h.restore();
  }
});

test("applications, jobs, connections, agents, collectors and audit routes match router", async () => {
  const h = createHarness({ valid: true });
  try {
    await h.ops.listApplications("srv_1");
    await h.ops.getApplication("srv_1", "app_1");
    await h.ops.getApplicationProcesses("srv_1", "app_1");
    await h.ops.getApplicationPorts("srv_1", "app_1");
    await h.ops.getApplicationLogSources("srv_1", "app_1");
    await h.ops.getApplicationTechnology("srv_1", "app_1");
    await h.ops.getApplicationDependencies("srv_1", "app_1");
    await h.ops.listHealthChecks("srv_1", "app_1");
    const chk = { type: "http" as const, target: "http://localhost/h", periodSeconds: 10, timeoutSeconds: 2, failureThreshold: 3, successThreshold: 1 };
    await h.ops.createHealthCheck("srv_1", "app_1", chk);
    await h.ops.validateHealthCheck("srv_1", "app_1", chk);

    await h.ops.getJob("job_1");
    await h.ops.getJobLogs("job_1");
    await h.ops.listJobEvents("job_1");
    await h.ops.cancelJob("job_1");
    await h.ops.validateCancelJob("job_1");
    await h.ops.retryJob("job_1");
    await h.ops.validateRetryJob("job_1");

    await h.ops.disconnectServer("srv_1");
    await h.ops.validateDisconnectServer("srv_1");
    await h.ops.getConnection("srv_1");
    await h.ops.deleteConnection("srv_1");
    await h.ops.getConnectionHealth("srv_1");
    await h.ops.getConnectionPermissions("srv_1");
    await h.ops.reconnectConnection("srv_1");
    await h.ops.testSshConnection({ serverId: "srv_1" });
    await h.ops.validateSshHostKey({ serverId: "srv_1", fingerprint: "SHA256:abc" });
    await h.ops.adoptAgent({ serverId: "srv_1", name: "ag", container: "c1" });
    await h.ops.validateAdoptAgent({ serverId: "srv_1", name: "ag", container: "c1" });

    await h.ops.listAgents();
    await h.ops.getAgent("cmp_1");
    await h.ops.getAgentAudit("cmp_1");
    await h.ops.getAgentHealth("cmp_1");
    await h.ops.getAgentVersion("cmp_1");
    await h.ops.getAgentConfig("cmp_1");
    await h.ops.updateAgentConfig("cmp_1", { image: "a:2" });
    await h.ops.validateUpdateAgentConfig("cmp_1", { image: "a:2" });
    await h.ops.restartAgent("cmp_1");
    await h.ops.validateRestartAgent("cmp_1");
    await h.ops.upgradeAgent("cmp_1", { image: "a:3" });
    await h.ops.validateUpgradeAgent("cmp_1", { image: "a:3" });
    await h.ops.uninstallAgent("cmp_1");
    await h.ops.validateUninstallAgent("cmp_1");
    await h.ops.revokeAgent("cmp_1");
    await h.ops.validateRevokeAgent("cmp_1");
    await h.ops.createEnrollmentToken({ serverId: "srv_1", ttlSeconds: 300 });
    await h.ops.validateEnrollmentToken({ serverId: "srv_1", ttlSeconds: 300 });
    await h.ops.registerAgent({ token: "t", name: "n", container: "c" });
    await h.ops.validateRegisterAgent({ token: "t", name: "n", container: "c" });

    await h.ops.listCollectors();
    await h.ops.createCollector({ serverId: "srv_1", integration: "prom" });
    await h.ops.validateCreateCollector({ serverId: "srv_1", integration: "prom" });
    await h.ops.getCollector("col_1");
    await h.ops.getCollectorAudit("col_1");
    await h.ops.getCollectorStatus("col_1");
    await h.ops.getCollectorConfig("col_1");
    await h.ops.getCollectorTargets("col_1");
    await h.ops.getCollectorErrors("col_1");
    await h.ops.validateCollector("col_1");
    await h.ops.configureCollector("col_1", { image: "c:2" });
    await h.ops.validateConfigureCollector("col_1", { image: "c:2" });
    await h.ops.restartCollector("col_1");
    await h.ops.validateRestartCollector("col_1");

    await h.ops.listRemoteCommands();
    await h.ops.listMonitoringChanges();

    // Every :validate / /validate route must omit Idempotency-Key.
    const validateCalls = h.calls.filter((c) => c.url.endsWith(":validate") || c.url.endsWith("/validate"));
    assert.ok(validateCalls.length >= 16);
    for (const c of validateCalls) {
      assert.equal(c.method, "POST", `Expected POST for ${c.url}`);
      assert.equal(c.headers["Idempotency-Key"], undefined, `Unexpected Idempotency-Key on ${c.url}`);
    }
    assert.equal(h.calls.length, 64);
  } finally {
    h.restore();
  }
});

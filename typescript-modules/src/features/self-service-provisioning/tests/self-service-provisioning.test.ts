import assert from "node:assert/strict";
import test from "node:test";
import { SelfServiceProvisioningHttpAdapter } from "../adapter/self-service-provisioning.adapter";

test("listClusters fetches /api/v1/clusters with auth header", async () => {
  const sent: Array<{ url: string; headers: Record<string, string> }> = [];
  const original = globalThis.fetch;
  globalThis.fetch = (async (url: string, init: RequestInit) => {
    sent.push({ url, headers: init.headers as Record<string, string> });
    return new Response(
      JSON.stringify({
        success: true,
        data: [
          {
            spec: {
              clusterId: "gke-1",
              projectId: "proj-1",
              location: "us-central1",
              releaseChannel: "REGULAR",
              workloadPool: "proj-1.svc.id.goog",
              privateCluster: { enablePrivateNodes: true, enablePrivateEndpoint: true, masterIpv4CidrBlock: "172.16.0.0/28" },
              shieldedNodes: { enabled: true, secureBoot: true, integrityMonitoring: true },
              databaseEncryption: { state: "ENCRYPTED", keyName: "kms-1" },
              binaryAuthorization: { evaluationMode: "PROJECT_SINGLETON_POLICY_ENFORCE" },
              backupAgentEnabled: true,
              cloudServiceMeshMode: "MANAGED",
              dataAccessLogsActive: true
            },
            status: "READY",
            posture: { clusterId: "gke-1", compliant: true, checks: [], driftCount: 0, evaluatedAt: "2026-01-01T00:00:00Z" },
            version: 1,
            createdAt: "2026-01-01T00:00:00Z",
            updatedAt: "2026-01-01T00:00:00Z"
          }
        ]
      }),
      { status: 200 }
    );
  }) as typeof fetch;
  try {
    const res = await new SelfServiceProvisioningHttpAdapter("http://api").listClusters("tok");
    const req = sent[0];
    assert.ok(req);
    assert.equal(req.url, "http://api/api/v1/clusters");
    assert.equal(req.headers["Authorization"], "Bearer tok");
    assert.equal(res.success, true);
    if (res.success) {
      assert.equal(res.data[0]?.spec.clusterId, "gke-1");
      assert.equal(res.data[0]?.posture.compliant, true);
    }
  } finally {
    globalThis.fetch = original;
  }
});

test("provisionCloudResource sends Idempotency-Key and surfaces conflict error", async () => {
  const sent: Array<{ url: string; headers: Record<string, string> }> = [];
  const original = globalThis.fetch;
  globalThis.fetch = (async (url: string, init: RequestInit) => {
    sent.push({ url, headers: init.headers as Record<string, string> });
    return new Response(JSON.stringify({ detail: "prohibited over-broad IAM role: roles/owner", traceId: "tr-ssp" }), { status: 400 });
  }) as typeof fetch;
  try {
    const res = await new SelfServiceProvisioningHttpAdapter("http://api").provisionCloudResource("tok", {
      gsa_email: "sa@proj.iam.gserviceaccount.com",
      ksa_name: "ksa",
      namespace: "ns",
      project_id: "proj",
      role_bindings: ["roles/owner"],
      metadata: { request_id: "r1", owner: "o1", cost_center: "cc", workload_id: "w1", environment: "dev" }
    });
    const req = sent[0];
    assert.ok(req);
    assert.equal(req.url, "http://api/api/v1/cloud-resources");
    assert.ok(req.headers["Idempotency-Key"]);
    assert.equal(res.success, false);
    if (!res.success) {
      assert.match(res.error.message, /roles\/owner.*tr-ssp/);
    }
  } finally {
    globalThis.fetch = original;
  }
});

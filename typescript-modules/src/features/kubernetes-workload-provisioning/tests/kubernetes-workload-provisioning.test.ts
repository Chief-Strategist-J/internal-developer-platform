import assert from "node:assert/strict";
import test from "node:test";
import { KubernetesWorkloadProvisioningHttpAdapter } from "../adapter/kubernetes-workload-provisioning.adapter";

test("provisionWorkload posts to /api/v1/workloads with Idempotency-Key", async () => {
  const sent: Array<{ url: string; method: string; headers: Record<string, string> }> = [];
  const original = globalThis.fetch;
  globalThis.fetch = (async (url: string, init: RequestInit) => {
    sent.push({ url, method: init.method ?? "GET", headers: init.headers as Record<string, string> });
    return new Response(
      JSON.stringify({
        success: true,
        data: {
          provision: {
            id: "wl-1",
            publicId: "wl_1",
            tenantId: "t1",
            serviceId: "svc-1",
            namespace: "payments",
            workloadName: "worker",
            cpuRequest: "100m",
            cpuLimit: "500m",
            memoryRequest: "128Mi",
            memoryLimit: "512Mi",
            replicas: 2,
            strategy: "Canary",
            status: "ADMITTED",
            incidentTier: "TIER_2",
            version: 1,
            createdAt: "2026-01-01T00:00:00Z",
            updatedAt: "2026-01-01T00:00:00Z"
          },
          injectedSecurityContext: true,
          injectedProbes: true,
          pdbCreated: true,
          manifests: {
            namespaceYaml: "",
            resourceQuotaYaml: "",
            limitRangeYaml: "",
            networkPolicyYaml: "",
            deploymentYaml: "kind: Deployment"
          },
          admission: { admitted: true },
          message: "Provisioned"
        }
      }),
      { status: 201 }
    );
  }) as typeof fetch;
  try {
    const res = await new KubernetesWorkloadProvisioningHttpAdapter("http://api").provisionWorkload("tok", {
      id: "wl-1",
      tenantId: "t1",
      serviceId: "svc-1",
      namespace: "payments",
      workloadName: "worker",
      image: "ghcr.io/org/app:v1",
      cpuRequest: "100m",
      cpuLimit: "500m",
      memoryRequest: "128Mi",
      memoryLimit: "512Mi",
      replicas: 2,
      strategy: "Canary",
      idempotencyKey: "idem-wl-1"
    });
    const req = sent[0];
    assert.ok(req);
    assert.equal(req.url, "http://api/api/v1/workloads");
    assert.equal(req.method, "POST");
    assert.equal(req.headers["Idempotency-Key"], "idem-wl-1");
    assert.equal(res.success, true);
    if (res.success) {
      assert.equal(res.data.provision.status, "ADMITTED");
      assert.equal(res.data.pdbCreated, true);
    }
  } finally {
    globalThis.fetch = original;
  }
});

test("getWorkload returns error when backend returns 404", async () => {
  const original = globalThis.fetch;
  globalThis.fetch = (async () =>
    new Response(JSON.stringify({ detail: "workload not found", traceId: "tr-wl" }), { status: 404 })
  ) as typeof fetch;
  try {
    const res = await new KubernetesWorkloadProvisioningHttpAdapter("http://api").getWorkload("tok", "missing");
    assert.equal(res.success, false);
    if (!res.success) {
      assert.match(res.error.message, /workload not found.*tr-wl/);
    }
  } finally {
    globalThis.fetch = original;
  }
});

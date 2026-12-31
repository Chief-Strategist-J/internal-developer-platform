import { test } from "node:test";
import assert from "node:assert/strict";
import { DockerHostHttpAdapter } from "../adapter/docker-host.adapter";
import type { DockerSettingsWire } from "../models/docker-host.model";
import {
  imageRefOf, imageText, isConnected, labelLines, omitEmpty, parseContainerEnv, parseMounts, parsePortMappings, portText, pullOutcome, settingsBody, settingsForm
} from "../controller/docker-host.helpers";

test("port lines parse to mappings and reject bad ports and protocols", () => {
  assert.deepEqual(parsePortMappings("80\n8080:80/udp"), [{ containerPort: 80, protocol: "TCP" }, { containerPort: 80, hostPort: 8080, protocol: "UDP" }]);
  assert.deepEqual(parsePortMappings(""), []);
  assert.equal(parsePortMappings("0"), null);
  assert.equal(parsePortMappings("70000"), null);
  assert.equal(parsePortMappings("80/sctp"), null);
  assert.equal(portText([{ containerPort: 80, hostPort: 8080, protocol: "TCP" }, { containerPort: 53, protocol: "UDP" }]), "8080:80/TCP, 53/UDP");
});

test("env lines carry a value or only a secret path, never both", () => {
  assert.deepEqual(parseContainerEnv("A=1\nB=secret:docker/db\nC="), [{ key: "A", value: "1" }, { key: "B", secretRef: { path: "docker/db" } }, { key: "C", value: "" }]);
  assert.equal(parseContainerEnv("1BAD=x"), null);
  assert.equal(parseContainerEnv("NOEQUALS"), null);
  assert.equal(parseContainerEnv("A=secret:"), null);
});

test("mount lines parse to volume and tmpfs mounts with absolute targets", () => {
  assert.deepEqual(parseMounts("data:/var/lib/x\ncache:/c:ro\ntmpfs:/tmp"), [
    { type: "VOLUME", source: "data", target: "/var/lib/x" }, { type: "VOLUME", source: "cache", target: "/c", readOnly: true }, { type: "TMPFS", target: "/tmp" }
  ]);
  assert.equal(parseMounts("data:relative"), null);
  assert.equal(parseMounts("data:/x:rw"), null);
  assert.equal(parseMounts("justone"), null);
});

test("image refs split a digest, show as text, and the pull outcome follows the operation status", () => {
  assert.deepEqual(imageRefOf(" nginx ", " 1.27 "), { repository: "nginx", tag: "1.27" });
  assert.deepEqual(imageRefOf("nginx@sha256:abc", "latest"), { repository: "nginx", digest: "sha256:abc" });
  assert.equal(imageText({ repository: "nginx", tag: "1" }), "nginx:1");
  const op = { id: "op_1", kind: "docker.image.pull", status: "FAILED" as const, resource: { type: "image", id: "nginx:1" }, statusUrl: "/s", createdAt: "t", error: { code: "X", detail: "no such image", retryable: false } };
  assert.deepEqual(pullOutcome(op), { ok: false, status: "FAILED", detail: "no such image" });
  assert.equal(pullOutcome({ ...op, status: "SUCCEEDED", error: undefined }).ok, true);
});

test("small helpers: connected check, label lines and empty-field omission", () => {
  assert.equal(isConnected({ status: "CONNECTED" }), true);
  assert.equal(isConnected({ status: "UNREACHABLE" }), false);
  assert.equal(isConnected(null), false);
  assert.equal(labelLines({ a: "1", b: "2" }), "a=1\nb=2");
  assert.deepEqual(omitEmpty({ a: "", b: undefined, c: 0, d: {}, e: "x" }), { c: 0, e: "x" });
});

const settingsWire: DockerSettingsWire = {
  settings: { requestTimeoutSeconds: 30, pullTimeoutSeconds: 600, defaultLogTail: 200, maxLogTail: 5000, appIdLabelKey: "io.idp.app-id", deploymentIdLabelKey: "io.idp.deployment-id" },
  source: { requestTimeoutSeconds: "default", pullTimeoutSeconds: "default", defaultLogTail: "default", maxLogTail: "default", appIdLabelKey: "default", deploymentIdLabelKey: "default" },
  ceilings: { requestTimeoutSecondsMax: 120, pullTimeoutSecondsMax: 3600, maxLogTailCeiling: 10000 },
  serverOnly: { engineApiVersion: "1.44", maxResponseBytes: 4194304 },
  version: 0
};

test("settings body sends only changed or already overridden fields and rejects values outside the ceilings", () => {
  const form = settingsForm(settingsWire);
  assert.deepEqual(settingsBody(settingsWire, form), {});
  assert.deepEqual(settingsBody(settingsWire, { ...form, maxLogTail: "2000" }), { maxLogTail: 2000 });
  assert.equal(settingsBody(settingsWire, { ...form, maxLogTail: "10001" }), null);
  assert.equal(settingsBody(settingsWire, { ...form, pullTimeoutSeconds: "0" }), null);
  assert.equal(settingsBody(settingsWire, { ...form, appIdLabelKey: "App Id" }), null);
  const tenant: DockerSettingsWire = { ...settingsWire, source: { ...settingsWire.source, defaultLogTail: "tenant" }, version: 3 };
  assert.deepEqual(settingsBody(tenant, settingsForm(tenant)), { defaultLogTail: 200 });
});

test("docker diagnostic endpoints hit exact routes without query parameters", async () => {
  const seen: string[] = [];
  const original = globalThis.fetch;
  globalThis.fetch = (async (input: URL | RequestInfo) => {
    const url = String(input);
    seen.push(url);
    let data: unknown = {};
    if (url.endsWith("/ping")) data = { hostId: "host_1", status: "OK" };
    if (url.endsWith("/system/df")) {
      data = {
        hostId: "host_1",
        layersSizeBytes: 1024,
        images: { count: 2, sizeBytes: 512 },
        containers: { count: 3, sizeBytes: 256 },
        volumes: { count: 1, sizeBytes: 128 },
        buildCache: { count: 0, sizeBytes: 0 }
      };
    }
    if (url.endsWith("/changes")) data = { changes: [{ path: "/tmp/a", kind: "ADDED" }] };
    if (url.includes("/images/")) {
      data = {
        id: "sha256:abc",
        hostId: "host_1",
        repoTags: ["nginx:1.27"],
        repoDigests: ["nginx@sha256:abc"],
        sizeBytes: 2048,
        architecture: "amd64",
        os: "linux",
        createdAt: "2026-12-31T00:00:00Z",
        labels: { tier: "edge" }
      };
    }
    return new Response(JSON.stringify({ success: true, statusCode: 200, data, meta: {} }), {
      status: 200,
      headers: { "Content-Type": "application/json" }
    });
  }) as typeof fetch;
  try {
    const adapter = new DockerHostHttpAdapter("https://api.example", "tok");
    const ping = await adapter.pingHost("host_1");
    const df = await adapter.hostDiskUsage("host_1");
    const changes = await adapter.containerChanges("host_1", "ctr_1");
    const img = await adapter.image("host_1", "sha256:abc");

    assert.deepEqual(seen, [
      "https://api.example/api/v1/docker/hosts/host_1/ping",
      "https://api.example/api/v1/docker/hosts/host_1/system/df",
      "https://api.example/api/v1/docker/hosts/host_1/containers/ctr_1/changes",
      "https://api.example/api/v1/docker/hosts/host_1/images/sha256%3Aabc"
    ]);
    assert.equal(ping.ok && ping.data.status, "OK");
    assert.equal(df.ok && df.data.layersSizeBytes, 1024);
    assert.equal(changes.ok && changes.data.changes[0]?.path, "/tmp/a");
    assert.equal(img.ok && img.data.architecture, "amd64");
  } finally {
    globalThis.fetch = original;
  }
});

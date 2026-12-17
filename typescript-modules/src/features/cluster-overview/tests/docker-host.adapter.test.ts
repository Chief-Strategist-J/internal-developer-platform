import { test } from "node:test";
import assert from "node:assert/strict";
import { DockerHostHttpAdapter } from "../adapter/docker-host.adapter";
import type { DockerSettingsWire } from "../models/docker-host.model";
import {
  imageRefOf, imageText, isConnected, isNotConfigured, isNotConnected, isVolumeApprovalMissing, labelLines, omitEmpty, parseContainerEnv, parseMounts, parsePortMappings, portText, pullOutcome, settingsBody, settingsForm, settingsIfMatch
} from "../controller/docker-host.helpers";

type Seen = { url: string; init: RequestInit };
function stub(status: number, body: unknown, headers: Record<string, string> = {}) {
  const seen: Seen[] = [];
  globalThis.fetch = (async (url: string, init: RequestInit) => { seen.push({ url, init }); return new Response(status === 204 ? null : JSON.stringify(body), { status, headers }); }) as typeof fetch;
  return seen;
}
const api = new DockerHostHttpAdapter("http://h", "tok");
const meta = { requestId: "r1", timestamp: "t", executionTimeMs: 1, apiVersion: "v1", traceId: "t1", correlationId: "c1" };
const hdr = (s: Seen | undefined) => (s?.init.headers ?? {}) as Record<string, string>;

test("host paths, methods, merge-patch type, Idempotency-Key and If-Match follow the contract", async () => {
  const seen = stub(200, { success: true, statusCode: 200, data: {}, meta });
  await api.registerHost({ name: "h1", endpoint: { type: "TCP_TLS", address: "tcp://10.0.0.5:2376" }, credentialRef: { path: "docker/h1" } }, "k1");
  await api.updateHost("host_a b", { disabled: true }, "k2", "\"v3\"");
  await api.deleteHost("host_a", "k3", "\"v4\"");
  await api.connectHost("host_a", "k4", { timeoutSeconds: 5 });
  await api.hostStats("host_a");
  const [register, patch, del, connect, stats] = seen;
  assert.equal(register?.url, "http://h/api/v1/docker/hosts");
  assert.equal(register?.init.method, "POST");
  assert.equal(hdr(register)["Idempotency-Key"], "k1");
  assert.equal(hdr(register)["Authorization"], "Bearer tok");
  assert.equal(patch?.url, "http://h/api/v1/docker/hosts/host_a%20b");
  assert.equal(patch?.init.method, "PATCH");
  assert.equal(hdr(patch)["Content-Type"], "application/merge-patch+json");
  assert.equal(hdr(patch)["If-Match"], "\"v3\"");
  assert.equal(del?.init.method, "DELETE");
  assert.equal(hdr(del)["If-Match"], "\"v4\"");
  assert.equal(hdr(del)["Idempotency-Key"], "k3");
  assert.equal(connect?.init.body, JSON.stringify({ timeoutSeconds: 5 }));
  assert.equal(stats?.url, "http://h/api/v1/docker/hosts/host_a/stats");
});

test("container, network, volume and image calls hit the contract paths", async () => {
  const seen = stub(200, { data: {} });
  await api.startContainer("host_a", "c1", "k1");
  await api.stopContainer("host_a", "c1", { timeoutSeconds: 0 }, "k2");
  await api.killContainer("host_a", "c1", { signal: "SIGTERM" }, "k3");
  await api.renameContainer("host_a", "c1", { name: "web" }, "k4");
  await api.connectNetwork("host_a", "n1", { containerId: "c1", aliases: ["a"] }, "k5");
  await api.disconnectNetwork("host_a", "n1", { containerId: "c1", force: true }, "k6");
  await api.pullImage("host_a", { image: { repository: "nginx", tag: "1" }, platform: "linux/amd64" }, "k7");
  const urls = seen.map((s) => s.url.replace("http://h/api/v1/docker/hosts/host_a", ""));
  assert.deepEqual(urls, ["/containers/c1/start", "/containers/c1/stop", "/containers/c1/kill", "/containers/c1/rename", "/networks/n1/connect", "/networks/n1/disconnect", "/images/pull"]);
  assert.equal(seen[1]?.init.body, JSON.stringify({ timeoutSeconds: 0 }));
  assert.equal(seen[6]?.init.body, JSON.stringify({ image: { repository: "nginx", tag: "1" }, platform: "linux/amd64" }));
  assert.ok(seen.every((s) => hdr(s)["Idempotency-Key"]));
});

test("deletes send force and the volume confirmation as query, 204 gives null data", async () => {
  const seen = stub(204, null);
  const forced = await api.deleteContainer("host_a", "c1", "k1", true);
  await api.deleteContainer("host_a", "c1", "k2");
  await api.deleteVolume("host_a", "v1", "k3", { confirmName: "v1", volumeDeletionApprovalId: "appr_1" });
  await api.deleteImage("host_a", "sha256:abc", "k4", true);
  assert.match(seen[0]?.url ?? "", /containers\/c1\?force=true$/);
  assert.match(seen[1]?.url ?? "", /containers\/c1$/);
  assert.match(seen[2]?.url ?? "", /volumes\/v1\?confirmName=v1&volumeDeletionApprovalId=appr_1$/);
  assert.match(seen[3]?.url ?? "", /images\/sha256%3Aabc\?force=true$/);
  assert.equal(forced.ok, true);
  if (forced.ok) assert.equal(forced.data, null);
});

test("log calls never send follow and list calls send limit and cursor", async () => {
  const seen = stub(200, { data: { items: [], truncated: false, partial: false }, meta: { ...meta, page: { hasMore: true, nextCursor: "abc" } } });
  const res = await api.containerLogs("host_a", "c1", { tail: 50, stream: "STDERR", since: "" });
  await api.containers("host_a", { state: "RUNNING" }, "cur1");
  assert.doesNotMatch(seen[0]?.url ?? "", /follow/);
  assert.match(seen[0]?.url ?? "", /logs\?tail=50&stream=STDERR&limit=200$/);
  assert.match(seen[1]?.url ?? "", /containers\?state=RUNNING&limit=200&cursor=cur1$/);
  assert.equal(res.ok, true);
  if (res.ok) assert.deepEqual([(res.data as { hasMore?: boolean }).hasMore, (res.data as { nextCursor?: string }).nextCursor], [true, "abc"]);
});

test("success carries the ETag and ids; failures carry status, code and ids", async () => {
  stub(200, { success: true, statusCode: 200, data: { id: "host_a" }, meta }, { ETag: "\"e1\"" });
  const ok = await api.host("host_a");
  assert.equal(ok.ok, true);
  if (ok.ok) assert.deepEqual([ok.etag, ok.ids?.traceId], ["\"e1\"", "t1"]);
  stub(503, { title: "Service Unavailable", detail: "docker is not configured", code: "DOCKER_NOT_CONFIGURED", traceId: "t9" });
  const off = await api.hosts();
  assert.equal(isNotConfigured(off), true);
  assert.equal(isNotConnected(off), false);
  if (!off.ok) assert.deepEqual([off.problem, off.code, off.traceId], ["docker is not configured", "DOCKER_NOT_CONFIGURED", "t9"]);
  stub(409, { detail: "host is not connected" });
  assert.equal(isNotConnected(await api.containers("host_a")), true);
  stub(422, { detail: "approval needed", code: "VOLUME_DELETION_NOT_APPROVED" });
  assert.equal(isVolumeApprovalMissing(await api.deleteVolume("host_a", "v1", "k", { confirmName: "v1" })), true);
});

test("an unreachable server gives a failure with the fallback text", async () => {
  globalThis.fetch = (async () => { throw new Error("down"); }) as typeof fetch;
  const res = await api.hosts();
  assert.equal(res.ok, false);
  if (!res.ok) assert.ok(res.problem.length > 0);
});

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

test("settings calls use /api/v1/docker/settings, Idempotency-Key and If-Match only when a row exists", async () => {
  const seen = stub(200, { success: true, statusCode: 200, data: settingsWire, meta }, { ETag: "\"2\"" });
  const read = await api.settings();
  await api.putSettings({ maxLogTail: 2000 }, "k1");
  await api.putSettings({ maxLogTail: 2000 }, "k2", settingsIfMatch(2));
  await api.resetSettings("k3", settingsIfMatch(2));
  const [get, firstPut, nextPut, del] = seen;
  assert.equal(get?.url, "http://h/api/v1/docker/settings");
  assert.equal(read.ok && read.etag, "\"2\"");
  assert.equal(firstPut?.init.method, "PUT");
  assert.equal(firstPut?.init.body, JSON.stringify({ maxLogTail: 2000 }));
  assert.equal(hdr(firstPut)["If-Match"], undefined);
  assert.equal(hdr(firstPut)["Idempotency-Key"], "k1");
  assert.equal(hdr(nextPut)["If-Match"], "\"2\"");
  assert.equal(del?.init.method, "DELETE");
  assert.equal(del?.url, "http://h/api/v1/docker/settings");
  assert.equal(hdr(del)["If-Match"], "\"2\"");
  assert.equal(settingsIfMatch(0), undefined);
});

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

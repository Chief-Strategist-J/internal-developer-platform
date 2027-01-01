import { applicationState, errorSearchText } from "../models/server-deployment.monitoring.model";
import assert from "node:assert/strict";
import test from "node:test";
import {
  buildCursorQuery,
  discoveryCanCancel,
  discoveryCanRetry,
  formatIfMatch,
  jobCanCancel,
  jobCanRetry,
  parseEtagVersion,
  rotationKeyError
} from "../models/server-deployment.discovery.model";
import {
  EMPTY_HEALTH_CHECK_FORM,
  EMPTY_INTEGRATION_FORM,
  healthCheckFormErrors,
  integrationFormErrors,
  parseCsvList,
  parseMountsJson,
  planAllowedActions,
  toIntegrationForm,
  toSaveCheckRequest,
  toSaveIntegrationRequest
} from "../models/server-deployment.monitoring.model";
import {
  EMPTY_COMPONENT_CHANGE,
  adoptFormErrors,
  componentChangeErrors,
  enrollFormErrors,
  enrollmentFormErrors,
  registerCollectorErrors,
  toChangeComponentRequest
} from "../models/server-deployment.agents.model";

test("buildCursorQuery encodes only valid limit and cursor", () => {
  assert.equal(buildCursorQuery(), "");
  assert.equal(buildCursorQuery({ limit: 0, cursor: "   " }), "");
  assert.equal(buildCursorQuery({ limit: 25 }), "?limit=25");
  assert.equal(buildCursorQuery({ cursor: "abc+1/2=" }), "?cursor=abc%2B1%2F2%3D");
  assert.equal(buildCursorQuery({ limit: 10, cursor: "cur_1" }), "?limit=10&cursor=cur_1");
});

test("formatIfMatch and parseEtagVersion match backend quoted integer format", () => {
  assert.equal(formatIfMatch(1), '"1"');
  assert.equal(formatIfMatch(42), '"42"');
  assert.equal(formatIfMatch("7"), '"7"');
  assert.equal(formatIfMatch('"9"'), '"9"');
  assert.equal(formatIfMatch("  "), "");
  assert.equal(parseEtagVersion('"3"'), 3);
  assert.equal(parseEtagVersion('W/"12"'), 12);
  assert.equal(parseEtagVersion("invalid"), null);
  assert.equal(parseEtagVersion(null), null);
});

test("discovery and job state guards", () => {
  assert.equal(discoveryCanCancel("RUNNING"), true);
  assert.equal(discoveryCanCancel("FAILED"), false);
  assert.equal(discoveryCanRetry("FAILED"), true);
  assert.equal(discoveryCanRetry("CANCELLED"), true);
  assert.equal(discoveryCanRetry("SUCCEEDED"), false);
  assert.equal(jobCanCancel("RUNNING"), true);
  assert.equal(jobCanRetry("FAILED"), true);
  assert.equal(jobCanRetry("CANCELLED"), true);
  assert.equal(jobCanRetry("SUCCEEDED"), false);
});

test("rotationKeyError checks PEM markers", () => {
  assert.equal(rotationKeyError("-----BEGIN OPENSSH PRIVATE KEY-----\n...\n-----END OPENSSH PRIVATE KEY-----"), "");
  assert.notEqual(rotationKeyError("not-a-key"), "");
});

test("parseCsvList and parseMountsJson", () => {
  assert.deepEqual(parseCsvList(" --a=1, --b=2 , , "), ["--a=1", "--b=2"]);
  assert.deepEqual(parseMountsJson(""), {});
  assert.deepEqual(parseMountsJson('[{"source":"/proc","target":"/host/proc"}]'), {
    mounts: [{ source: "/proc", target: "/host/proc" }]
  });
  assert.ok(parseMountsJson("{bad json").error);
  assert.ok(parseMountsJson('[{"source":"/proc"}]').error);
});

test("integration form validation and round-trip", () => {
  const emptyErrors = integrationFormErrors(EMPTY_INTEGRATION_FORM);
  assert.ok(emptyErrors.name);
  assert.ok(emptyErrors.image);

  const form = {
    ...EMPTY_INTEGRATION_FORM,
    name: "node-exporter",
    image: "prom/node-exporter:v1",
    containerPort: "9100",
    hostPort: "9100",
    argumentsCsv: "--path.rootfs=/host, --collector.systemd",
    mountsJson: '[{"source":"/","target":"/host"}]'
  };
  assert.deepEqual(integrationFormErrors(form), {});
  const req = toSaveIntegrationRequest(form);
  assert.equal(req.kind, "collector");
  assert.equal(req.spec.containerPort, 9100);
  assert.deepEqual(req.spec.arguments, ["--path.rootfs=/host", "--collector.systemd"]);

  const roundTrip = toIntegrationForm({ name: "node-exporter", version: 3, ...req });
  assert.equal(roundTrip.containerPort, "9100");
  assert.equal(roundTrip.argumentsCsv, "--path.rootfs=/host, --collector.systemd");
});

test("healthCheck form validation and payload conversion", () => {
  assert.ok(healthCheckFormErrors(EMPTY_HEALTH_CHECK_FORM).target);
  const valid = {
    type: "http" as const,
    target: "http://127.0.0.1:8080/health",
    periodSeconds: "30",
    timeoutSeconds: "5",
    failureThreshold: "3",
    successThreshold: "1"
  };
  assert.deepEqual(healthCheckFormErrors(valid), {});
  assert.deepEqual(toSaveCheckRequest(valid), {
    type: "http",
    target: "http://127.0.0.1:8080/health",
    periodSeconds: 30,
    timeoutSeconds: 5,
    failureThreshold: 3,
    successThreshold: 1
  });
});

test("planAllowedActions follows backend lifecycle transitions", () => {
  assert.deepEqual(planAllowedActions("DRAFT"), { modify: true, approve: true, reject: true, execute: false, rollback: false });
  assert.deepEqual(planAllowedActions("APPROVED"), { modify: false, approve: false, reject: true, execute: true, rollback: false });
  assert.deepEqual(planAllowedActions("EXECUTED"), { modify: false, approve: false, reject: false, execute: false, rollback: true });
  assert.deepEqual(planAllowedActions("FAILED"), { modify: false, approve: false, reject: false, execute: false, rollback: true });
  assert.deepEqual(planAllowedActions("ROLLED_BACK"), { modify: false, approve: false, reject: false, execute: false, rollback: false });
});

test("agent/collector/enrollment form validations", () => {
  assert.deepEqual(componentChangeErrors(EMPTY_COMPONENT_CHANGE), {});
  assert.ok(componentChangeErrors({ ...EMPTY_COMPONENT_CHANGE, hostPort: "99999" }).hostPort);
  assert.deepEqual(
    toChangeComponentRequest({ ...EMPTY_COMPONENT_CHANGE, image: "img:2", hostPort: "8080", argumentsCsv: "--a" }),
    { image: "img:2", hostPort: 8080, arguments: ["--a"] }
  );
  assert.ok(enrollmentFormErrors("", "0").serverId);
  assert.ok(enrollmentFormErrors("", "0").ttlSeconds);
  assert.deepEqual(enrollmentFormErrors("srv_1", "600"), {});
  assert.ok(enrollFormErrors({ token: "", name: "", container: "" }).token);
  assert.ok(adoptFormErrors({ serverId: "", name: "", container: "" }).container);
  assert.ok(registerCollectorErrors({ serverId: "", integration: "" }).integration);
});

test("application state and error search text come from the raw server text", () => {
  assert.deepEqual(["Up 2 hours", "running", "Exited (1) 3 days ago", "Up 1 hour (Paused)", "Restarting (1)"].map(applicationState), ["Running", "Running", "Stopped", "Other", "Other"]);
  assert.equal(errorSearchText("error # connecting to database after #ms"), "connecting to database after");
});

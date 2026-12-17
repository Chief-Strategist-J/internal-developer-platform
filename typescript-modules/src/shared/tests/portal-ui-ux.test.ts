/**
 * Unit and SSR rendering tests for ConnectInfra, FeatureStatusBadge,
 * StatusTimeline semantic icons/colors, AuditScanReportPanel, and cell() formatting.
 */
import assert from "node:assert/strict";
import test from "node:test";
import React from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { MantineProvider } from "@mantine/core";
import { ConnectInfra } from "../../app/connect-infra";
import { computeFeatureBadge, FeatureStatusBadge } from "../../app/feature-status";
import { AuditScanReportPanel } from "../../features/policy-as-code/ui/policy-as-code.view";
import { theme } from "../theme/theme";
import { AddRecord } from "../ui/add-record";
import { SectionHeader } from "../ui/section-header";
import { StatusTimeline } from "../ui/status-timeline";
import { cell } from "../utils.live";

function renderWithTheme(node: React.ReactElement): string {
  return renderToStaticMarkup(React.createElement(MantineProvider, { theme }, node));
}

test("cell formats objects and arrays as readable text without JSON braces", () => {
  assert.equal(cell({}), "—");
  assert.equal(cell([]), "—");
  assert.equal(cell(["prod", "staging"]), "prod, staging");
  assert.equal(cell(["a", "b", "c", "d"]), "4 items");
  assert.equal(cell([{ id: "1" }, { id: "2" }]), "2 items");
  assert.equal(cell({ gcp: 120, aws: 45 }), "Gcp: 120, Aws: 45");
  assert.equal(cell({ a: 1, b: 2, c: 3, d: 4 }), "A: 1, B: 2, C: 3 (+1 more)");
  assert.equal(cell({ nested: { x: 1 }, empty: null }), "Nested: 1 field");
  assert.ok(!cell({ gcp: 120, nested: { a: 1 } }).includes("{"));
  assert.ok(!cell([{ id: "1" }]).includes("["));
});

test("StatusTimeline renders semantic green/orange/gray/red colors without olive step badges", () => {
  const html = renderWithTheme(
    React.createElement(StatusTimeline, {
      headline: "Readiness",
      items: [
        { title: "Step done", state: "done", detail: "Completed" },
        { title: "Step now", state: "now", detail: "Action needed" },
        { title: "Step todo", state: "todo", detail: "Pending" },
        { title: "Step failed", state: "failed", detail: "Failed" }
      ]
    })
  );

  assert.match(html, /--badge-color:var\(--mantine-color-green-/);
  assert.match(html, /--badge-color:var\(--mantine-color-orange-/);
  assert.match(html, /--badge-color:var\(--mantine-color-gray-/);
  assert.match(html, /--badge-color:var\(--mantine-color-red-/);
  assert.ok(!html.includes("--badge-color:var(--mantine-color-olive-"));
});

test("computeFeatureBadge and FeatureStatusBadge reflect planned, auth, errors, setup, and ready states", () => {
  assert.deepEqual(
    computeFeatureBadge({ planned: true, token: "", loading: false, checks: null, sourcesCount: 0, unset: 0 }),
    { label: "Coming soon", color: "gray" }
  );
  assert.deepEqual(
    computeFeatureBadge({ planned: false, token: "", loading: false, checks: null, sourcesCount: 1, unset: 0 }),
    { label: "Sign in required", color: "yellow" }
  );
  assert.deepEqual(
    computeFeatureBadge({
      planned: false,
      token: "tok",
      loading: false,
      checks: [{ label: "Clusters", count: 0, error: "HTTP 503" }],
      sourcesCount: 1,
      unset: 0
    }),
    { label: "Unavailable", color: "red" }
  );
  assert.deepEqual(
    computeFeatureBadge({
      planned: false,
      token: "tok",
      loading: false,
      checks: [{ label: "Clusters", count: 0 }],
      sourcesCount: 1,
      unset: 0
    }),
    { label: "Needs setup", color: "orange" }
  );
  assert.deepEqual(
    computeFeatureBadge({
      planned: false,
      token: "tok",
      loading: false,
      checks: [{ label: "Clusters", count: 2 }],
      sourcesCount: 1,
      unset: 1
    }),
    { label: "Needs setup", color: "orange" }
  );
  assert.deepEqual(
    computeFeatureBadge({
      planned: false,
      token: "tok",
      loading: false,
      checks: [{ label: "Clusters", count: 2 }],
      sourcesCount: 1,
      unset: 0
    }),
    { label: "Ready", color: "green" }
  );

  const badgeHtml = renderWithTheme(
    React.createElement(FeatureStatusBadge, {
      planned: false,
      token: "tok",
      loading: false,
      checks: [{ label: "Clusters", count: 2 }],
      sourcesCount: 1,
      unset: 0
    })
  );
  assert.match(badgeHtml, /Ready/);
  assert.match(badgeHtml, /data-variant="dot"/);
  assert.match(badgeHtml, /--badge-dot-color:var\(--mantine-color-green-/);
});

test("ConnectInfra renders header trigger button cleanly", () => {
  const html = renderWithTheme(
    React.createElement(ConnectInfra, {
      token: "",
      baseUrl: "",
      onOpenInfra: () => undefined
    })
  );
  assert.match(html, /Connect Infra/);
});

test("AuditScanReportPanel renders findings table without raw JSON and handles empty state", () => {
  const emptyHtml = renderWithTheme(
    React.createElement(AuditScanReportPanel, {
      report: {
        totalWorkloadsScanned: 2,
        totalPoliciesEvaluated: 3,
        findings: [],
        durationMs: 12
      }
    })
  );
  assert.match(emptyHtml, /No policy violations found across scanned workloads/);
  assert.ok(!emptyHtml.includes("<pre"));

  const populatedHtml = renderWithTheme(
    React.createElement(AuditScanReportPanel, {
      report: {
        totalWorkloadsScanned: 1,
        totalPoliciesEvaluated: 2,
        durationMs: 18,
        findings: [
          {
            policyId: "pol-1",
            externalId: "POL-PRIV-01",
            workloadId: "api-server",
            namespace: "prod",
            severity: "CRITICAL",
            enforcement: "CEL",
            message: "Privileged containers are prohibited",
            detectionPair: "runtime-priv"
          }
        ]
      }
    })
  );
  assert.match(populatedHtml, /Severity/);
  assert.match(populatedHtml, /Policy ID/);
  assert.match(populatedHtml, /Workload/);
  assert.match(populatedHtml, /Namespace/);
  assert.match(populatedHtml, /Enforcement point/);
  assert.match(populatedHtml, /Message/);
  assert.match(populatedHtml, /CRITICAL/);
  assert.match(populatedHtml, /pol-1/);
  assert.match(populatedHtml, /api-server/);
  assert.match(populatedHtml, /prod/);
  assert.match(populatedHtml, /CEL/);
  assert.match(populatedHtml, /Privileged containers are prohibited/);
  assert.ok(!populatedHtml.includes('"policyId"'));
});

test("AddRecord separates boolean checkboxes from SimpleGrid without inline style nodes and SectionHeader renders highlighted bar", () => {
  const formHtml = renderWithTheme(
    React.createElement(AddRecord, {
      path: "/api/v1/deployments",
      token: "tok",
      open: true
    })
  );
  assert.match(formHtml, /Optional settings/);
  assert.match(formHtml, /Wait/);
  assert.ok(!formHtml.includes("padding-top:calc(0.5rem"));

  const headerHtml = renderWithTheme(
    React.createElement(SectionHeader, {
      title: "Recent runs",
      count: 3
    })
  );
  assert.match(headerHtml, /--bg-surface-elevated/);
  assert.match(headerHtml, /var\(--color-primary\)/);
});

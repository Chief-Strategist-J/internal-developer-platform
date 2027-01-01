import assert from "node:assert/strict";
import test from "node:test";
import { renderToStaticMarkup } from "react-dom/server";
import { MantineProvider } from "@mantine/core";
import { theme } from "../../../shared/theme/theme";
import { HealthDiagnosticsView } from "../ui/health-diagnostics.view";
import { LogExplorerView } from "../ui/log-explorer.view";
import { MonitoringView } from "../ui/monitoring.view";

const render = (node: React.ReactElement) =>
  renderToStaticMarkup(<MantineProvider theme={theme}>{node}</MantineProvider>);

test("LogExplorerView renders vertical connector rail with single toolbar inside active panel", () => {
  const html = render(<LogExplorerView token="t" baseUrl="" serverOps={<div>Server slot</div>} meshOps={<div>Mesh slot</div>} />);
  assert.ok(html.includes("connector-tabs"));
  assert.ok(html.includes("connector-rail"));
  assert.ok(html.includes('aria-label="Observability sections"'));
  assert.ok(html.includes('data-orientation="vertical"'));
  assert.ok(!html.includes("portal-tabs-list"));
  assert.ok(html.includes(">Overview<"));
  assert.ok(html.indexOf(">Overview<") < html.indexOf(">Logs<"));
  assert.ok(html.includes('aria-label="Overview time range"'));
  assert.equal((html.match(/aria-label="Time range"/g) ?? []).length, 0);
  assert.ok(html.includes(">Logs<"));
  assert.ok(html.includes(">Compare<"));
  assert.ok(html.includes(">Explore<"));
  assert.ok(html.includes(">Signals<"));
  assert.ok(html.includes(">Monitoring<"));
  assert.ok(html.includes(">Health &amp; Diagnostics<"));
  assert.ok(html.includes(">Dashboards &amp; Alerts<"));
  assert.ok(html.includes(">Servers &amp; Agents<"));
  assert.ok(html.includes(">Mesh<"));
  assert.ok(html.indexOf('aria-label="Observability sections"') < html.indexOf('aria-label="Overview time range"'));
});

test("LogExplorerView renders Servers & Agents and Mesh tabs only when slots are provided", () => {
  const withoutSlots = render(<LogExplorerView token="t" baseUrl="" />);
  assert.ok(!withoutSlots.includes(">Servers &amp; Agents<"));
  assert.ok(!withoutSlots.includes(">Mesh<"));

  const withMesh = render(<LogExplorerView token="t" baseUrl="" meshOps={<div>Mesh slot</div>} />);
  assert.ok(!withMesh.includes(">Servers &amp; Agents<"));
  assert.ok(withMesh.includes(">Mesh<"));

  const withServers = render(<LogExplorerView token="t" baseUrl="" serverOps={<div>Server slot</div>} />);
  assert.ok(withServers.includes(">Servers &amp; Agents<"));
  assert.ok(!withServers.includes(">Mesh<"));
});

test("HealthDiagnosticsView renders Platform probes tab only when platformHealth is provided", () => {
  const withoutProbes = render(<HealthDiagnosticsView token="t" baseUrl="" />);
  assert.ok(!withoutProbes.includes("Platform probes"));

  const withProbes = render(<HealthDiagnosticsView token="t" baseUrl="" platformHealth={<div>Probes slot</div>} />);
  assert.ok(withProbes.includes("Platform probes"));
});

test("MonitoringView includes clarifying platform monitoring subtitle", () => {
  const html = render(<MonitoringView token="t" baseUrl="" />);
  assert.ok(html.includes("Platform monitoring"));
  assert.ok(html.includes("Platform metrics, alerts, coverage, and retention"));
});

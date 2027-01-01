import assert from "node:assert/strict";
import test from "node:test";
import { renderToStaticMarkup } from "react-dom/server";
import { MantineProvider } from "@mantine/core";
import { ConnectorsViewComponent } from "../ui/infrastructure-as-code.connectors.view";

const baseProps = {
  token: "tok-1",
  baseUrl: "",
  onSignIn: () => undefined
};

function render(node: React.ReactNode): string {
  return renderToStaticMarkup(<MantineProvider>{node}</MantineProvider>);
}

test("ConnectorsViewComponent keeps base props backward-compatible with only the cloud providers", () => {
  const html = render(<ConnectorsViewComponent {...baseProps} />);
  assert.ok(html.includes("Connectors"));
  assert.ok(html.includes("connector-tabs"));
  assert.ok(html.includes("connector-rail"));
  assert.ok(!html.includes("portal-tabs-list"));
  assert.ok(html.includes("Choose what you want to connect: cloud accounts and HTTP services."));
  assert.ok(html.includes("Amazon Web Services") && html.includes("HTTP service"));
  assert.ok(!html.includes("SSH servers"));
  assert.ok(!html.includes("Monitoring sources"));
  assert.ok(html.includes("Add a connection"));
  assert.ok(html.includes("No connections yet"));
  assert.ok(html.includes("Approvals and allowed hosts"));
});

test("ConnectorsViewComponent renders category tabs for servers and monitoring slots and defaults to Cloud & HTTP", () => {
  const html = render(
    <ConnectorsViewComponent
      {...baseProps}
      servers={<div data-slot="servers">SSH server panel</div>}
      monitoring={<div data-slot="monitoring">Monitoring source panel</div>}
    />
  );
  assert.ok(
    html.includes("Choose what you want to connect: cloud accounts and HTTP services, SSH servers, or monitoring sources.")
  );
  assert.ok(html.includes("Amazon Web Services") && html.includes("HTTP service"));
  assert.ok(html.includes("SSH servers"));
  assert.ok(html.includes("Monitoring sources"));
  assert.ok(html.includes("Add a connection"));
  assert.ok(!html.includes("SSH server panel"));
  assert.ok(!html.includes("Monitoring source panel"));
});

test("ConnectorsViewComponent scopes Add a connection strictly to Cloud & HTTP when viewing SSH servers or Monitoring sources", () => {
  const serversHtml = render(
    <ConnectorsViewComponent
      {...baseProps}
      servers={<div>SSH server panel</div>}
      monitoring={<div>Monitoring source panel</div>}
      defaultCategory="servers"
    />
  );
  assert.ok(serversHtml.includes("SSH server panel"));
  assert.ok(serversHtml.includes("Connect SSH servers for private server deployments."));
  assert.ok(!serversHtml.includes("Add a connection"));
  assert.ok(!serversHtml.includes("Monitoring source panel"));

  const monitoringHtml = render(
    <ConnectorsViewComponent
      {...baseProps}
      servers={<div>SSH server panel</div>}
      monitoring={<div>Monitoring source panel</div>}
      defaultCategory="monitoring"
    />
  );
  assert.ok(monitoringHtml.includes("Monitoring source panel"));
  assert.ok(monitoringHtml.includes("Connect external metrics, logs, and tracing sources for observability."));
  assert.ok(!monitoringHtml.includes("Add a connection"));
  assert.ok(!monitoringHtml.includes("SSH server panel"));
});

test("ConnectorsViewComponent falls back to Cloud & HTTP when defaultCategory is unavailable", () => {
  const html = render(<ConnectorsViewComponent {...baseProps} defaultCategory="monitoring" />);
  assert.ok(html.includes("Add a connection"));
  assert.ok(html.includes("No connections yet"));
});

test("ConnectorsViewComponent renders extraCategories after built-ins and ignores duplicate built-in values", () => {
  const html = render(
    <ConnectorsViewComponent
      {...baseProps}
      servers={<div>SSH server panel</div>}
      extraCategories={[
        { value: "cloud", label: "Duplicate Cloud", content: <div>Should be ignored</div> },
        { value: "webhooks", label: "Webhooks", description: "Connect outbound webhook targets.", content: <div>Webhook panel</div> }
      ]}
      defaultCategory="webhooks"
    />
  );
  assert.ok(!html.includes("Duplicate Cloud"));
  assert.ok(!html.includes("Should be ignored"));
  assert.ok(html.includes("Webhooks"));
  assert.ok(html.includes("Connect outbound webhook targets."));
  assert.ok(html.includes("Webhook panel"));
  assert.ok(!html.includes("Add a connection"));

  const sshIdx = html.indexOf("SSH servers");
  const webhookIdx = html.indexOf("Webhooks");
  assert.ok(sshIdx > -1 && webhookIdx > sshIdx);
});

test("ConnectorsViewComponent supports optional phrase on extraCategories for 5-tab subtitles", () => {
  const html = render(
    <ConnectorsViewComponent
      {...baseProps}
      servers={<div>SSH server panel</div>}
      monitoring={<div>Monitoring source panel</div>}
      extraCategories={[
        { value: "git", label: "Git providers", phrase: "Git providers", description: "Connect Git providers.", content: <div>Git panel</div> },
        { value: "docker", label: "Docker hosts", phrase: "Docker hosts", description: "Connect Docker hosts.", content: <div>Docker panel</div> }
      ]}
    />
  );
  assert.ok(
    html.includes("Choose what you want to connect: cloud accounts and HTTP services, SSH servers, monitoring sources, Git providers, or Docker hosts.")
  );
  assert.ok(html.includes("Git providers"));
  assert.ok(html.includes("Docker hosts"));
});

test("ConnectorsViewComponent requires sign-in when token is empty", () => {
  const html = render(<ConnectorsViewComponent {...baseProps} token="" servers={<div>SSH server panel</div>} />);
  assert.ok(html.includes("Connectors"));
  assert.ok(!html.includes("SSH server panel"));
  assert.ok(!html.includes("portal-tabs-list"));
});

import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import test from "node:test";
import { renderToStaticMarkup } from "react-dom/server";
import { MantineProvider } from "@mantine/core";
import { ServerObservabilityPanel } from "../ui/server-observability-panel";

test("ServerObservabilityPanel renames monitoring tab to Host monitoring plans and exposes Server logs tab", () => {
  const html = renderToStaticMarkup(
    <MantineProvider>
      <ServerObservabilityPanel token="tok-1" baseUrl="" onSignIn={() => undefined} />
    </MantineProvider>
  );
  assert.ok(html.includes("Host monitoring plans"));
  assert.ok(html.includes("Server logs"));
  assert.ok(!html.includes(">Monitoring plans<"));
});

test("ServerConnections no longer imports or renders ServerLogs or View logs toggle", () => {
  const filePath = path.resolve(process.cwd(), "src", "features", "server-deployment", "ui", "server-connections.tsx");
  const source = fs.readFileSync(filePath, "utf-8");
  assert.ok(!source.includes("ServerLogs"));
  assert.ok(!source.includes("toggleLogs"));
  assert.ok(!source.includes("setCollectLogs"));
  assert.ok(!source.includes("View logs"));
});

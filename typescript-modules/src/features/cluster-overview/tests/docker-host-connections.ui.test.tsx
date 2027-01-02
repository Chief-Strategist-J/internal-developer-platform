import assert from "node:assert/strict";
import test from "node:test";
import React from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { MantineProvider } from "@mantine/core";
import { theme } from "../../../shared/theme/theme";
import { ClusterOverviewView, DockerHostConnectionsPanel, DockerHostTab } from "../index";

const render = (node: React.ReactElement) =>
  renderToStaticMarkup(React.createElement(MantineProvider, { theme }, node));

test("cluster-overview index exports ClusterOverviewView, DockerHostTab, and DockerHostConnectionsPanel", () => {
  assert.equal(typeof ClusterOverviewView, "function");
  assert.equal(typeof DockerHostTab, "function");
  assert.equal(typeof DockerHostConnectionsPanel, "function");
});

test("DockerHostConnectionsPanel prompts sign-in when token is empty", () => {
  const html = render(React.createElement(DockerHostConnectionsPanel, { token: "", baseUrl: "", onSignIn: () => undefined }));
  assert.ok(html.includes("Sign in to manage Docker host connections"));
});

test("DockerHostConnectionsPanel renders only host registration controls without container/network/volume/image tabs", () => {
  const html = render(React.createElement(DockerHostConnectionsPanel, { token: "tok", baseUrl: "" }));
  assert.ok(html.includes("Register host"));
  assert.ok(html.includes("Docker host"));
  assert.ok(!html.includes(">Containers<"));
  assert.ok(!html.includes(">Networks<"));
  assert.ok(!html.includes(">Volumes<"));
  assert.ok(!html.includes(">Images<"));
  assert.ok(!html.includes(">Settings<"));
});

test("DockerHostTab shows optional Connectors hint only when onOpenConnectors is supplied", () => {
  const withoutHint = render(React.createElement(DockerHostTab, { token: "tok", baseUrl: "" }));
  assert.ok(!withoutHint.includes("Open Connectors"));

  const withHint = render(React.createElement(DockerHostTab, { token: "tok", baseUrl: "", onOpenConnectors: () => undefined }));
  assert.ok(withHint.includes("Open Connectors"));
  assert.ok(withHint.includes("Containers"));
});

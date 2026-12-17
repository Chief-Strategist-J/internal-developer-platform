import assert from "node:assert/strict";
import test from "node:test";
import React from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { MantineProvider } from "@mantine/core";
import { type Connection, type Repository } from "../../source-control-integration/index";
import {
  IAC_REQUIRED_PURPOSE,
  IAC_SERVICE_REF,
  IaCSourceControlPanel,
  InfrastructureAsCodeViewComponent,
  buildIaCRepositoryDraft,
  isIaCSupportedProvider,
  summarizeIaCScmAvailability,
  validateIaCRepositoryInput
} from "../ui/infrastructure-as-code.view";

const githubActive: Connection = {
  publicId: "scn_gh",
  name: "corp-github",
  providerType: "github",
  baseUrl: "https://api.github.com",
  authScheme: "token",
  state: "ACTIVE",
  scopes: ["read", "write-branch", "open-pr"],
  lastVerifiedAt: "2026-01-01T00:00:00Z",
  version: "1"
};

const gitlabActive: Connection = {
  publicId: "scn_gl",
  name: "corp-gitlab",
  providerType: "gitlab",
  baseUrl: "https://gitlab.com/api/v4",
  authScheme: "token",
  state: "ACTIVE",
  scopes: ["read", "write-branch"],
  lastVerifiedAt: "2026-01-01T00:00:00Z",
  version: "1"
};

const gitlabSuspended: Connection = {
  ...gitlabActive,
  publicId: "scn_gl_susp",
  name: "old-gitlab",
  state: "SUSPENDED"
};

const iacRepo: Repository = {
  publicId: "scr_iac",
  connectionId: "scn_gl",
  owner: "platform/infra",
  name: "stacks",
  defaultBranch: "main",
  serviceRef: IAC_SERVICE_REF,
  purposes: [IAC_REQUIRED_PURPOSE],
  capabilities: [IAC_REQUIRED_PURPOSE],
  branchPolicy: "pr-only",
  webhookStatus: "active",
  state: "ACTIVE",
  version: "1"
};

test("isIaCSupportedProvider allows github and gitlab only", () => {
  assert.equal(isIaCSupportedProvider("github"), true);
  assert.equal(isIaCSupportedProvider("gitlab"), true);
  assert.equal(isIaCSupportedProvider("bitbucket"), false);
  assert.equal(isIaCSupportedProvider("gitea"), false);
});

test("summarizeIaCScmAvailability checks active GitHub/GitLab connections and write-branch IaC repositories", () => {
  const empty = summarizeIaCScmAvailability([], []);
  assert.equal(empty.githubActive, false);
  assert.equal(empty.gitlabActive, false);
  assert.equal(empty.ready, false);

  const notReady = summarizeIaCScmAvailability([githubActive, gitlabSuspended], [iacRepo]);
  assert.equal(notReady.githubActive, true);
  assert.equal(notReady.gitlabActive, false);
  assert.equal(notReady.ready, false);

  const ready = summarizeIaCScmAvailability([githubActive, gitlabActive], [iacRepo]);
  assert.equal(ready.githubActive, true);
  assert.equal(ready.gitlabActive, true);
  assert.equal(ready.iacRepositories.length, 1);
  assert.equal(ready.activeIacRepositories.length, 1);
  assert.equal(ready.ready, true);
});

test("buildIaCRepositoryDraft sets infrastructure-as-code serviceRef and write-branch purpose", () => {
  assert.deepEqual(
    buildIaCRepositoryDraft({
      connectionId: " scn_gl ",
      owner: " platform/infra ",
      name: " stacks ",
      branchPolicy: "pr-only"
    }),
    {
      connectionId: "scn_gl",
      owner: "platform/infra",
      name: "stacks",
      serviceRef: "infrastructure-as-code",
      purposes: ["write-branch"],
      branchPolicy: "pr-only"
    }
  );
});

test("validateIaCRepositoryInput validates connection state, scopes, and GitLab nested owner paths", () => {
  const validGitLab = validateIaCRepositoryInput(
    { connectionId: "scn_gl", owner: "platform/infra", name: "stacks", branchPolicy: "pr-only" },
    [githubActive, gitlabActive]
  );
  assert.deepEqual(validGitLab, {});

  const suspendedErr = validateIaCRepositoryInput(
    { connectionId: "scn_gl_susp", owner: "platform", name: "stacks", branchPolicy: "pr-only" },
    [gitlabSuspended]
  );
  assert.ok(suspendedErr.connectionId);

  const readOnlyConn: Connection = { ...githubActive, publicId: "scn_ro", scopes: ["read"] };
  const scopeErr = validateIaCRepositoryInput(
    { connectionId: "scn_ro", owner: "acme", name: "infra", branchPolicy: "pr-only" },
    [readOnlyConn]
  );
  assert.ok(scopeErr.connectionId);

  const badNames = validateIaCRepositoryInput(
    { connectionId: "scn_gh", owner: "../bad", name: "bad/name", branchPolicy: "pr-only" },
    [githubActive]
  );
  assert.ok(badNames.owner);
  assert.ok(badNames.name);
});

test("IaCSourceControlPanel and InfrastructureAsCodeViewComponent render GitHub/GitLab status and IaC registration form", () => {
  const noConnHtml = renderToStaticMarkup(
    <MantineProvider>
      <IaCSourceControlPanel
        connections={[]}
        iacRepos={[]}
        busy={false}
        onVerify={() => undefined}
        onRegister={async () => true}
      />
    </MantineProvider>
  );
  assert.ok(noConnHtml.includes("Source control &amp; IaC repository"));
  assert.ok(noConnHtml.includes("Repository required"));
  assert.ok(noConnHtml.includes("GitHub: Not connected"));
  assert.ok(noConnHtml.includes("GitLab: Not connected"));
  assert.ok(noConnHtml.includes("Register IaC repository"));

  const readyHtml = renderToStaticMarkup(
    <MantineProvider>
      <IaCSourceControlPanel
        connections={[githubActive, gitlabActive]}
        iacRepos={[iacRepo]}
        busy={false}
        onVerify={() => undefined}
        onRegister={async () => true}
      />
    </MantineProvider>
  );
  assert.ok(readyHtml.includes("Ready"));
  assert.ok(readyHtml.includes("GitHub: Active"));
  assert.ok(readyHtml.includes("GitLab: Active"));
  assert.ok(readyHtml.includes("platform/infra/stacks"));
  assert.ok(readyHtml.includes("infrastructure-as-code"));
  assert.ok(readyHtml.includes("write-branch"));

  const viewHtml = renderToStaticMarkup(
    <MantineProvider>
      <InfrastructureAsCodeViewComponent token="tok-1" baseUrl="" onSignIn={() => undefined} />
    </MantineProvider>
  );
  assert.ok(viewHtml.includes("Source control &amp; IaC repository"));
  assert.ok(viewHtml.includes("Plan &amp; request infrastructure run"));
});

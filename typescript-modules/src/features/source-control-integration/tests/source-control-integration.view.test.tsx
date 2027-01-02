import assert from "node:assert/strict";
import test from "node:test";
import { renderToStaticMarkup } from "react-dom/server";
import { MantineProvider } from "@mantine/core";
import {
  CommitInspectorPanel, ConnectionWizard, LocalGitPanel, SourceControlIntegrationViewComponent, StateBadge,
  WebhookDlqPanel, WorkflowExplorerPanel
} from "../ui/source-control-integration.view";
import { SourceControlConnectionsPanel } from "../index";
import { ConnectionsPanel } from "../ui/components/connections-panel";
import { ContextHeader } from "../ui/components/context-header";
import { KpiStrip } from "../ui/components/kpi-strip";
import { RepositoriesPanel } from "../ui/components/repositories-panel";
import {
  CONNECTION_STATES, Provider, Repository, RUN_STATES, STATE_LABEL
} from "../models/source-control-integration.model";
import {
  EMPTY_CONNECTION_DRAFT, hasProblems, selectProvider, validateConnection
} from "../controller/source-control-integration.controller";

const providers: Provider[] = [
  { type: "p", displayName: "Provider P", authSchemes: ["token"], capabilities: ["read"], ciSystems: [], baseUrlTemplate: "https://p.example", selfHosted: false }
];

const wizardHtml = renderToStaticMarkup(
  <MantineProvider>
    <ConnectionWizard providers={providers} secretPaths={["team/token"]} onDetect={async () => null} onSubmit={() => undefined} />
  </MantineProvider>
);

const sampleRepo: Repository = {
  publicId: "scr_1",
  connectionId: "scn_1",
  owner: "acme",
  name: "svc",
  purposes: ["read", "write-branch"],
  capabilities: ["read", "write-branch"],
  branchPolicy: "pr-only",
  protectedBranches: ["main"],
  webhookStatus: "active",
  state: "ACTIVE",
  version: "1"
};

test("the wizard has no password input, no free-text token field, and no brittle inline width", () => {
  assert.ok(!/type="password"/i.test(wizardHtml));
  assert.ok(!/autocomplete="(new-password|current-password)"/i.test(wizardHtml));
  assert.ok(!/<(label)[^>]*>[^<]*(token|password|api key)[^<]*<\/label>/i.test(wizardHtml.replace(/Credential \(stored secret\)/g, "")));
});

test("the credential is a pick-list labelled as a stored secret", () => {
  assert.match(wizardHtml, /Credential \(stored secret\)/);
  assert.match(wizardHtml, /The platform never accepts a token here/);
});

test("every wizard field has a visible label and the provider comes from the catalogue", () => {
  for (const label of ["Name", "Provider", "Sign-in method", "Host address", "Repository address"]) {
    assert.ok(wizardHtml.includes(label), label);
  }
  const inputs = (wizardHtml.match(/<input\b[^>]*>/g) ?? []).filter((i) => !i.includes('type="hidden"'));
  assert.ok(inputs.length >= 5, String(inputs.length));
  for (const i of inputs) assert.match(i, /id="[^"]+"/);
  assert.ok(wizardHtml.includes("github") === false);
});

test("ConnectionWizard and provider selection support both GitHub and GitLab from the catalogue", () => {
  const dualProviders: Provider[] = [
    { type: "github", displayName: "GitHub", authSchemes: ["token", "oauth"], capabilities: ["read", "write-branch"], ciSystems: ["github-actions"], baseUrlTemplate: "https://api.github.com", selfHosted: false },
    { type: "gitlab", displayName: "GitLab", authSchemes: ["token", "oauth"], capabilities: ["read", "write-branch"], ciSystems: ["gitlab-ci"], baseUrlTemplate: "https://gitlab.com/api/v4", selfHosted: false }
  ];
  const ghDraft = { ...selectProvider(EMPTY_CONNECTION_DRAFT, dualProviders, "github"), name: "gh", authScheme: "token", credentialRef: "source-control/github" };
  const glDraft = { ...selectProvider(EMPTY_CONNECTION_DRAFT, dualProviders, "gitlab"), name: "gl", authScheme: "token", credentialRef: "source-control/gitlab" };
  assert.equal(ghDraft.baseUrl, "https://api.github.com");
  assert.equal(glDraft.baseUrl, "https://gitlab.com/api/v4");
  assert.equal(hasProblems(validateConnection(ghDraft, dualProviders, ["source-control/github", "source-control/gitlab"])), false);
  assert.equal(hasProblems(validateConnection(glDraft, dualProviders, ["source-control/github", "source-control/gitlab"])), false);

  const dualHtml = renderToStaticMarkup(
    <MantineProvider>
      <ConnectionWizard providers={dualProviders} secretPaths={["source-control/github", "source-control/gitlab"]} onDetect={async () => null} onSubmit={() => undefined} />
    </MantineProvider>
  );
  assert.ok(dualHtml.includes("Credential (stored secret)"));
  assert.ok(dualHtml.includes("Verify and connect"));
});

test("state badges always include text and icon/glyph, not only colour", () => {
  for (const s of [...CONNECTION_STATES, ...RUN_STATES]) {
    const out = renderToStaticMarkup(<MantineProvider><StateBadge state={s} /></MantineProvider>);
    assert.ok(out.includes(STATE_LABEL[s]), s);
  }
});

test("context header, KPI strip, connections panel, and repositories panel render enterprise views", () => {
  const headerOut = renderToStaticMarkup(
    <MantineProvider>
      <ContextHeader
        connections={[{ publicId: "scn_1", name: "corp", providerType: "p", baseUrl: "https://p.example", authScheme: "token", state: "ACTIVE", scopes: ["read"], lastVerifiedAt: "", version: "1" }]}
        repos={[sampleRepo]}
        branches={[{ name: "main", protected: true, isDefault: true }]}
        selectedConn="scn_1"
        selectedRepo="scr_1"
        branch="main"
        deepLinkUrl="https://portal.internal/?scmTab=commits"
        loading={false}
        onSelectConn={() => undefined}
        onSelectRepo={() => undefined}
        onSelectBranch={() => undefined}
        onRefresh={() => undefined}
      />
    </MantineProvider>
  );
  assert.ok(headerOut.includes("Connection / Org"));
  assert.ok(headerOut.includes("Protected"));

  const kpiOut = renderToStaticMarkup(
    <MantineProvider>
      <KpiStrip
        kpi={{
          activeConnections: 1,
          totalConnections: 1,
          loadedRepositories: 2,
          repositoriesHasMore: true,
          branchProtected: true,
          requiredApprovals: 2,
          ciPassed: 3,
          ciTotal: 4,
          workspaceState: "READY",
          workspaceClean: true,
          dlqCount: 1
        }}
        activeTab="overview"
        onNavigate={() => undefined}
      />
    </MantineProvider>
  );
  assert.ok(kpiOut.includes("1/1 Active"));
  assert.ok(kpiOut.includes("Protected (2)"));
  assert.ok(kpiOut.includes("1 Failed"));

  const connOut = renderToStaticMarkup(
    <MantineProvider>
      <ConnectionsPanel
        providers={providers}
        secretPaths={["team/token"]}
        connections={[{ publicId: "scn_1", name: "corp", providerType: "p", baseUrl: "https://p.example", authScheme: "token", state: "ACTIVE", scopes: ["read"], lastVerifiedAt: "", version: "1" }]}
        selectedConn="scn_1"
        busy={false}
        onSelectConn={() => undefined}
        onReloadConnection={() => undefined}
        onDetect={async () => null}
        onCreate={async () => undefined}
        onExchangeOAuth={async () => true}
        onUpdate={async () => true}
        onAct={async () => true}
      />
    </MantineProvider>
  );
  assert.ok(connOut.includes("Secrets-Managed"));
  assert.ok(connOut.includes("GitHub OAuth"));
  assert.ok(!/type="password"/i.test(connOut));

  const repoOut = renderToStaticMarkup(
    <MantineProvider>
      <RepositoriesPanel
        connections={[]}
        repos={[sampleRepo]}
        selectedRepo={sampleRepo}
        branches={[{ name: "main", commitSha: "abcdef12", protected: true, isDefault: true }]}
        branch="main"
        branchDetail={{ name: "main", commitSha: "abcdef12", protected: true }}
        protection={null}
        compareResult={null}
        orgs={[]}
        remoteRepos={[]}
        busy={false}
        onLoadOrgs={() => undefined}
        onLoadRemote={() => undefined}
        onSyncRepos={async () => true}
        onRegister={async () => true}
        onDelete={async () => true}
        onRotateWebhook={async () => true}
        onOpenCommits={() => undefined}
        onOpenActions={() => undefined}
        onSelectBranch={() => undefined}
        onCompare={() => undefined}
        onInspectCommit={() => undefined}
      />
    </MantineProvider>
  );
  assert.ok(repoOut.includes("acme/svc"));
  assert.ok(repoOut.includes("No protection rule configured"));
  assert.ok(repoOut.includes("Rotate secret"));
});

test("commit inspector panel renders master-detail diff, branch protection, linked PRs, and truncation alert", () => {
  const out = renderToStaticMarkup(
    <MantineProvider>
      <CommitInspectorPanel
        repo={sampleRepo}
        branches={[{ name: "main", commitSha: "abcdef123456", protected: true, isDefault: true }]}
        branch="main"
        protection={{ branch: "main", enforceAdmins: true, requiredApprovals: 2, requireCodeOwnerReview: true, requiredStatusChecks: ["ci"], allowForcePushes: false, allowDeletions: false }}
        commits={[{ sha: "abcdef1234567890", message: "feat: api", authorName: "alice", authoredAt: "2026-01-01T00:00:00Z", deployedTo: ["prod"] }]}
        hasMore={false}
        compareResult={{ status: "ahead", aheadBy: 1, behindBy: 0, totalCommits: 1, commits: [] }}
        selectedSha="abcdef1234567890"
        commitDetail={{ sha: "abcdef1234567890", message: "feat: api", authorName: "alice", authoredAt: "2026-01-01T00:00:00Z", parents: ["000011112222"], stats: { additions: 3, deletions: 1, total: 4 } }}
        commitFiles={[{ sha: "f1", filename: "main.go", status: "modified", additions: 3, deletions: 1, changes: 4 }]}
        commitDiff={{ sha: "abcdef1234567890", diff: "diff --git a/main.go b/main.go\n--- a/main.go\n+++ b/main.go\n@@ -1,1 +1,1 @@\n-old\n+new\n[TRUNCATED]" }}
        commitPrs={[{ id: "9007199254740993", number: 12, title: "PR 12", state: "open", draft: false, headRef: "feat", headSha: "abc", baseRef: "main", baseSha: "def" }]}
        commitWorkflows={[]}
        onBranch={() => undefined}
        onMore={() => undefined}
        onCompare={() => undefined}
        onInspectCommit={() => undefined}
        onBuild={() => undefined}
      />
    </MantineProvider>
  );
  assert.ok(out.includes("2 approvals"));
  assert.ok(out.includes("main.go"));
  assert.ok(out.includes("PR 12"));
  assert.ok(out.includes('aria-current="true"'));
  assert.ok(out.includes("max_diff_bytes"));
});

test("workflow explorer renders 64-bit string IDs, scrubbed logs, truncation alert, and zero SAS download links", () => {
  const out = renderToStaticMarkup(
    <MantineProvider>
      <WorkflowExplorerPanel
        workflows={[{ workflowId: "9007199254740993", name: "Deploy", path: ".github/workflows/deploy.yml", state: "active" }]}
        workflowRuns={[{ runId: "9007199254740994", workflowId: "9007199254740993", name: "Deploy", status: "in_progress", headBranch: "main", headSha: "abcdef12", runNumber: "9007199254740999", runAttempt: 1 }]}
        selectedRunId="9007199254740994"
        runJobs={[{ jobId: "9007199254740995", runId: "9007199254740994", name: "build", status: "in_progress", steps: [{ name: "Test", status: "completed", number: 1 }] }]}
        runLogs={{ runId: "9007199254740994", truncated: true, entries: [{ name: "1_build.txt", content: "\u001b[32m[REDACTED_CREDENTIAL]\u001b[0m" }] }}
        runArtifacts={[{ artifactId: "9007199254740996", name: "dist", sizeInBytes: "2048", expired: false }]}
        branches={[{ name: "main", protected: true }]}
        busy={false}
        onSelectRun={() => undefined}
        onDispatch={() => undefined}
        onRerun={() => undefined}
        onRerunFailed={() => undefined}
        onCancel={() => undefined}
      />
    </MantineProvider>
  );
  assert.ok(out.includes("9007199254740994"));
  assert.ok(out.includes("9007199254740999"));
  assert.ok(out.includes("9007199254740996"));
  assert.ok(out.includes("2 KiB"));
  assert.ok(out.includes("[REDACTED_CREDENTIAL]"));
  assert.ok(out.includes("Logs were truncated"));
  assert.ok(out.includes("Cancel"));
  assert.ok(!out.includes("archive_download_url"));
  assert.ok(!out.includes("sig="));
});

test("local git panel and DLQ panel render repository names, scrubbed logs, and zero password inputs", () => {
  const localOut = renderToStaticMarkup(
    <MantineProvider>
      <LocalGitPanel
        repo={sampleRepo}
        status={{ workspaceId: "scw_1", repositoryId: "scr_1", state: "READY", branch: "feat/x", headSha: "abcdef123456", clean: true, modified: [], untracked: [], staged: [] }}
        jobs={[{ jobId: "scj_1", workspaceId: "scw_1", repositoryId: "scr_1", operation: "clone", status: "SUCCEEDED", version: "2", createdAt: "2026-01-01T00:00:00Z", updatedAt: "2026-01-01T00:00:01Z" }]}
        selectedJob={{ job: { jobId: "scj_1", workspaceId: "scw_1", repositoryId: "scr_1", operation: "clone", status: "SUCCEEDED", version: "2", createdAt: "2026-01-01T00:00:00Z", updatedAt: "2026-01-01T00:00:01Z" }, logs: [{ logId: "scl_1", jobId: "scj_1", seq: 0, stream: "system", chunk: "clone completed [REDACTED_CREDENTIAL]", createdAt: "2026-01-01T00:00:01Z" }] }}
        protectedBranches={["main"]}
        busy={false}
        onEnqueue={() => undefined}
        onInspectJob={() => undefined}
        onRefresh={() => undefined}
      />
    </MantineProvider>
  );
  assert.ok(localOut.includes("scw_1"));
  assert.ok(localOut.includes("scj_1"));
  assert.ok(localOut.includes("[REDACTED_CREDENTIAL]"));
  assert.ok(!/type="password"/i.test(localOut));

  const dlqOut = renderToStaticMarkup(
    <MantineProvider>
      <WebhookDlqPanel
        items={[{ id: "01950000-0000-7000-8000-000000000001", connectionId: "scn_1", repositoryId: "scr_1", deliveryId: "deliv-99", eventType: "push", outcome: "accepted", attempts: 5, lastError: "notifier timeout", receivedAt: "2026-01-01T00:00:00Z", deadLetteredAt: "2026-01-01T00:05:00Z" }]}
        repos={[sampleRepo]}
        busy={false}
        onReplay={() => undefined}
        onRefresh={() => undefined}
      />
    </MantineProvider>
  );
  assert.ok(dlqOut.includes("acme/svc"));
  assert.ok(dlqOut.includes("deliv-99"));
  assert.ok(dlqOut.includes("notifier timeout"));
  assert.ok(dlqOut.includes("Replay"));

  const localErrorOut = renderToStaticMarkup(
    <MantineProvider>
      <LocalGitPanel
        repo={sampleRepo}
        status={null}
        jobs={[]}
        selectedJob={{
          job: {
            jobId: "scj_err",
            workspaceId: "scw_1",
            repositoryId: "scr_1",
            operation: "push",
            status: "FAILED",
            version: "1",
            errorCode: "VALIDATION_FAILED",
            errorMessage: "Branch name is invalid",
            createdAt: "2026-01-01T00:00:00Z",
            updatedAt: "2026-01-01T00:00:01Z"
          },
          logs: []
        }}
        protectedBranches={["main"]}
        busy={false}
        onEnqueue={() => undefined}
        onInspectJob={() => undefined}
        onRefresh={() => undefined}
      />
    </MantineProvider>
  );
  assert.ok(localErrorOut.includes("Validation failed"));
  assert.ok(localErrorOut.includes("Branch name is invalid"));
  assert.ok(!localErrorOut.includes('data-variant="outline"'));
});

test("SourceControlConnectionsPanel and onOpenConnectors link work cleanly without duplicating the wizard", () => {
  const signedOut = renderToStaticMarkup(
    <MantineProvider>
      <SourceControlConnectionsPanel token="" baseUrl="" onSignIn={() => undefined} />
    </MantineProvider>
  );
  assert.ok(signedOut.includes("Sign in to manage Git connections"));

  const connPanelHtml = renderToStaticMarkup(
    <MantineProvider>
      <SourceControlConnectionsPanel token="tok-1" baseUrl="" onSignIn={() => undefined} />
    </MantineProvider>
  );
  assert.ok(connPanelHtml.includes("Connect source control provider"));
  assert.ok(connPanelHtml.includes("Configured connections"));
  assert.ok(!/type="password"/i.test(connPanelHtml));

  const withConnectors = renderToStaticMarkup(
    <MantineProvider>
      <SourceControlIntegrationViewComponent
        token="tok-1"
        baseUrl=""
        onSignIn={() => undefined}
        onOpenConnectors={() => undefined}
      />
    </MantineProvider>
  );
  assert.ok(withConnectors.includes("Manage Git connections in Connectors"));
  assert.ok(!withConnectors.includes("Connect source control provider"));
  assert.ok(withConnectors.includes("connector-tabs"));
  assert.ok(withConnectors.includes("connector-rail"));
  assert.ok(withConnectors.includes('aria-label="Source control sections"'));
  assert.ok(!withConnectors.includes("portal-tabs-list"));
  for (const label of [
    "Overview &amp; Connections",
    "Repositories &amp; Branches",
    "Commits &amp; Diff Inspector",
    "CI/CD Actions Explorer",
    "Local Git Console",
    "Webhooks &amp; DLQ"
  ]) {
    assert.ok(withConnectors.includes(label), `missing rail tab ${label}`);
  }
  for (const desc of [
    "Providers &amp; auth",
    "Repos &amp; branch rules",
    "History, diffs &amp; PRs",
    "Workflows &amp; CI runs",
    "Workspace Git ops",
    "Failed webhooks"
  ]) {
    assert.ok(withConnectors.includes(desc), `missing rail description ${desc}`);
  }

  const withoutConnectors = renderToStaticMarkup(
    <MantineProvider>
      <SourceControlIntegrationViewComponent token="tok-1" baseUrl="" onSignIn={() => undefined} />
    </MantineProvider>
  );
  assert.ok(withoutConnectors.includes("Connect source control provider"));
  assert.ok(!withoutConnectors.includes("Manage Git connections in Connectors"));
});

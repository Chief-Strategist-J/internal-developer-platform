import assert from "node:assert/strict";
import test from "node:test";
import React from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { MantineProvider } from "@mantine/core";
import {
  CommitInspectorPanel, ConnectionWizard, LocalGitPanel, StateBadge, WebhookDlqPanel, WorkflowExplorerPanel
} from "../ui/source-control-integration.view";
import { Provider, Repository, STATE_LABEL, CONNECTION_STATES, RUN_STATES } from "../models/source-control-integration.model";

const providers: Provider[] = [{ type: "p", displayName: "Provider P", authSchemes: ["token"], capabilities: ["read"], ciSystems: [], baseUrlTemplate: "https://p.example", selfHosted: false }];
const html = renderToStaticMarkup(
  <MantineProvider><ConnectionWizard providers={providers} secretPaths={["team/token"]} onDetect={async () => null} onSubmit={() => undefined} /></MantineProvider>
);

const sampleRepo: Repository = {
  publicId: "scr_1", connectionId: "scn_1", owner: "acme", name: "svc",
  purposes: ["read", "write-branch"], capabilities: ["read", "write-branch"], webhookStatus: "active", state: "ACTIVE", version: "1"
};

test("the wizard has no password input and no free-text token field", () => {
  assert.ok(!/type="password"/i.test(html));
  assert.ok(!/autocomplete="(new-password|current-password)"/i.test(html));
  assert.ok(!/<(label)[^>]*>[^<]*(token|password|api key)[^<]*<\/label>/i.test(html.replace(/Credential \(stored secret\)/g, "")));
});

test("the credential is a pick-list labelled as a stored secret", () => {
  assert.match(html, /Credential \(stored secret\)/);
  assert.match(html, /The platform never accepts a token here/);
});

test("every wizard field has a visible label and the provider comes from the catalogue", () => {
  for (const label of ["Name", "Provider", "Sign-in method", "Host address", "Repository address"]) assert.ok(html.includes(label), label);
  const inputs = (html.match(/<input\b[^>]*>/g) ?? []).filter((i) => !i.includes("type=\"hidden\""));
  assert.ok(inputs.length >= 5, String(inputs.length));
  for (const i of inputs) assert.match(i, /id="[^"]+"/);
  assert.ok(!html.includes("github"));
});

test("state badges always include text, not only colour", () => {
  for (const s of [...CONNECTION_STATES, ...RUN_STATES]) {
    const out = renderToStaticMarkup(<MantineProvider><StateBadge state={s} /></MantineProvider>);
    assert.ok(out.includes(STATE_LABEL[s]), s);
  }
});

test("commit inspector panel renders branch protection, diff, and linked PRs", () => {
  const out = renderToStaticMarkup(
    <MantineProvider>
      <CommitInspectorPanel
        repo={sampleRepo}
        branches={[{ name: "main", commitSha: "abcdef123456", protected: true, isDefault: true }]}
        branch="main"
        protection={{ branch: "main", enforceAdmins: true, requiredApprovals: 2, requireCodeOwnerReview: true, requiredStatusChecks: ["ci"], allowForcePushes: false, allowDeletions: false }}
        commits={[{ sha: "abcdef1234567890", message: "feat: api", authorName: "alice", authoredAt: "2026-01-01T00:00:00Z" }]}
        hasMore={false}
        compareResult={{ status: "ahead", aheadBy: 1, behindBy: 0, totalCommits: 1, commits: [] }}
        selectedSha="abcdef1234567890"
        commitDetail={{ sha: "abcdef1234567890", message: "feat: api", authorName: "alice", authoredAt: "2026-01-01T00:00:00Z", parents: [], stats: { additions: 3, deletions: 1, total: 4 } }}
        commitFiles={[{ sha: "f1", filename: "main.go", status: "modified", additions: 3, deletions: 1, changes: 4 }]}
        commitDiff={{ sha: "abcdef1234567890", diff: "diff --git a/main.go b/main.go" }}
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
  assert.ok(out.includes("diff --git"));
  assert.ok(out.includes("PR 12"));
});

test("workflow explorer renders 64-bit string IDs, scrubbed logs, and zero SAS download links", () => {
  const out = renderToStaticMarkup(
    <MantineProvider>
      <WorkflowExplorerPanel
        workflows={[{ workflowId: "9007199254740993", name: "Deploy", path: ".github/workflows/deploy.yml", state: "active" }]}
        workflowRuns={[{ runId: "9007199254740994", workflowId: "9007199254740993", name: "Deploy", status: "in_progress", headBranch: "main", headSha: "abcdef12", runNumber: "9007199254740999", runAttempt: 1 }]}
        selectedRunId="9007199254740994"
        runJobs={[{ jobId: "9007199254740995", runId: "9007199254740994", name: "build", status: "in_progress", steps: [{ name: "Test", status: "completed", number: 1 }] }]}
        runLogs={{ runId: "9007199254740994", truncated: false, entries: [{ name: "1_build.txt", content: "[REDACTED_CREDENTIAL]" }] }}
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
  assert.ok(out.includes("Cancel"));
  assert.ok(!out.includes("archive_download_url"));
  assert.ok(!out.includes("sig="));
});

test("local git panel and DLQ panel render without password inputs or token fields", () => {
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
        busy={false}
        onReplay={() => undefined}
        onRefresh={() => undefined}
      />
    </MantineProvider>
  );
  assert.ok(dlqOut.includes("deliv-99"));
  assert.ok(dlqOut.includes("notifier timeout"));
  assert.ok(dlqOut.includes("Replay"));
});

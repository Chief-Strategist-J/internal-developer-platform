"use client";

import { useMemo, useState } from "react";
import { Anchor, Stack, Text, VisuallyHidden } from "@mantine/core";
import { AppButton } from "../shared/ui/action-button";
import { NoticeAlert } from "../shared/ui/problem-alert";
import { SourceControlHttpAdapter, type BuildWorkflowProposal } from "../features/source-control-integration/index";

export function BuildWorkflowProposalAction({ token, repositoryId, baseBranch }: { token: string; repositoryId: string; baseBranch: string }) {
  const api = useMemo(() => new SourceControlHttpAdapter(""), []);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [proposal, setProposal] = useState<BuildWorkflowProposal | null>(null);

  const propose = async () => {
    setBusy(true);
    setError("");
    const res = await api.proposeBuildWorkflow(token, repositoryId, baseBranch);
    setBusy(false);
    if (res.success) setProposal(res.data);
    else setError(res.error.message);
  };

  return (
    <Stack gap={8} component="section" aria-label="Add build workflow">
      {!proposal && (
        <AppButton compact intent="secondary" disabled={busy || !token || !repositoryId || !baseBranch} lifecycle={busy ? "loading" : "idle"} loadingText="Opening pull request..." onClick={() => void propose()}>
          Add build workflow
        </AppButton>
      )}
      {error && <NoticeAlert notice={{ ok: false, severity: "error", text: error }} />}
      {proposal && (
        <Text size="sm" role="status">
          Pull request opened on branch {proposal.branch}:{" "}
          <Anchor size="sm" href={proposal.pullRequestUrl} target="_blank" rel="noreferrer">{proposal.pullRequestUrl}<VisuallyHidden> (opens in a new tab)</VisuallyHidden></Anchor>
          . Merge this pull request, then deploy again.
        </Text>
      )}
    </Stack>
  );
}

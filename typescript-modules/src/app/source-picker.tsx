"use client";

import React, { useEffect, useMemo, useState } from "react";
import { Select } from "@mantine/core";
import { SourceControlHttpAdapter, type Branch, type Commit, type Repository } from "../features/source-control-integration/index";
import { NO_SOURCE, type Source } from "../features/deployment-orchestrator/models/deployment-orchestrator.model";

// Repository, branch and commit come from the connected GitHub account; the newest commit of the branch is picked for you.
export function SourcePicker({ token, value, onChange }: { token: string; value: Source; onChange: (next: Source) => void }) {
  const api = useMemo(() => new SourceControlHttpAdapter(""), []);
  const [repos, setRepos] = useState<readonly Repository[]>([]);
  const [branches, setBranches] = useState<readonly Branch[]>([]);
  const [commits, setCommits] = useState<readonly Commit[]>([]);

  useEffect(() => {
    if (token) void api.repositories(token).then((r) => { if (r.success) setRepos(r.data); });
  }, [api, token]);

  const pickRepo = async (id: string) => {
    const repo = repos.find((r) => r.publicId === id);
    onChange(repo ? { ...NO_SOURCE, repositoryId: repo.publicId, owner: repo.owner, name: repo.name } : NO_SOURCE);
    setBranches([]);
    setCommits([]);
    if (!repo) return;
    const res = await api.branches(token, repo.publicId);
    if (res.success) setBranches(res.data);
  };

  const pickBranch = async (ref: string) => {
    onChange({ ...value, ref, commitSha: "" });
    setCommits([]);
    if (!ref) return;
    const res = await api.commits(token, value.repositoryId, ref);
    if (!res.success) return;
    setCommits(res.data.items);
    onChange({ ...value, ref, commitSha: res.data.items[0]?.sha ?? "" });
  };

  return (
    <>
      <Select size="xs" w="100%" label="Repository" searchable clearable nothingFoundMessage="No registered repositories found" placeholder={repos.length ? "Select a repository" : "Register one under Source Control"} data={repos.map((r) => ({ value: r.publicId, label: `${r.owner}/${r.name}` }))} value={value.repositoryId || null} onChange={(v) => void pickRepo(v ?? "")} />
      <Select size="xs" w="100%" label="Branch" searchable nothingFoundMessage="No branches available" placeholder={value.repositoryId ? "Select a branch" : "Select a repository first"} disabled={!value.repositoryId} data={branches.map((b) => b.name)} value={value.ref || null} onChange={(v) => void pickBranch(v ?? "")} />
      <Select size="xs" w="100%" label="Commit" searchable nothingFoundMessage="No commits available" placeholder={value.ref ? "Select a commit" : "Select a branch first"} disabled={!value.ref} data={commits.map((c) => ({ value: c.sha, label: `${c.sha.slice(0, 8)} ${c.message.split("\n")[0]!.slice(0, 60)}` }))} value={value.commitSha || null} onChange={(v) => onChange({ ...value, commitSha: v ?? "" })} />
    </>
  );
}
